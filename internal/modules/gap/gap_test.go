package gap

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/contracts"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const testID = "11111111-1111-4111-8111-111111111111"
const otherID = "22222222-2222-4222-8222-222222222222"
const recordPath = records + "/" + testID

type exchange struct {
	method, path, body string
	status             int
	headers            http.Header
	length             int64
	check              func(*http.Request)
	failure            error
}

func fixture(t *testing.T, roles []string, script ...exchange) app.Env {
	t.Helper()
	calls := 0
	t.Cleanup(func() {
		if calls != len(script) {
			t.Errorf("received %d requests, want %d", calls, len(script))
		}
	})
	transport := testkit.Transport(func(r *http.Request) (*http.Response, error) {
		t.Helper()
		if r.Body != nil {
			defer r.Body.Close()
		}
		if calls == len(script) {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		item := script[calls]
		calls++
		if r.Method != item.method || r.URL.RequestURI() != item.path {
			t.Fatalf("request %d: %s %s, want %s %s", calls, r.Method, r.URL.RequestURI(), item.method, item.path)
		}
		if r.URL.Host == "fixture.invalid" && (r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("X-SA2-Origin") != "https://fixture.invalid") {
			t.Fatal("authenticated request headers are missing")
		}
		if item.check != nil {
			item.check(r)
		}
		if item.failure != nil {
			return nil, item.failure
		}
		status := item.status
		if status == 0 {
			status = http.StatusOK
		}
		return &http.Response{
			StatusCode: status, Header: item.headers, Body: io.NopCloser(strings.NewReader(item.body)),
			ContentLength: item.length,
		}, nil
	})
	return app.Env{
		API: api.Client{HTTP: &http.Client{Transport: transport}}, Origin: "https://fixture.invalid",
		Token: []byte("fixture"), Identity: api.Identity{ID: otherID, Roles: roles},
	}
}

func recordWith(fields string) exchange {
	return exchange{method: "GET", path: recordPath, body: `{"id":"` + testID + `",` + fields + `}`}
}

func invoke(t *testing.T, env app.Env, argv ...string) (json.RawMessage, error) {
	t.Helper()
	registry := app.NewRegistry(Module)
	command, rest, ok := registry.Lookup(append([]string{"gap"}, argv...))
	if !ok {
		t.Fatalf("could not find %v", argv)
	}
	inv, err := command.Parse(rest)
	if err != nil {
		return nil, err
	}
	data, err := inv.Run(t.Context(), env)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(data)
	return raw, err
}

func expectCode(t *testing.T, err error, code string) *clierr.Error {
	t.Helper()
	var result *clierr.Error
	if !errors.As(err, &result) || result.Code != code {
		t.Fatalf("error %v, want %s", err, code)
	}
	return result
}

func inputFixture(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGAPOperationsMatchPinnedContract(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(contracts.GapAnalysisOpenAPI, &spec); err != nil {
		t.Fatal(err)
	}
	covered := make(map[string]bool)
	for name, op := range operations {
		method := strings.ToLower(op.method)
		if len(spec.Paths[op.path][method]) == 0 {
			t.Errorf("%s has no pinned route for %s %s", name, method, op.path)
		}
		covered[method+" "+op.path] = true
		if op.hasJSONSchema() {
			schema, err := requestSchema(name, op)
			if err != nil || len(object(schema).child("properties")) == 0 {
				t.Errorf("schema for %s missing properties: %v", name, err)
			}
		}
	}
	for path, methods := range spec.Paths {
		for method := range methods {
			if !covered[method+" "+path] {
				t.Errorf("unused contract route %s %s", method, path)
			}
		}
	}
}

func TestGAPRolesAndDraftWrite(t *testing.T) {
	for _, roles := range [][]string{{"admin"}, {"mentor"}, {"sales"}, nil} {
		_, err := invoke(t, fixture(t, roles), "eval", "set-step", "--record-id", testID, "--draft-version", "2", "--step", "3", "--confirm")
		expectCode(t, err, "FORBIDDEN")
	}
	_, err := invoke(t, fixture(t, []string{"Counselor"}), "reports", "publish", "--record-id", testID, "--confirm")
	expectCode(t, err, "FORBIDDEN")

	for _, roles := range [][]string{{"Counselor"}, {"Admin", "Counselor"}} {
		env := fixture(t, roles, recordWith(`"status":"in_progress","draftResetVersion":2`),
			recordWith(`"status":"in_progress","draftResetVersion":2`),
			exchange{method: "PATCH", path: "/api/mentor/gap-eval/" + testID + "/current-step", body: `{"currentStep":2}`,
				check: func(r *http.Request) {
					if r.Header.Get(draftHeader) != "2" {
						t.Fatal("missing draft version")
					}
					verifyBody(t, r, `{"step":2}`)
				}})
		argv := []string{"eval", "set-step", "--record-id", testID, "--draft-version", "2", "--step", "3"}
		got, err := invoke(t, env, argv...)
		if err != nil || !strings.Contains(string(got), `"submitted":false`) {
			t.Fatalf("preview %s: %v", got, err)
		}
		got, err = invoke(t, env, append(argv, "--confirm")...)
		if err != nil || string(got) != `{"currentStep":2}` {
			t.Fatalf("confirmed %s: %v", got, err)
		}
	}
}

func TestGAPDraftPreconditions(t *testing.T) {
	for _, tc := range []struct{ state, version, action, code string }{
		{`"status":"in_progress","draftResetVersion":6`, "5", "reset", "GAP_DRAFT_RESET_STALE"},
		{`"status":"in_progress","canResetDraft":false`, "0", "reset", "GAP_RECORD_NOT_OWNED"},
		{`"status":"done","canResetDraft":true`, "0", "reset", "GAP_RECORD_SECTION_READONLY"},
		{`"status":"in_progress","mentorSubmittedAt":"2026-12-11T02:30:00Z"`, "0", "submit", "GAP_RECORD_SECTION_READONLY"},
	} {
		t.Run(tc.code+"/"+tc.action, func(t *testing.T) {
			env := fixture(t, []string{"counselor"}, recordWith(tc.state))
			_, err := invoke(t, env, "eval", tc.action, "--record-id", testID, "--draft-version", tc.version, "--confirm")
			expectCode(t, err, tc.code)
		})
	}
	env := fixture(t, []string{"counselor"}, recordWith(`"status":"in_progress","canResetDraft":true`),
		exchange{method: "POST", path: "/api/mentor/gap-eval/" + testID + "/reset", body: `{"draftResetVersion":1}`})
	if got, err := invoke(t, env, "eval", "reset", "--record-id", testID, "--draft-version", "0", "--confirm"); err != nil ||
		string(got) != `{"draftResetVersion":1}` {
		t.Fatalf("reset %s: %v", got, err)
	}
}

func TestGAPPrefillUsesPreviewRevisions(t *testing.T) {
	const state = `"status":"pending","draftResetVersion":3`
	payload := `{"baseRevision":"base","contextRevision":"context","draft":{"skills":[],"courses":[],"values":[]},"sourceReportId":"` + otherID + `"}`
	path := "/api/mentor/gap-eval/" + testID + "/prefill/"
	env := fixture(t, []string{"counselor"}, recordWith(state),
		exchange{method: "POST", path: path + "preview", body: payload, check: func(r *http.Request) { verifyBody(t, r, `{"locale":"en"}`) }},
		recordWith(state), recordWith(state),
		exchange{method: "POST", path: path + "apply", status: 409, body: `{"code":"GAP_PREFILL_STALE"}`, check: func(r *http.Request) {
			if r.Header.Get(draftHeader) != "3" {
				t.Fatal("missing draft version")
			}
			verifyBody(t, r, payload)
		}})
	got, err := invoke(t, env, "source-report", "prefill-preview", "--record-id", testID, "--draft-version", "3", "--locale", "en")
	if err != nil || string(got) != payload {
		t.Fatalf("AI preview %s: %v", got, err)
	}
	argv := []string{"source-report", "prefill-apply", "--record-id", testID, "--draft-version", "3", "--input", inputFixture(t, "review.json", payload)}
	if got, err := invoke(t, env, argv...); err != nil || !strings.Contains(string(got), `"submitted":false`) {
		t.Fatalf("apply preview %s: %v", got, err)
	}
	_, err = invoke(t, env, append(argv, "--confirm")...)
	expectCode(t, err, "GAP_PREFILL_STALE")
}

func TestGAPReportsRoleAndValidation(t *testing.T) {
	path := "/api/counselor/gap-reports/" + testID
	env := fixture(t, []string{"admin", "mentor"},
		exchange{method: "GET", path: path + "/draft", body: `{"status":"draft"}`},
		exchange{method: "PUT", path: path + "/draft", body: `{"status":"draft"}`,
			check: func(r *http.Request) { verifyBody(t, r, `{"resumeGap":{"resume":[]}}`) }},
		exchange{method: "POST", path: "/api/admin/gap-reports/" + testID + "/publish", body: `{"status":"published"}`})
	if _, err := invoke(t, env, "reports", "draft", "--record-id", testID); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, env, "reports", "draft", "--record-id", testID, "--confirm"); err != nil {
		t.Fatal(err)
	}
	pathToInput := inputFixture(t, "draft.json", `{"resumeGap":{"resume":[]}}`)
	if _, err := invoke(t, env, "reports", "save", "--record-id", testID, "--input", pathToInput, "--confirm"); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, env, "reports", "publish", "--record-id", testID, "--confirm"); err != nil {
		t.Fatal(err)
	}
	env = fixture(t, []string{"counselor"},
		exchange{method: "POST", path: path + "/submit", status: 400,
			body: `{"message":"Bad Request Exception","details":["jobDirection.jobTitles.0.difficulty"]}`})
	_, err := invoke(t, env, "reports", "submit", "--record-id", testID, "--confirm")
	e := expectCode(t, err, "GAP_REPORT_DRAFT_INVALID")
	fields, _ := e.Details["fields"].([]string)
	if e.HTTPStatus != 400 || !slices.Equal(fields, []string{"jobDirection.jobTitles.0.difficulty"}) {
		t.Fatalf("validation response: %+v", e.Details)
	}
}

func TestGAPReportReadRequiresConfirmationForSnapshotBackfill(t *testing.T) {
	path := "/api/counselor/gap-reports/" + testID
	env := fixture(t, []string{"admin", "mentor"}, exchange{method: "GET", path: path, body: `{"status":"published"}`})
	argv := []string{"reports", "get", "--record-id", testID}
	got, err := invoke(t, env, argv...)
	if err != nil || !strings.Contains(string(got), `"submitted":false`) || !strings.Contains(string(got), "published snapshot") {
		t.Fatalf("get preview %s: %v", got, err)
	}
	got, err = invoke(t, env, append(argv, "--confirm")...)
	if err != nil || string(got) != `{"status":"published"}` {
		t.Fatalf("confirmed get %s: %v", got, err)
	}
}

func TestGAPFinalizedReportsAreEligibleForReExport(t *testing.T) {
	for _, tc := range []struct{ name, state string }{
		{"previous report URL", `"status":"done","mentorSubmittedAt":"2026-12-11T00:00:00Z","reportUrl":"https://files.invalid/previous"`},
		{"legacy report", `"status":"done","mentorSubmittedAt":null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := fixture(t, []string{"counselor"}, recordWith(tc.state), recordWith(tc.state),
				exchange{method: "POST", path: "/api/gap-analysis/records/" + testID + "/generate-report",
					body: `{"ok":true,"record":{"id":"` + testID + `","status":"done"},"reportUrl":"https://files.invalid/current"}`})
			argv := []string{"eval", "generate-report", "--record-id", testID}
			got, err := invoke(t, env, argv...)
			if err != nil || !strings.Contains(string(got), `"submitted":false`) {
				t.Fatalf("export preview %s: %v", got, err)
			}
			got, err = invoke(t, env, append(argv, "--confirm")...)
			if err != nil || !strings.Contains(string(got), "https://files.invalid/current") {
				t.Fatalf("export %s: %v", got, err)
			}
		})
	}
}

func TestGAPAssessmentSubmissionReportsMissingFields(t *testing.T) {
	env := fixture(t, []string{"counselor"}, recordWith(`"status":"pending"`),
		exchange{method: "POST", path: "/api/mentor/gap-eval/" + testID + "/submit-mentor", status: http.StatusBadRequest,
			body: `{"statusCode":400,"error":"BadRequestException","code":"GAP_MENTOR_PREREQUISITES_INCOMPLETE","message":"Complete the required GAP assessment fields before submitting.","details":["technical.networking","comprehensiveEval"]}`})
	_, err := invoke(t, env, "eval", "submit", "--record-id", testID, "--draft-version", "0", "--confirm")
	e := expectCode(t, err, "GAP_MENTOR_PREREQUISITES_INCOMPLETE")
	fields, _ := e.Details["fields"].([]string)
	if e.HTTPStatus != http.StatusBadRequest || !slices.Equal(fields, []string{"technical.networking", "comprehensiveEval"}) {
		t.Fatalf("validation response: %+v", e)
	}
}

func TestGAPUnknownAssessmentSubmissionDoesNotGenerate(t *testing.T) {
	env := fixture(t, []string{"counselor"}, recordWith(`"status":"pending"`),
		exchange{method: "POST", path: "/api/mentor/gap-eval/" + testID + "/submit-mentor", failure: io.ErrUnexpectedEOF})
	_, err := invoke(t, env, "eval", "submit", "--record-id", testID, "--draft-version", "0", "--confirm")
	e := expectCode(t, err, "OUTCOME_UNKNOWN")
	if e.Details["recordId"] != testID || e.Details["assessmentSubmitted"] != nil {
		t.Fatalf("unknown outcome details: %v", e.Details)
	}
}

func TestGAPTemplateCreateAndSoftDelete(t *testing.T) {
	const payload = `{"skills":[],"type":"behavioral_skills"}`
	env := fixture(t, []string{"Counselor"},
		exchange{method: "POST", path: templates, status: http.StatusCreated, body: `{"id":"` + testID + `"}`,
			check: func(r *http.Request) { verifyBody(t, r, payload) }},
		exchange{method: "DELETE", path: templates + "/" + testID, status: http.StatusNoContent})
	file := inputFixture(t, "template.json", payload)
	if _, err := invoke(t, env, "templates", "create", "--input", file); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, env, "templates", "create", "--input", file, "--confirm"); err != nil {
		t.Fatal(err)
	}
	if got, err := invoke(t, env, "templates", "delete", "--template-id", testID, "--confirm"); err != nil || string(got) != `{"deleted":true}` {
		t.Fatalf("template soft delete %s: %v", got, err)
	}
}

func TestGAPTemplateGenerationReusesCallerKey(t *testing.T) {
	verify := func(r *http.Request) {
		if r.Header.Get(idempotencyHeader) != "gap-example" {
			t.Fatal("missing idempotency key")
		}
		verifyBody(t, r, `{"jobCategoryIds":["`+testID+`"]}`)
	}
	env := fixture(t, []string{"Admin"},
		exchange{method: "POST", path: generation, status: 503, check: verify},
		exchange{method: "POST", path: generation, body: `{"batchId":"` + otherID + `","total":1}`, check: verify},
		exchange{method: "GET", path: generation + "/batches/" + otherID + "/status", body: `{"expired":true}`})
	argv := []string{"templates", "generate", "start", "--job-category-ids", testID, "--idempotency-key", "gap-example"}
	if _, err := invoke(t, env, argv...); err != nil {
		t.Fatal(err)
	}
	_, err := invoke(t, env, append(argv, "--confirm")...)
	if e := expectCode(t, err, "OUTCOME_UNKNOWN"); e.Details["idempotencyKey"] != "gap-example" {
		t.Fatalf("missing key in error: %+v", e.Details)
	}
	if got, err := invoke(t, env, append(argv, "--confirm")...); err != nil || !strings.Contains(string(got), otherID) {
		t.Fatalf("batch %s: %v", got, err)
	}
	if got, err := invoke(t, env, "templates", "generate", "status", "--batch-id", otherID); err != nil ||
		string(got) != `{"expired":true}` {
		t.Fatalf("status %s: %v", got, err)
	}
	noRequests := fixture(t, []string{"Admin"})
	_, err = invoke(t, noRequests, "templates", "generate", "start", "--all", "--job-category-ids", testID, "--idempotency-key", "gap-example")
	expectCode(t, err, "INVALID_ARGUMENT")
	_, err = invoke(t, fixture(t, []string{"Counselor"}), argv...)
	expectCode(t, err, "FORBIDDEN")
}

func TestGAPRecordListsAndAnalysisStatus(t *testing.T) {
	const state = `"status":"done","technical":{"resumeAnalysis":{"status":"analyzing","requestId":"resume-run"}},"jobHunting":{"jobHuntingAnalysis":{"status":"failed","error":"minutes_not_ready"}}`
	env := fixture(t, []string{"Admin"},
		exchange{method: "GET", path: records + "?mentorId=" + otherID + "&page=2&pageSize=4&status=done&studentId=" + testID, body: `{"items":[],"total":0}`},
		recordWith(state))
	if _, err := invoke(t, env, "records", "list", "--student-id", testID, "--mentor-id", otherID, "--status", "done", "--page", "2", "--page-size", "4"); err != nil {
		t.Fatal(err)
	}
	got, err := invoke(t, env, "reports", "ai-status", "--record-id", testID)
	if err != nil || !strings.Contains(string(got), `"requestId":"resume-run"`) || !strings.Contains(string(got), `"error":"minutes_not_ready"`) {
		t.Fatalf("analysis status %s: %v", got, err)
	}
}

func verifyBody(t *testing.T, req *http.Request, want string) {
	t.Helper()
	raw, err := io.ReadAll(req.Body)
	if err != nil || string(raw) != want {
		t.Fatalf("body %s, want %s: %v", raw, want, err)
	}
}

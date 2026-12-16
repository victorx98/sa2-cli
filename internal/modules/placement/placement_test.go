package placement

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const (
	appID     = "11111111-1111-4111-8111-111111111111"
	studentID = "22222222-2222-4222-8222-222222222222"
	jobID     = "33333333-3333-4333-8333-333333333333"
)

type exchange struct {
	method, path string // path includes the encoded query
	status       int
	body         string
	check        func(t *testing.T, r *http.Request, body []byte)
}

func fixture(t *testing.T, script ...exchange) app.Env {
	t.Helper()
	calls := 0
	t.Cleanup(func() {
		if calls != len(script) {
			t.Errorf("received %d requests, want %d", calls, len(script))
		}
	})
	transport := testkit.Transport(func(r *http.Request) (*http.Response, error) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}
		if calls == len(script) {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.RequestURI())
		}
		item := script[calls]
		calls++
		if r.Method != item.method || r.URL.RequestURI() != item.path {
			t.Fatalf("request %d: %s %s, want %s %s", calls, r.Method, r.URL.RequestURI(), item.method, item.path)
		}
		if item.check != nil {
			item.check(t, r, body)
		}
		status := item.status
		if status == 0 {
			status = http.StatusOK
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(item.body))}, nil
	})
	return app.Env{API: api.Client{HTTP: &http.Client{Transport: transport}}, Origin: "https://fixture.invalid", Token: []byte("fixture")}
}

func invoke(t *testing.T, env app.Env, argv ...string) (map[string]any, error) {
	t.Helper()
	registry := app.NewRegistry(Module)
	cmd, rest, ok := registry.Lookup(argv)
	if !ok {
		t.Fatalf("no command for %v", argv)
	}
	inv, err := cmd.Parse(rest)
	if err != nil {
		return nil, err
	}
	out, err := inv.Run(t.Context(), env)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(out)
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result, nil
}

func code(err error) string {
	if public, ok := clierr.Public(err); ok {
		return public.Code
	}
	if business, ok := err.(*api.BusinessError); ok {
		return business.Code
	}
	return ""
}

func page(items string, totalPages int) string {
	return `{"data":[` + items + `],"total":1,"page":1,"pageSize":100,"totalPages":` + string(rune('0'+totalPages)) + `}`
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestJobListSendsFiltersAndPreservesFields(t *testing.T) {
	query := url.Values{"page": {"2"}, "pageSize": {"50"}, "jobApplicationType": {"referral"}, "keyword": {"data"},
		"companies": {"Acme", "Beta"}, "jobTitles": {"Data Analyst"}, "countryCode": {"US"}, "studentId": {studentID}}
	env := fixture(t, exchange{method: "GET", path: jobsQuery + "?" + query.Encode(),
		body: `{"data":[{"id":"` + jobID + `","title":"Analyst","companyName":"Acme","jobDescription":"long"}],"total":1,"page":2,"pageSize":50,"totalPages":1}`})
	out, err := invoke(t, env, "jobs", "list", "--type", "referral", "--keyword", "data", "--company", "Acme, Beta",
		"--title", "Data Analyst", "--country", "US", "--student-id", studentID, "--page", "2", "--page-size", "50")
	if err != nil {
		t.Fatal(err)
	}
	jobs := out["jobs"].([]any)
	job := jobs[0].(map[string]any)
	if job["title"] != "Analyst" || job["jobDescription"] != "long" || out["total"] != float64(1) {
		t.Fatalf("unexpected output %v", out)
	}
}

func TestArgumentsAreCheckedBeforeAnyRequest(t *testing.T) {
	registry := app.NewRegistry(Module)
	for _, argv := range [][]string{
		{"jobs", "list"},
		{"jobs", "list", "--type", "other"},
		{"jobs", "list", "--type", "direct", "--page-size", "101"},
		{"jobs", "list", "--type", "direct", "--bd-kind", "guaranteed"},
		{"jobs", "list", "--type", "direct", "--country", "usa"},
		{"jobs", "list", "--type", "direct", "--job-ids", "not-a-uuid"},
		{"jobs", "expire", "--id", jobID},
		{"jobs", "market", "--period", "2026-13"},
		{"applications", "list", "--status", "submitted,unknown"},
		{"applications", "list", "--timezone", "Mars/Base"},
		{"applications", "status", "--id", appID, "--student-id", studentID, "--status", "mentor_assigned"},
		{"applications", "status", "--id", appID, "--student-id", studentID, "--status", "submitted", "--interview-at", "2027-01-01T09:00:00Z"},
		{"applications", "status", "--id", appID, "--status", "submitted"},
		{"applications", "rollback", "--id", appID, "--student-id", studentID, "--mentor-id", "x"},
	} {
		if err := registry.Validate(argv); err == nil {
			t.Errorf("%v was accepted", argv)
		} else if public, ok := clierr.Public(err); !ok || public.Exit != 2 {
			t.Errorf("%v: %v", argv, err)
		}
	}
}

func TestCreateJobPreviewsUntilConfirmed(t *testing.T) {
	input := writeFile(t, `{"jobTitle":"Analyst","companyName":"Acme","source":"web","jobApplicationType":["direct"]}`)
	if out, err := invoke(t, fixture(t), "jobs", "create", "--input", input); err != nil || out["submitted"] != false {
		t.Fatalf("preview %v %v", out, err)
	}
	env := fixture(t, exchange{method: "POST", path: jobPositions, status: 201, body: `{"id":"` + jobID + `","title":"Analyst","jobDescription":"x"}`,
		check: func(t *testing.T, _ *http.Request, body []byte) {
			var sent map[string]any
			if json.Unmarshal(body, &sent) != nil || sent["companyName"] != "Acme" || sent["source"] != "web" {
				t.Fatalf("sent %s", body)
			}
		}})
	out, err := invoke(t, env, "jobs", "create", "--input", input, "--confirm")
	if err != nil || out["submitted"] != true || out["job"].(map[string]any)["jobDescription"] != nil {
		t.Fatalf("commit %v %v", out, err)
	}
	for _, body := range []string{`{"jobTitle":"A","companyName":"B","source":"web","salary":1}`, `{"jobTitle":"A","companyName":"B"}`, `[]`} {
		if _, err := invoke(t, fixture(t), "jobs", "create", "--input", writeFile(t, body)); code(err) != "INVALID_ARGUMENT" {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestExpireJobReadsTheJobFirst(t *testing.T) {
	lookup := jobsQuery + "?" + url.Values{"jobApplicationType": {"proxy"}, "jobIds": {jobID}, "page": {"1"}, "pageSize": {"1"}}.Encode()
	if _, err := invoke(t, fixture(t, exchange{method: "GET", path: lookup, body: `{"data":[],"totalPages":0}`}),
		"jobs", "expire", "--id", jobID, "--type", "proxy"); code(err) != "JOB_NOT_FOUND" {
		t.Fatalf("missing job: %v", err)
	}
	found := exchange{method: "GET", path: lookup, body: `{"data":[{"id":"` + jobID + `","title":"Analyst","status":"active"}],"totalPages":1}`}
	out, err := invoke(t, fixture(t, found), "jobs", "expire", "--id", jobID, "--type", "proxy")
	if err != nil || out["submitted"] != false || out["job"].(map[string]any)["title"] != "Analyst" {
		t.Fatalf("preview %v %v", out, err)
	}
	env := fixture(t, found, exchange{method: "PATCH", path: jobPositions + "/" + jobID + "/expire?applicationId=" + appID,
		body: `{"id":"` + jobID + `","status":"expired"}`})
	out, err = invoke(t, env, "jobs", "expire", "--id", jobID, "--type", "proxy", "--application-id", appID, "--confirm")
	if err != nil || out["job"].(map[string]any)["status"] != "expired" {
		t.Fatalf("commit %v %v", out, err)
	}
}

func lookup(page int) string {
	return applicationsQuery + "?" + url.Values{"studentId": {studentID}, "page": {string(rune('0' + page))}, "pageSize": {"100"},
		"sortField": {"updatedAt"}, "sortDirection": {"desc"}}.Encode()
}

func application(status, kind string) string {
	return `{"id":"` + appID + `","studentId":"` + studentID + `","status":"` + status + `","applicationType":"` + kind + `","jobTitle":"Analyst","jobDescription":"x"}`
}

func TestStatusChangePreviewFindsTheApplicationAcrossPages(t *testing.T) {
	other := `{"id":"44444444-4444-4444-8444-444444444444","status":"submitted"}`
	env := fixture(t,
		exchange{method: "GET", path: lookup(1), body: page(other, 2)},
		exchange{method: "GET", path: lookup(2), body: page(application("interested", "referral"), 2)})
	out, err := invoke(t, env, "applications", "status", "--id", appID, "--student-id", studentID, "--status", "submitted")
	if err != nil {
		t.Fatal(err)
	}
	if out["from"] != "interested" || out["to"] != "submitted" || out["mayConsumeEntitlement"] != true ||
		out["contractRequired"] != true || out["submitted"] != false {
		t.Fatalf("preview %v", out)
	}
}

func TestStatusChangeCommitsTheReviewedRequest(t *testing.T) {
	input := writeFile(t, `{"resumeId":"r1"}`)
	env := fixture(t,
		exchange{method: "GET", path: lookup(1), body: page(application("interested", "referral"), 1)},
		exchange{method: "PATCH", path: applicationsWrite + "/" + appID + "/status", body: `{"data":` + application("submitted", "referral") + `}`,
			check: func(t *testing.T, _ *http.Request, body []byte) {
				var sent map[string]any
				if json.Unmarshal(body, &sent) != nil || sent["status"] != "submitted" || sent["contractId"] != jobID ||
					sent["time"] != "2026-12-01T01:00:00Z" || sent["resumeId"] != "r1" || sent["comments"] != "done" {
					t.Fatalf("sent %s", body)
				}
			}})
	out, err := invoke(t, env, "applications", "status", "--id", appID, "--student-id", studentID, "--status", "submitted",
		"--from-status", "interested", "--contract-id", jobID, "--time", "2026-12-01T09:00:00+08:00", "--comments", "done",
		"--input", input, "--confirm")
	if err != nil || out["verified"] != true || out["from"] != "interested" {
		t.Fatalf("commit %v %v", out, err)
	}
}

func TestStatusChangeStopsWhenTheApplicationMoved(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: lookup(1), body: page(application("rejected", "proxy"), 1)})
	_, err := invoke(t, env, "applications", "status", "--id", appID, "--student-id", studentID, "--status", "submitted",
		"--from-status", "interested", "--confirm")
	if public, ok := clierr.Public(err); !ok || public.Code != "STALE_APPLICATION" || public.LastStatus != "rejected" {
		t.Fatalf("got %v", err)
	}
}

func TestStatusInputCannotRepeatOrInventFields(t *testing.T) {
	for _, body := range []string{`{"comments":"x"}`, `{"unknownField":1}`, `{"status":"rejected"}`} {
		_, err := invoke(t, fixture(t), "applications", "status", "--id", appID, "--student-id", studentID,
			"--status", "submitted", "--comments", "y", "--input", writeFile(t, body))
		if code(err) != "INVALID_ARGUMENT" {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestUnknownWriteOutcomeIsNotAFailure(t *testing.T) {
	env := fixture(t,
		exchange{method: "GET", path: lookup(1), body: page(application("submitted", "proxy"), 1)},
		exchange{method: "PATCH", path: applicationsWrite + "/" + appID + "/status", status: 502})
	_, err := invoke(t, env, "applications", "status", "--id", appID, "--student-id", studentID, "--status", "interviewed", "--confirm")
	if code(err) != "PLACEMENT_OUTCOME_UNKNOWN" {
		t.Fatalf("got %v", err)
	}
}

func TestMissingApplicationIsReported(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: lookup(1), body: `{"data":[],"totalPages":0}`})
	_, err := invoke(t, env, "applications", "rollback", "--id", appID, "--student-id", studentID)
	if code(err) != "APPLICATION_NOT_FOUND" {
		t.Fatalf("got %v", err)
	}
}

func TestRollbackPreviewNamesThePreviousStatus(t *testing.T) {
	history := `[{"newStatus":"submitted","previousStatus":"interested","changedAt":"2026-12-02T00:00:00Z"},
		{"newStatus":"interested","previousStatus":"recommended","changedAt":"2026-12-01T00:00:00Z"}]`
	steps := []exchange{
		{method: "GET", path: lookup(1), body: page(application("submitted", "referral"), 1)},
		{method: "GET", path: applicationsQuery + "/" + appID + "/history", body: history},
	}
	out, err := invoke(t, fixture(t, steps...), "applications", "rollback", "--id", appID, "--student-id", studentID)
	if err != nil || out["from"] != "submitted" || out["to"] != "interested" {
		t.Fatalf("preview %v %v", out, err)
	}
	commit := exchange{method: "PATCH", path: applicationsWrite + "/" + appID + "/rollback", body: application("interested", "referral"),
		check: func(t *testing.T, _ *http.Request, body []byte) {
			if string(body) != `{"rollbackReason":"wrong job"}` {
				t.Fatalf("sent %s", body)
			}
		}}
	out, err = invoke(t, fixture(t, append(steps, commit)...), "applications", "rollback", "--id", appID, "--student-id", studentID,
		"--reason", "wrong job", "--confirm")
	if err != nil || out["verified"] != true {
		t.Fatalf("commit %v %v", out, err)
	}
}

func TestApplicationListAndStudentJobs(t *testing.T) {
	query := url.Values{"page": {"1"}, "pageSize": {"20"}, "statuses": {"submitted", "interviewed"},
		"studentId": {studentID, jobID}, "applicationRecordsScope": {"mine"}}
	env := fixture(t, exchange{method: "GET", path: applicationsQuery + "?" + query.Encode(), body: page(application("submitted", "proxy"), 1)})
	out, err := invoke(t, env, "applications", "list", "--status", "submitted,interviewed", "--student-id", studentID+","+jobID, "--scope", "mine")
	if err != nil || out["applications"].([]any)[0].(map[string]any)["jobDescription"] != "x" {
		t.Fatalf("list %v %v", out, err)
	}
	ids := url.Values{"studentId": {studentID}}.Encode()
	env = fixture(t,
		exchange{method: "GET", path: applicationsQuery + "/student-job-ids?" + ids, body: `{"data":["a"]}`},
		exchange{method: "GET", path: applicationsQuery + "/recommended-job-ids?" + ids, body: `{"data":[]}`},
		exchange{method: "GET", path: applicationsQuery + "/not-interested-job-ids?" + ids, body: `{"data":["b"]}`})
	out, err = invoke(t, env, "jobs", "student-jobs", "--student-id", studentID)
	if err != nil || len(out["placementJobIds"].([]any)) != 1 || len(out["recommendedJobIds"].([]any)) != 0 {
		t.Fatalf("student jobs %v %v", out, err)
	}
}

func TestMissingRouteIsReportedAsNotDeployed(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: reminders + "?sourceType=bd", status: 404,
		body: `{"statusCode":404,"message":"Cannot GET ` + reminders + `?sourceType=bd"}`})
	if _, err := invoke(t, env, "jobs", "reminders"); code(err) != "PLACEMENT_API_NOT_DEPLOYED" {
		t.Fatalf("got %v", err)
	}
}

func TestSchemasComeFromTheBundledContract(t *testing.T) {
	for _, argv := range [][]string{{"jobs", "schema"}, {"applications", "schema"}} {
		out, err := invoke(t, app.Env{}, argv...)
		if err != nil || out["properties"] == nil {
			t.Errorf("%v: %v %v", argv, out, err)
		}
	}
}

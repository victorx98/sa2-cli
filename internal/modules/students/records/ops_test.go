package records

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const (
	studentID  = "22222222-2222-4222-8222-222222222222"
	contractID = "33333333-3333-4333-8333-333333333333"
	offerID    = "44444444-4444-4444-8444-444444444444"
	bindingRow = "55555555-5555-4555-8555-555555555555"
)

type exchange struct {
	method, path string // path includes the encoded query
	status       int
	body         string
	check        func(t *testing.T, body []byte)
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
			item.check(t, body)
		}
		status := item.status
		if status == 0 {
			status = http.StatusOK
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(item.body))}, nil
	})
	return app.Env{API: api.Client{HTTP: &http.Client{Transport: transport}}, Origin: "https://fixture.invalid", Token: []byte("fixture")}
}

func registry() app.Registry {
	return app.NewRegistry(app.Module{Commands: Commands()})
}

func invoke(t *testing.T, env app.Env, argv ...string) (map[string]any, error) {
	t.Helper()
	cmd, rest, ok := registry().Lookup(argv)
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

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Every pinned operation has a command, and every command uses a pinned operation.
func TestCommandsCoverThePinnedOperations(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/student-records/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var pinned []struct{ Method, Path string }
	if err := json.Unmarshal(raw, &pinned); err != nil {
		t.Fatal(err)
	}
	// The parent students package exercises this read-only aggregate in its count test.
	used := []string{"post /api/admin/measure-views/query"}
	for _, g := range []*group{tableGroup, profileGroup, recordsGroup, offersGroup, incentivesGroup, feishuGroup, aiProfileGroup, mergeGroup} {
		for _, s := range g.specs {
			used = append(used, strings.ToLower(s.method)+" "+s.path)
		}
	}
	for _, op := range pinned {
		if !slices.Contains(used, op.Method+" "+op.Path) {
			t.Errorf("no command uses %s %s", op.Method, op.Path)
		}
	}
	if len(used) != len(pinned) {
		t.Errorf("%d commands for %d pinned operations", len(used), len(pinned))
	}
}

func TestOptionsFollowTheContract(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: "/api/students/" + studentID +
		"/service-records/application-stats/records?channel=proxy&kind=interviews&limit=20", body: `{"items":[]}`})
	if _, err := invoke(t, env, "students", "records", "application-records", "--student-id", studentID,
		"--kind", "interviews", "--channel", "proxy", "--limit", "20"); err != nil {
		t.Fatal(err)
	}
	env = fixture(t, exchange{method: "GET", path: "/api/my-students/people-options?field=counselor", body: `{"options":[]}`})
	if _, err := invoke(t, env, "students", "table", "people-options", "--field", "counselor"); err != nil {
		t.Fatal(err)
	}
	r := registry()
	for _, argv := range [][]string{
		{"students", "records", "get"},
		{"students", "records", "get", "--student-id", "../x"},
		{"students", "records", "application-records", "--student-id", studentID, "--kind", "offers"},
		{"students", "records", "application-records", "--student-id", studentID, "--kind", "interviews", "--limit", "many"},
		{"students", "table", "people-options", "--field", "password"},
		{"students", "records", "email", "--student-id", studentID},
		{"students", "profile", "rename", "--id", studentID, "--input", "x.json"},
		{"students", "feishu", "unbind", "--student-id", studentID, "--id", bindingRow},
		{"students", "incentives", "revoke", "--student-id", studentID, "--contract-id", contractID, "--incentive-type", "final"},
		{"students", "records", "schema", "--operation", "get"},
		{"students", "records", "unknown"},
	} {
		if err := r.Validate(argv); err == nil {
			t.Errorf("%v was accepted", argv)
		} else if public, ok := clierr.Public(err); !ok || public.Exit != 2 {
			t.Errorf("%v: %v", argv, err)
		}
	}
}

func TestWritePreviewsWithTheCurrentRecordThenCommits(t *testing.T) {
	path := "/api/students/" + studentID + "/service-records"
	input := writeFile(t, `{"email":"new@example.invalid"}`)
	current := exchange{method: "GET", path: path, body: `{"basicInfo":{"email":"old@example.invalid"}}`}
	out, err := invoke(t, fixture(t, current), "students", "records", "email", "--student-id", studentID, "--input", input)
	if err != nil || out["submitted"] != false || !strings.Contains(out["impact"].(string), "login email") ||
		out["current"].(map[string]any)["basicInfo"].(map[string]any)["email"] != "old@example.invalid" {
		t.Fatalf("preview %v %v", out, err)
	}
	commit := exchange{method: "PATCH", path: path + "/email", body: `{"email":"new@example.invalid"}`,
		check: func(t *testing.T, body []byte) {
			if string(body) != `{"email":"new@example.invalid"}` {
				t.Fatalf("sent %s", body)
			}
		}}
	out, err = invoke(t, fixture(t, current, commit), "students", "records", "email", "--student-id", studentID, "--input", input, "--confirm")
	if err != nil || out["submitted"] != true || out["result"].(map[string]any)["email"] != "new@example.invalid" {
		t.Fatalf("commit %v %v", out, err)
	}
}

func TestBodiesAreCheckedAgainstTheContract(t *testing.T) {
	for _, body := range []string{`{}`, `{"email":"a@example.invalid","password":"x"}`, `[]`} {
		_, err := invoke(t, fixture(t), "students", "records", "email", "--student-id", studentID, "--input", writeFile(t, body))
		if code(err) != "INVALID_ARGUMENT" {
			t.Errorf("%s: %v", body, err)
		}
	}
	schema, err := invoke(t, fixture(t), "students", "offers", "schema", "--operation", "add")
	if err != nil || !strings.Contains(schema["required"].([]any)[0].(string), "offerType") {
		t.Fatalf("schema %v %v", schema, err)
	}
}

// The monthly report preview shows the card for the month in the body.
func TestMonthlyReportPreviewReadsThatMonth(t *testing.T) {
	chats := "/api/students/" + studentID + "/feishu-chats/monthly-report"
	input := writeFile(t, `{"period":"2026-09","language":"zh","greeting":"Hi","stageReminder":"","focus":""}`)
	out, err := invoke(t, fixture(t, exchange{method: "GET", path: chats + "?period=2026-09", body: `{"card":"September"}`}),
		"students", "feishu", "send-monthly-report", "--student-id", studentID, "--input", input)
	if err != nil || out["submitted"] != false || out["current"].(map[string]any)["card"] != "September" ||
		!strings.Contains(out["impact"].(string), "cannot be recalled") {
		t.Fatalf("preview %v %v", out, err)
	}
	_, err = invoke(t, fixture(t), "students", "feishu", "send-monthly-report", "--student-id", studentID,
		"--input", writeFile(t, `{"period":7,"language":"zh","greeting":"Hi","stageReminder":"","focus":""}`))
	if code(err) != "INVALID_ARGUMENT" {
		t.Fatalf("period %v", err)
	}
}

func TestRenamedOptionsFillTheirPathParameters(t *testing.T) {
	input := writeFile(t, `{"nameEn":"Alex"}`)
	env := fixture(t, exchange{method: "GET", path: "/api/students/" + studentID + "/profile", body: `{"nameEn":"Al"}`},
		exchange{method: "PATCH", path: "/api/students/" + studentID + "/name", body: `{}`})
	if out, err := invoke(t, env, "students", "profile", "rename", "--student-id", studentID, "--input", input, "--confirm"); err != nil || out["submitted"] != true {
		t.Fatalf("rename %v %v", out, err)
	}
	chats := "/api/students/" + studentID + "/feishu-chats"
	env = fixture(t, exchange{method: "GET", path: chats, body: `[]`}, exchange{method: "DELETE", path: chats + "/" + bindingRow, status: 204})
	if out, err := invoke(t, env, "students", "feishu", "unbind", "--student-id", studentID, "--binding-id", bindingRow, "--confirm"); err != nil ||
		out["submitted"] != true || out["result"] != nil {
		t.Fatalf("unbind %v %v", out, err)
	}
}

func TestLostWriteResponseIsAnUnknownOutcome(t *testing.T) {
	records := "/api/students/" + studentID + "/service-records"
	current := exchange{method: "GET", path: records, body: `{}`}
	_, err := invoke(t, fixture(t, current, exchange{method: "DELETE", path: records + "/offers/" + offerID, status: 503}),
		"students", "offers", "delete", "--student-id", studentID, "--offer-id", offerID, "--confirm")
	if code(err) != "STUDENT_RECORD_OUTCOME_UNKNOWN" {
		t.Fatalf("got %v", err)
	}
}

// A merge preview only reads; executing it waits for --confirm.
func TestMergePreviewSendsAndExecuteWaits(t *testing.T) {
	body := `{"primaryStudentId":"` + studentID + `","secondaryStudentId":"` + offerID + `","finalEmail":"a@example.invalid"}`
	env := fixture(t, exchange{method: "POST", path: "/api/admin/student-merges/preview", body: `{"confirmationToken":"t"}`})
	if out, err := invoke(t, env, "students", "merge", "preview", "--input", writeFile(t, body)); err != nil || out["confirmationToken"] != "t" {
		t.Fatalf("preview %v %v", out, err)
	}
	execute := writeFile(t, strings.TrimSuffix(body, "}")+`,"confirmationToken":"t"}`)
	out, err := invoke(t, fixture(t), "students", "merge", "execute", "--input", execute)
	if err != nil || out["submitted"] != false || !strings.Contains(out["impact"].(string), "cannot be undone") {
		t.Fatalf("execute preview %v %v", out, err)
	}
}

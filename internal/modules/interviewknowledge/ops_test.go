package interviewknowledge

import (
	"encoding/json"
	"io"
	"net/http"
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
	applicationRow = "22222222-2222-4222-8222-222222222222"
	studentRow     = "33333333-3333-4333-8333-333333333333"
	sourceRow      = "44444444-4444-4444-8444-444444444444"
)

type exchange struct {
	method, path string // path includes the encoded query
	status       int
	body         string
	want         string // exact request body, when set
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
		if item.want != "" && string(body) != item.want {
			t.Fatalf("request %d body %s, want %s", calls, body, item.want)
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
	cmd, rest, ok := app.NewRegistry(Module).Lookup(argv)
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
	var result any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if object, ok := result.(map[string]any); ok {
		return object, nil
	}
	return map[string]any{"value": result}, nil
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
	raw, err := os.ReadFile("../../../contracts/interview-knowledge/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var pinned []struct{ Method, Path string }
	if err := json.Unmarshal(raw, &pinned); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, s := range knowledgeGroup.specs {
		used[strings.ToLower(s.method)+" "+s.path] = true
	}
	for _, op := range pinned {
		if !used[op.Method+" "+op.Path] {
			t.Errorf("no command for %s %s", op.Method, op.Path)
		}
	}
	if len(used) != len(pinned) || len(knowledgeGroup.specs) != len(pinned) {
		t.Errorf("commands use %d operations, contract pins %d", len(used), len(pinned))
	}
}

// Each search offers only the filters its route reads.
func TestFiltersFollowTheRoute(t *testing.T) {
	env := fixture(t,
		exchange{method: "GET", path: "/api/interview-knowledge/questions?companies=Google%2CMeta&difficulties=high&pageSize=20", body: `{"items":[]}`},
		exchange{method: "GET", path: "/api/interview-knowledge/experiences?keyword=system+design&roundPositions=first_interview", body: `{"items":[]}`},
		exchange{method: "GET", path: "/api/interview-knowledge/sources?page=2", body: `{"items":[]}`},
	)
	if _, err := invoke(t, env, "interview-knowledge", "questions", "--companies", "Google,Meta", "--difficulties", "high", "--page-size", "20"); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, env, "interview-knowledge", "experiences", "--keyword", "system design", "--round-positions", "first_interview"); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, env, "interview-knowledge", "sources", "--page", "2"); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"interview-knowledge", "experiences", "--difficulties", "high"},
		{"interview-knowledge", "sources", "--keyword", "Google"},
		{"interview-knowledge", "questions", "--page", "two"},
		{"interview-knowledge", "prep-pack", "--application-id", applicationRow},
		{"interview-knowledge", "application-uploads"},
	} {
		if _, err := invoke(t, env, argv...); err == nil {
			t.Errorf("%v was accepted", argv)
		}
	}
}

func TestReadsFillTheirIDs(t *testing.T) {
	env := fixture(t,
		exchange{method: "GET", path: "/api/interview-knowledge/materials/" + sourceRow, body: `{}`},
		exchange{method: "GET", path: "/api/interview-knowledge/sources/" + sourceRow + "/media-url", body: `{"url":"https://s3.invalid/x"}`},
		exchange{method: "GET", path: "/api/interview-knowledge/students/" + studentRow + "/weaknesses", body: `[]`},
		exchange{method: "GET", path: "/api/interview-knowledge/applications/" + applicationRow + "/prep-packs/latest?targetRound=first_interview", body: `{}`},
		exchange{method: "GET", path: "/api/interview-knowledge/application-uploads?jobApplicationIds=" + applicationRow, body: `[]`},
	)
	for _, argv := range [][]string{
		{"interview-knowledge", "material", "--source-id", sourceRow},
		{"interview-knowledge", "media-url", "--source-id", sourceRow},
		{"interview-knowledge", "weaknesses", "--student-id", studentRow},
		{"interview-knowledge", "prep-pack", "--application-id", applicationRow, "--target-round", "first_interview"},
		{"interview-knowledge", "application-uploads", "--job-application-ids", applicationRow},
	} {
		if _, err := invoke(t, env, argv...); err != nil {
			t.Fatalf("%v: %v", argv, err)
		}
	}
}

// The export only reads, so it runs without --confirm; its body is checked first.
func TestExportReadsWithACheckedBody(t *testing.T) {
	body := `{"filters":{"companies":"Google"},"view":"questions"}`
	env := fixture(t, exchange{method: "POST", path: "/api/interview-knowledge/exports", body: `{"items":[]}`, want: body})
	if _, err := invoke(t, env, "interview-knowledge", "export", "--input", writeFile(t, body)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"filters":{}}`, `{"view":"questions","answers":true}`, `[]`} {
		if _, err := invoke(t, env, "interview-knowledge", "export", "--input", writeFile(t, bad)); code(err) != "INVALID_ARGUMENT" {
			t.Errorf("%s: got %v", bad, err)
		}
	}
}

// Generating a prep pack previews without a request and posts once with --confirm.
func TestGeneratePrepPackPreviewsThenCommits(t *testing.T) {
	out, err := invoke(t, fixture(t), "interview-knowledge", "generate-prep-pack", "--application-id", applicationRow)
	if err != nil || out["submitted"] != false || out["impact"] == nil {
		t.Fatalf("preview %v, %v", out, err)
	}
	path := "/api/interview-knowledge/applications/" + applicationRow + "/prep-packs"
	env := fixture(t,
		exchange{method: "POST", path: path, status: http.StatusCreated, body: `{"version":1}`, want: `{}`},
		exchange{method: "POST", path: path, status: http.StatusCreated, body: `{"version":2}`, want: `{"targetRound":"second_interview"}`},
	)
	out, err = invoke(t, env, "interview-knowledge", "generate-prep-pack", "--application-id", applicationRow, "--confirm")
	if err != nil || out["submitted"] != true {
		t.Fatalf("commit %v, %v", out, err)
	}
	input := writeFile(t, `{"targetRound":"second_interview"}`)
	if _, err := invoke(t, env, "interview-knowledge", "generate-prep-pack", "--application-id", applicationRow, "--input", input, "--confirm"); err != nil {
		t.Fatal(err)
	}
}

func TestLostPrepPackIsAnUnknownOutcome(t *testing.T) {
	env := fixture(t, exchange{method: "POST", path: "/api/interview-knowledge/applications/" + applicationRow + "/prep-packs", status: http.StatusBadGateway})
	_, err := invoke(t, env, "interview-knowledge", "generate-prep-pack", "--application-id", applicationRow, "--confirm")
	if code(err) != "INTERVIEW_PREP_PACK_OUTCOME_UNKNOWN" {
		t.Fatalf("got %v", err)
	}
}

func TestMissingRouteIsNotDeployed(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: "/api/interview-knowledge/facets", status: http.StatusNotFound,
		body: `{"message":"Cannot GET /api/interview-knowledge/facets"}`})
	if _, err := invoke(t, env, "interview-knowledge", "facets"); code(err) != "INTERVIEW_KNOWLEDGE_API_NOT_DEPLOYED" {
		t.Fatalf("got %v", err)
	}
}

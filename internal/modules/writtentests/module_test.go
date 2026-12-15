package writtentests

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/contracts"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const (
	folder = "22222222-2222-4222-8222-222222222222"
	parent = "33333333-3333-4333-8333-333333333333"
	file   = "44444444-4444-4444-8444-444444444444"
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

func pdf(t *testing.T, name string, size int64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("%PDF-1.7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if size > 0 {
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func jsonBody(want string) func(*testing.T, *http.Request, []byte) {
	return func(t *testing.T, _ *http.Request, body []byte) {
		t.Helper()
		if string(body) != want {
			t.Fatalf("body %s, want %s", body, want)
		}
	}
}

// Every pinned operation has a command, and every command uses a pinned operation.
func TestCommandsCoverThePinnedOperations(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/written-tests/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var pinned []struct{ Method, Path string }
	if err := json.Unmarshal(raw, &pinned); err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(contracts.WrittenTestsOpenAPI, &snapshot); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, g := range []*group{libraryGroup, foldersGroup, filesGroup} {
		for name, s := range g.specs {
			key := strings.ToLower(s.method) + " " + s.path
			used[key] = true
			if snapshot.Paths[s.path][strings.ToLower(s.method)] == nil {
				t.Errorf("%s %s uses %s, which the contract snapshot lacks", g.name, name, key)
			}
		}
	}
	for _, op := range pinned {
		if !used[op.Method+" "+op.Path] {
			t.Errorf("no command for %s %s", op.Method, op.Path)
		}
	}
	if len(used) != len(pinned) {
		t.Errorf("commands use %d operations, contract pins %d", len(used), len(pinned))
	}
}

func TestReadsSendTheirOptions(t *testing.T) {
	env := fixture(t,
		exchange{method: "GET", path: "/api/written-test-library/contents", body: `{"folders":[],"files":[]}`},
		exchange{method: "GET", path: "/api/written-test-library/contents?folderId=" + folder, body: `{"folders":[]}`},
		exchange{method: "GET", path: "/api/written-test-library/search?q=Goldman+OA", body: `[]`},
		exchange{method: "GET", path: "/api/written-test-library/folders/tree", body: `[]`},
		exchange{method: "GET", path: "/api/written-test-library/files/" + file + "/download-url", body: `{"url":"https://s3.invalid/x"}`},
	)
	for _, argv := range [][]string{
		{"written-tests", "contents"},
		{"written-tests", "contents", "--folder-id", folder},
		{"written-tests", "search", "--keyword", "Goldman OA"},
		{"written-tests", "tree"},
		{"written-tests", "files", "download-url", "--file-id", file},
	} {
		if _, err := invoke(t, env, argv...); err != nil {
			t.Fatalf("%v: %v", argv, err)
		}
	}
}

func TestOptionsAreCheckedBeforeAnyRequest(t *testing.T) {
	env := fixture(t)
	for _, argv := range [][]string{
		{"written-tests", "contents", "--folder-id", "root"},
		{"written-tests", "search"},
		{"written-tests", "folders", "create", "--name", "OA/2026"},
		{"written-tests", "folders", "create", "--name", strings.Repeat("a", 256)},
		{"written-tests", "folders", "rename", "--folder-id", folder},
		{"written-tests", "folders", "move", "--folder-id", folder},
		{"written-tests", "folders", "move", "--folder-id", folder, "--parent-id", parent, "--to-root"},
		{"written-tests", "files", "move", "--file-id", file},
		{"written-tests", "files", "rename", "--file-id", file, "--name", `a\b.pdf`},
		{"written-tests", "files", "delete"},
	} {
		if _, err := invoke(t, env, argv...); code(err) != "INVALID_ARGUMENT" && err != clierr.Argument {
			t.Errorf("%v: got %v, want INVALID_ARGUMENT", argv, err)
		}
	}
}

// A folder write previews with the folder's contents and commits once with --confirm.
func TestFolderWritesPreviewThenCommit(t *testing.T) {
	current := exchange{method: "GET", path: "/api/written-test-library/contents?folderId=" + folder,
		body: `{"currentFolder":{"id":"` + folder + `","name":"Old"},"folders":[],"files":[]}`}
	out, err := invoke(t, fixture(t, current), "written-tests", "folders", "rename", "--folder-id", folder, "--name", "Goldman OA")
	if err != nil || out["submitted"] != false || out["current"] == nil {
		t.Fatalf("preview %v, %v", out, err)
	}
	rename := exchange{method: "PATCH", path: "/api/written-test-library/folders/" + folder,
		body: `{"id":"` + folder + `","name":"Goldman OA"}`, check: jsonBody(`{"name":"Goldman OA"}`)}
	out, err = invoke(t, fixture(t, current, rename), "written-tests", "folders", "rename", "--folder-id", folder, "--name", "Goldman OA", "--confirm")
	if err != nil || out["submitted"] != true {
		t.Fatalf("commit %v, %v", out, err)
	}

	root := exchange{method: "GET", path: "/api/written-test-library/contents", body: `{"folders":[]}`}
	create := exchange{method: "POST", path: "/api/written-test-library/folders", status: http.StatusCreated, body: `{}`,
		check: jsonBody(`{"name":"2026"}`)}
	if _, err := invoke(t, fixture(t, root, create), "written-tests", "folders", "create", "--name", "2026", "--confirm"); err != nil {
		t.Fatal(err)
	}
	move := exchange{method: "PATCH", path: "/api/written-test-library/folders/" + folder + "/move", body: `{}`,
		check: jsonBody(`{"parentId":null}`)}
	if _, err := invoke(t, fixture(t, current, move), "written-tests", "folders", "move", "--folder-id", folder, "--to-root", "--confirm"); err != nil {
		t.Fatal(err)
	}
}

// File writes have no record to read, so the preview sends nothing.
func TestFileWritesPreviewWithoutRequests(t *testing.T) {
	out, err := invoke(t, fixture(t), "written-tests", "files", "delete", "--file-id", file)
	if err != nil || out["submitted"] != false || !strings.Contains(out["impact"].(string), "cannot be restored") {
		t.Fatalf("preview %v, %v", out, err)
	}
	move := exchange{method: "PATCH", path: "/api/written-test-library/files/" + file + "/move", body: `{}`,
		check: jsonBody(`{"folderId":"` + parent + `"}`)}
	if _, err := invoke(t, fixture(t, move), "written-tests", "files", "move", "--file-id", file, "--folder-id", parent, "--confirm"); err != nil {
		t.Fatal(err)
	}
}

// Uploads follow the library page: one .pdf file of at most 50 MB.
func TestUploadChecksTheFileLikeThePage(t *testing.T) {
	env := fixture(t)
	for _, path := range []string{
		pdf(t, "notes.docx", 0),
		pdf(t, "big.pdf", maxPDFBytes+1),
		filepath.Join(t.TempDir(), "missing.pdf"),
	} {
		if _, err := invoke(t, env, "written-tests", "files", "upload", "--file", path); code(err) != "INVALID_ARGUMENT" {
			t.Errorf("%s: got %v, want INVALID_ARGUMENT", filepath.Base(path), err)
		}
	}
	empty := filepath.Join(t.TempDir(), "empty.pdf")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, env, "written-tests", "files", "upload", "--file", empty); code(err) != "INVALID_ARGUMENT" {
		t.Errorf("empty file: got %v", err)
	}
	if _, err := invoke(t, fixture(t, exchange{method: "GET", path: "/api/written-test-library/contents", body: `{}`}),
		"written-tests", "files", "upload", "--file", pdf(t, "Max.PDF", maxPDFBytes)); err != nil {
		t.Errorf("a 50 MB PDF: %v", err)
	}
}

// The upload sends a PDF part and the target folder, as the page does.
func TestUploadSendsAPDFPartAndTheFolder(t *testing.T) {
	path := pdf(t, "高盛 OA 2026.pdf", 0)
	listing := exchange{method: "GET", path: "/api/written-test-library/contents?folderId=" + folder, body: `{"files":[]}`}
	out, err := invoke(t, fixture(t, listing), "written-tests", "files", "upload", "--file", path, "--folder-id", folder)
	request, _ := out["request"].(map[string]any)
	if err != nil || out["submitted"] != false || request["file"] == nil || request["folderId"] != folder {
		t.Fatalf("preview %v, %v", out, err)
	}
	upload := exchange{method: "POST", path: "/api/written-test-library/files", status: http.StatusCreated, body: `{"id":"` + file + `"}`,
		check: func(t *testing.T, r *http.Request, body []byte) {
			_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil {
				t.Fatal(err)
			}
			form, err := multipart.NewReader(strings.NewReader(string(body)), params["boundary"]).ReadForm(1 << 20)
			if err != nil {
				t.Fatal(err)
			}
			if got := form.Value["folderId"]; len(got) != 1 || got[0] != folder {
				t.Errorf("folderId %v", got)
			}
			parts := form.File["file"]
			if len(parts) != 1 || parts[0].Filename != "高盛 OA 2026.pdf" || parts[0].Header.Get("Content-Type") != "application/pdf" {
				t.Fatalf("file part %+v", parts)
			}
		}}
	out, err = invoke(t, fixture(t, listing, upload), "written-tests", "files", "upload", "--file", path, "--folder-id", folder, "--confirm")
	if err != nil || out["submitted"] != true {
		t.Fatalf("commit %v, %v", out, err)
	}
}

func TestLostWriteIsAnUnknownOutcome(t *testing.T) {
	env := fixture(t, exchange{method: "DELETE", path: "/api/written-test-library/files/" + file, status: http.StatusBadGateway})
	if _, err := invoke(t, env, "written-tests", "files", "delete", "--file-id", file, "--confirm"); code(err) != "WRITTEN_TEST_OUTCOME_UNKNOWN" {
		t.Fatalf("got %v", err)
	}
}

func TestMissingRouteIsNotDeployed(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: "/api/written-test-library/folders/tree", status: http.StatusNotFound,
		body: `{"message":"Cannot GET /api/written-test-library/folders/tree"}`})
	if _, err := invoke(t, env, "written-tests", "tree"); code(err) != "WRITTEN_TESTS_API_NOT_DEPLOYED" {
		t.Fatalf("got %v", err)
	}
}

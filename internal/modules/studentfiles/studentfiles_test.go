package studentfiles

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/contracts"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const (
	studentID  = "11111111-1111-4111-8111-111111111111"
	contractID = "22222222-2222-4222-8222-222222222222"
	otherID    = "23232323-2323-4323-8323-232323232323"
	userID     = "33333333-3333-4333-8333-333333333333"
	passportID = "44444444-4444-4444-8444-444444444444"
	gapID      = "55555555-5555-4555-8555-555555555555"
	createdID  = "66666666-6666-4666-8666-666666666666"
	unknownID  = "77777777-7777-4777-8777-777777777777"
)

type route struct {
	method  string
	pattern *regexp.Regexp
	path    string
}

func pinnedRoutes(t *testing.T) []route {
	t.Helper()
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(contracts.StudentDocumentsOpenAPI, &spec); err != nil {
		t.Fatal(err)
	}
	var routes []route
	for path, methods := range spec.Paths {
		expr := strings.ReplaceAll(regexp.QuoteMeta(regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(path, "PARAM")), "PARAM", `[^/]+`)
		for method := range methods {
			routes = append(routes, route{strings.ToUpper(method), regexp.MustCompile("^" + expr + "$"), path})
		}
	}
	return routes
}

// fileRoute reports the routes this command uses from the shared bundle.
func fileRoute(path string) bool {
	return strings.HasPrefix(path, "/api/services/file-") ||
		slices.Contains([]string{"/api/files/upload", "/api/contracts/students/{studentId}/with-stats"}, path)
}

type fake struct {
	t           *testing.T
	routes      []route
	used        map[string]bool
	files       []file
	contracts   []contract
	fail        map[string]int
	applyOnFail bool
	body        map[string]any
	folders     []string
	writes      int
}

func str(value string) *string { return &value }

func newFake(t *testing.T) *fake {
	return &fake{
		t: t, routes: pinnedRoutes(t), used: map[string]bool{}, fail: map[string]int{},
		contracts: []contract{{ID: contractID, ContractNumber: "C-1", ProductName: "Offer", Status: "In progress"}},
		files: []file{
			{ID: passportID, Name: "passport.png", FileTypeCode: "passport_page", FileTypeName: names{Zh: "护照页"}, S3Key: "student-files/passport.png", Status: "active", CreatedAt: "2026-12-01T00:00:00Z"},
			{ID: gapID, Name: "gap.pdf", FileTypeCode: "gap_analysis", FileTypeName: names{Zh: "GAP分析"}, ContractID: str(otherID), S3Key: "student-files/gap.pdf", Status: "active", CreatedAt: "2026-12-02T00:00:00Z"},
		},
	}
}

func (f *fake) env(roles ...string) app.Env {
	return app.Env{
		Origin: "https://example.test", Identity: api.Identity{ID: userID, Roles: roles},
		Token: []byte("mock-access"), API: api.Client{HTTP: &http.Client{Transport: roundTrip(f.serve)}},
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func reply(status int, value any) *http.Response {
	raw, _ := json.Marshal(value)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(raw)))}
}

func (f *fake) serve(r *http.Request) (*http.Response, error) {
	path := r.URL.Path
	pinned := ""
	for _, rt := range f.routes {
		if rt.method == r.Method && rt.pattern.MatchString(path) {
			pinned = rt.path
		}
	}
	if pinned == "" {
		f.t.Errorf("request outside the contract snapshot: %s %s", r.Method, path)
		return reply(http.StatusNotFound, map[string]string{"message": "Cannot " + r.Method + " " + path}), nil
	}
	f.used[r.Method+" "+pinned] = true
	status, failing := f.fail[r.Method+" "+pinned]
	if failing && !f.applyOnFail {
		return reply(status, map[string]string{"message": "Internal server error"}), nil
	}
	answer := func(code int, value any) (*http.Response, error) {
		if failing {
			return reply(status, map[string]string{"message": "Internal server error"}), nil
		}
		return reply(code, value), nil
	}
	switch r.Method + " " + pinned {
	case "GET /api/services/file-management":
		if r.URL.Query().Get("studentId") != studentID || r.URL.Query().Get("status") != "active" {
			f.t.Fatalf("list query %v", r.URL.Query())
		}
		active := []file{}
		for _, row := range f.files {
			if row.Status == "active" {
				active = append(active, row)
			}
		}
		return reply(http.StatusOK, active), nil
	case "GET /api/services/file-types":
		return reply(http.StatusOK, []fileType{
			{Code: "passport_page", NameZh: "护照页", MaxSizeMb: 50, Active: true},
			{Code: "gap_analysis", NameZh: "GAP分析", MaxSizeMb: 10, Active: true, VisibleToStudent: true},
			{Code: "final_resume", NameZh: "简历定稿", MaxSizeMb: 50, Active: true},
			{Code: "others", NameZh: "其他文件", MaxSizeMb: 1e-5, Active: true},
		}), nil
	case "GET /api/contracts/students/{studentId}/with-stats":
		return reply(http.StatusOK, map[string]any{"data": f.contracts}), nil
	case "POST /api/files/upload":
		mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		form, err := multipart.NewReader(r.Body, params["boundary"]).ReadForm(1 << 20)
		if mediaType != "multipart/form-data" || err != nil || len(form.File["file"]) != 1 {
			f.t.Fatalf("storage form %q: %v", mediaType, err)
		}
		f.folders = append(f.folders, form.Value["folder"][0])
		name := form.File["file"][0].Filename
		return answer(http.StatusOK, map[string]any{"data": map[string]string{"s3Key": form.Value["folder"][0] + "/stored-" + name, "fileName": name}})
	case "POST /api/services/file-management/upload":
		f.writes++
		_ = json.NewDecoder(r.Body).Decode(&f.body)
		row := file{ID: createdID, Name: f.body["name"].(string), FileTypeCode: f.body["fileTypeCode"].(string), S3Key: f.body["s3Key"].(string), Status: "active", CreatedAt: "2026-12-11T00:00:00Z"}
		if id, ok := f.body["contractId"].(string); ok {
			row.ContractID = str(id)
		}
		f.files = append(f.files, row)
		return answer(http.StatusCreated, row)
	case "DELETE /api/services/file-management/{id}":
		f.writes++
		id := path[strings.LastIndex(path, "/")+1:]
		for i := range f.files {
			if f.files[i].ID == id {
				f.files[i].Status = "deleted"
			}
		}
		return answer(http.StatusOK, map[string]any{"code": 200, "data": nil})
	}
	f.t.Fatalf("unhandled %s %s", r.Method, path)
	return nil, nil
}

func invoke(t *testing.T, env app.Env, args ...string) (any, error) {
	t.Helper()
	registry := app.NewRegistry(Module)
	group, remaining, ok := registry.Lookup(append([]string{"student-files"}, args...))
	if !ok {
		t.Fatalf("unknown command %v", args)
	}
	call, err := group.Parse(remaining)
	if err != nil {
		return nil, err
	}
	return call.Run(context.Background(), env)
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var business *api.BusinessError
	var local *clierr.Error
	if errors.As(err, &business) && business.Code == code || errors.As(err, &local) && local.Code == code {
		return
	}
	t.Fatalf("error = %v, want %s", err, code)
}

func encode(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func write(t *testing.T, env app.Env, args ...string) (any, error) {
	t.Helper()
	plan := filepath.Join(t.TempDir(), "write.plan")
	if _, err := invoke(t, env, append(slices.Clone(args), "--out", plan)...); err != nil {
		return nil, err
	}
	return invoke(t, env, args[0], "--plan", plan, "--confirm")
}

func localFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("%PDF-1.4 file"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEveryFileRouteIsUsed(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	for _, step := range [][]string{{"list", "--student-id", studentID}, {"types"}} {
		if _, err := invoke(t, env, step...); err != nil {
			t.Fatalf("%v: %v", step, err)
		}
	}
	gap := localFile(t, "gap.pdf")
	if _, err := write(t, env, "upload", "--student-id", studentID, "--type", "gap_analysis", "--contract-id", contractID, "--file", gap); err != nil {
		t.Fatal(err)
	}
	if _, err := write(t, env, "delete", "--student-id", studentID, "--file-id", passportID); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.routes {
		if fileRoute(r.path) && !f.used[r.method+" "+r.path] {
			t.Errorf("pinned route never used: %s %s", r.method, r.path)
		}
	}
}

func TestRoles(t *testing.T) {
	for _, c := range []struct {
		roles []string
		args  []string
	}{
		{[]string{"mentor"}, []string{"list", "--student-id", studentID}},
		{[]string{"student"}, []string{"types"}},
		{[]string{"Sales"}, []string{"delete", "--student-id", studentID, "--file-id", passportID, "--out", "x.plan"}},
		{[]string{"PlacementCounselorManager"}, []string{"delete", "--student-id", studentID, "--file-id", passportID, "--out", "x.plan"}},
	} {
		f := newFake(t)
		_, err := invoke(t, f.env(c.roles...), c.args...)
		assertCode(t, err, "FORBIDDEN")
		if len(f.used) != 0 {
			t.Fatalf("roles %v reached the API", c.roles)
		}
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	for _, argv := range [][]string{
		{"list"},
		{"list", "--student-id", studentID, "--type", "Bad Type"},
		{"types", "--student-id", studentID},
		{"upload", "--student-id", studentID, "--type", "others", "--file", "a.pdf"},
		{"upload", "--student-id", studentID, "--file", "a.pdf", "--out", "a.plan"},
		{"delete", "--student-id", studentID, "--file-id", "nope", "--out", "a.plan"},
		{"delete", "--plan", "a.plan", "--confirm", "--file-id", passportID},
	} {
		if _, err := parseOptions(argv); !errors.Is(err, clierr.Argument) {
			t.Fatalf("%v: error = %v", argv, err)
		}
	}
}

func TestListFiltersByContractAndType(t *testing.T) {
	f := newFake(t)
	got, err := invoke(t, f.env("Sales"), "list", "--student-id", studentID, "--contract-id", contractID)
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, got); !strings.Contains(out, passportID) || strings.Contains(out, gapID) {
		t.Fatalf("contract filter: %s", out)
	}
	got, err = invoke(t, f.env("Counselor"), "list", "--student-id", studentID, "--type", "gap_analysis")
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, got); strings.Contains(out, passportID) || !strings.Contains(out, gapID) {
		t.Fatalf("type filter: %s", out)
	}
	got, err = invoke(t, f.env("Counselor"), "types")
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, got); !strings.Contains(out, `"code":"final_resume","nameZh":"简历定稿","nameEn":"","maxSizeMb":50,"active":true,"visibleToMentor":false,"visibleToStudent":false,"perContract":true,"uploadable":false`) {
		t.Fatalf("types: %s", out)
	}
}

func TestUploadChecksTypeAndContract(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	pdf := localFile(t, "doc.pdf")
	for _, c := range []struct {
		args []string
		code string
	}{
		{[]string{"--type", "final_resume"}, "FILE_TYPE_ARCHIVED"},
		{[]string{"--type", "bq_transcript"}, "FILE_TYPE_NOT_FOUND"},
		{[]string{"--type", "others"}, "FILE_TOO_LARGE"},
		{[]string{"--type", "gap_analysis"}, "CONTRACT_REQUIRED"},
		{[]string{"--type", "passport_page", "--contract-id", contractID}, "CONTRACT_NOT_APPLICABLE"},
		{[]string{"--type", "gap_analysis", "--contract-id", unknownID}, "STUDENT_FILE_CONTRACT_MISMATCH"},
	} {
		args := append([]string{"upload", "--student-id", studentID, "--file", pdf, "--out", filepath.Join(t.TempDir(), "u.plan")}, c.args...)
		_, err := invoke(t, env, args...)
		assertCode(t, err, c.code)
	}
	bad := filepath.Join(t.TempDir(), "notes.exe")
	_ = os.WriteFile(bad, []byte("x"), 0600)
	_, err := invoke(t, env, "upload", "--student-id", studentID, "--type", "others", "--file", bad, "--out", "x.plan")
	assertCode(t, err, "INVALID_STUDENT_FILE")

	f.contracts = []contract{}
	_, err = invoke(t, env, "upload", "--student-id", studentID, "--type", "gap_analysis", "--contract-id", contractID, "--file", pdf, "--out", filepath.Join(t.TempDir(), "u.plan"))
	assertCode(t, err, "CONTRACT_NOT_APPLICABLE")
	if f.writes != 0 {
		t.Fatalf("rejected previews wrote %d times", f.writes)
	}

	plan := filepath.Join(t.TempDir(), "upload.plan")
	if _, err := invoke(t, env, "upload", "--student-id", studentID, "--type", "gap_analysis", "--description", "第一版", "--file", pdf, "--out", plan); err != nil {
		t.Fatal(err)
	}
	f.fail["POST /api/services/file-management/upload"], f.applyOnFail = http.StatusInternalServerError, true
	got, err := invoke(t, env, "upload", "--plan", plan, "--confirm")
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, got); !strings.Contains(out, createdID) {
		t.Fatalf("upload result: %s", out)
	}
	if _, ok := f.body["contractId"]; ok || f.body["description"] != "第一版" || f.body["fileTypeCode"] != "gap_analysis" || !slices.Equal(f.folders, []string{"student-files"}) {
		t.Fatalf("register body %v folders %v", f.body, f.folders)
	}
	_, err = invoke(t, env, "upload", "--plan", plan, "--confirm")
	assertCode(t, err, "STALE_STUDENT_FILE_PLAN")
	if f.writes != 1 {
		t.Fatalf("writes = %d", f.writes)
	}
}

func TestDeleteReadsBack(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	_, err := invoke(t, env, "delete", "--student-id", studentID, "--file-id", unknownID, "--out", filepath.Join(t.TempDir(), "d.plan"))
	assertCode(t, err, "STUDENT_FILE_NOT_FOUND")
	f.fail["DELETE /api/services/file-management/{id}"] = http.StatusInternalServerError
	_, err = write(t, env, "delete", "--student-id", studentID, "--file-id", passportID)
	assertCode(t, err, "OUTCOME_UNKNOWN")
	var problem *clierr.Error
	if !errors.As(err, &problem) || problem.Details["fileId"] != passportID {
		t.Fatalf("details: %v", err)
	}
	f.applyOnFail = true
	if _, err := write(t, env, "delete", "--student-id", studentID, "--file-id", passportID); err != nil {
		t.Fatalf("applied delete: %v", err)
	}
}

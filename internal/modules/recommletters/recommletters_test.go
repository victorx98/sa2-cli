package recommletters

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
	userID     = "33333333-3333-4333-8333-333333333333"
	mentorID   = "44444444-4444-4444-8444-444444444444"
	onlineID   = "55555555-5555-4555-8555-555555555555"
	packageID  = "66666666-6666-4666-8666-666666666666"
	tenID      = "67676767-6767-4767-8767-676767676767"
	paperID    = "77777777-7777-4777-8777-777777777777"
	billedID   = "88888888-8888-4888-8888-888888888888"
	twinID     = "99999999-9999-4999-8999-999999999999"
	paperDocID = "12121212-1212-4212-8212-121212121212"
	unknownID  = "13131313-1313-4313-8313-131313131313"
	createdID  = "14141414-1414-4414-8414-141414141414"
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

// letterRoute reports the routes this command uses from the shared bundle.
func letterRoute(path string) bool {
	return strings.HasPrefix(path, "/api/services/recomm-letter") || slices.Contains([]string{
		"/api/files/upload", "/api/contracts/students/{studentId}/with-stats", "/api/mentors/find",
		"/api/students/{studentId}/contracts/{contractId}/entitlements/{serviceType}/balance",
	}, path)
}

type ref struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type row struct {
	ID            string  `json:"id"`
	StudentUserID string  `json:"studentUserId"`
	LetterType    *ref    `json:"letterType,omitempty"`
	PackageType   *ref    `json:"packageType,omitempty"`
	ServiceType   string  `json:"serviceType"`
	FileName      string  `json:"fileName"`
	S3Key         string  `json:"s3Key"`
	Status        string  `json:"status"`
	ContractID    *string `json:"contractId"`
	MentorUserID  *string `json:"mentorUserId"`
	BilledAt      *string `json:"billedAt"`
	CreatedAt     string  `json:"createdAt"`
}

type fake struct {
	t        *testing.T
	routes   []route
	used     map[string]bool
	letters  []row
	tree     []letterType
	balances map[string]balance
	fail     map[string]int
	// applyOnFail applies the write before answering with the failure status.
	applyOnFail bool
	bodies      map[string]map[string]any
	folders     []string
	writes      int
}

func str(value string) *string { return &value }

func newFake(t *testing.T) *fake {
	online := &ref{ID: onlineID, Code: "online_recomm_letter_package", Name: "网申推荐信(Package)"}
	five := &ref{ID: packageID, Code: "5_online", Name: "5 份"}
	return &fake{
		t: t, routes: pinnedRoutes(t), used: map[string]bool{}, fail: map[string]int{}, bodies: map[string]map[string]any{},
		balances: map[string]balance{"OnlineLetter": {Total: 3, Used: 1, Available: 2}, "PaperLetter": {Total: 1, Used: 1, Available: 0}},
		tree: []letterType{
			{ID: onlineID, TypeCode: "online_recomm_letter_package", TypeName: "网申推荐信(Package)", ServiceTypeCode: "OnlineLetter", Active: true, Children: []letterType{
				{ID: packageID, TypeCode: "5_online", TypeName: "5 份", ServiceTypeCode: "OnlineLetter", ParentID: str(onlineID), Active: true, Children: []letterType{}},
				{ID: tenID, TypeCode: "10_online", TypeName: "10 份", ServiceTypeCode: "OnlineLetter", ParentID: str(onlineID), Active: true, Children: []letterType{}},
			}},
		},
		letters: []row{
			{ID: billedID, StudentUserID: studentID, LetterType: online, PackageType: five, ServiceType: "OnlineLetter", FileName: "first.pdf", S3Key: "recomm-letters/first.pdf", Status: "uploaded", ContractID: str(contractID), MentorUserID: str(mentorID), BilledAt: str("2026-12-01T00:00:00Z"), CreatedAt: "2026-11-30T00:00:00Z"},
			{ID: twinID, StudentUserID: studentID, LetterType: online, PackageType: five, ServiceType: "OnlineLetter", FileName: "second.pdf", S3Key: "recomm-letters/second.pdf", Status: "uploaded", CreatedAt: "2026-12-02T00:00:00Z"},
			{ID: paperDocID, StudentUserID: studentID, LetterType: &ref{ID: paperID, Code: "paper_recomm_letter", Name: "纸质推荐信"}, ServiceType: "PaperLetter", FileName: "paper.docx", S3Key: "recomm-letters/paper.docx", Status: "uploaded", CreatedAt: "2026-12-03T00:00:00Z"},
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

func (f *fake) index(id string) int {
	return slices.IndexFunc(f.letters, func(r row) bool { return strings.EqualFold(r.ID, id) })
}

func (f *fake) serve(r *http.Request) (*http.Response, error) {
	f.t.Helper()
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
	parts := strings.Split(strings.Trim(path, "/"), "/")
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
	var body map[string]any
	if r.Method != http.MethodGet && r.Header.Get("Content-Type") == "application/json" {
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.bodies[r.Method+" "+pinned] = body
	}
	switch r.Method + " " + pinned {
	case "GET /api/services/recomm-letters/student/{studentUserId}":
		visible := []row{}
		for _, l := range f.letters {
			if l.Status == "uploaded" {
				visible = append(visible, l)
			}
		}
		return reply(http.StatusOK, map[string]any{"code": 200, "data": visible}), nil
	case "GET /api/services/recomm-letter-types":
		return reply(http.StatusOK, f.tree), nil
	case "GET /api/services/recomm-letter-types/{studentId}/available":
		return reply(http.StatusOK, map[string]any{"data": f.tree, "summary": map[string]any{"online": map[string]float64{"total": 3, "available": f.balances["OnlineLetter"].Available}, "paper": map[string]float64{"total": 1, "available": 0}}}), nil
	case "GET /api/contracts/students/{studentId}/with-stats":
		return reply(http.StatusOK, map[string]any{"data": []contract{{ID: contractID, ContractNumber: "C-1", ProductName: "Offer", Status: "active"}}}), nil
	case "GET /api/students/{studentId}/contracts/{contractId}/entitlements/{serviceType}/balance":
		b, ok := f.balances[parts[6]]
		if !ok {
			return reply(http.StatusOK, []balance{}), nil
		}
		return reply(http.StatusOK, []balance{b}), nil
	case "GET /api/mentors/find":
		if r.URL.Query().Get("mentorId") != mentorID {
			return reply(http.StatusOK, []mentor{}), nil
		}
		return reply(http.StatusOK, []mentor{{ID: mentorID, NameEn: "Test Mentor", Status: "active"}}), nil
	case "POST /api/files/upload":
		mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mediaType != "multipart/form-data" {
			f.t.Fatalf("storage content type %q", mediaType)
		}
		form, err := multipart.NewReader(r.Body, params["boundary"]).ReadForm(1 << 20)
		if err != nil || len(form.File["file"]) != 1 {
			f.t.Fatalf("storage form: %v", err)
		}
		f.folders = append(f.folders, form.Value["folder"][0])
		name := form.File["file"][0].Filename
		return answer(http.StatusOK, map[string]any{"code": 200, "data": map[string]string{"s3Key": form.Value["folder"][0] + "/stored-" + name, "fileName": name}})
	case "POST /api/services/recomm-letters/upload":
		f.writes++
		l := row{ID: createdID, StudentUserID: body["studentUserId"].(string), ServiceType: body["serviceType"].(string), FileName: body["fileName"].(string), S3Key: body["s3Key"].(string), Status: "uploaded", CreatedAt: "2026-12-11T00:00:00Z"}
		l.LetterType = &ref{ID: body["letterTypeId"].(string)}
		if pkg, ok := body["packageTypeId"].(string); ok {
			l.PackageType = &ref{ID: pkg}
		}
		f.letters = append(f.letters, l)
		return answer(http.StatusCreated, map[string]any{"code": 201, "data": map[string]string{"id": createdID}})
	case "POST /api/services/recomm-letters/{letterId}/bill":
		f.writes++
		i := f.index(parts[3])
		f.letters[i].MentorUserID, f.letters[i].ContractID, f.letters[i].BilledAt = str(body["mentorId"].(string)), str(body["contractId"].(string)), str("2026-12-11T00:00:00Z")
		b := f.balances[f.letters[i].ServiceType]
		b.Used, b.Available = b.Used+1, b.Available-1
		f.balances[f.letters[i].ServiceType] = b
		return answer(http.StatusOK, map[string]any{"code": 200})
	case "POST /api/services/recomm-letters/{letterId}/cancel-bill":
		f.writes++
		i := f.index(parts[3])
		f.letters[i].MentorUserID, f.letters[i].BilledAt = nil, nil
		b := f.balances[f.letters[i].ServiceType]
		b.Used, b.Available = b.Used-1, b.Available+1
		f.balances[f.letters[i].ServiceType] = b
		return answer(http.StatusOK, map[string]any{"code": 200})
	case "DELETE /api/services/recomm-letters/{letterId}":
		f.writes++
		f.letters[f.index(parts[3])].Status = "deleted"
		return answer(http.StatusOK, map[string]any{"code": 200, "data": nil})
	}
	f.t.Fatalf("unhandled %s %s", r.Method, path)
	return nil, nil
}

func invoke(t *testing.T, env app.Env, args ...string) (any, error) {
	t.Helper()
	registry := app.NewRegistry(Module)
	group, remaining, ok := registry.Lookup(append([]string{"recomm-letters"}, args...))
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

// write previews then confirms one write and returns the confirmation result.
func write(t *testing.T, env app.Env, args ...string) (any, error) {
	t.Helper()
	plan := filepath.Join(t.TempDir(), "write.plan")
	if _, err := invoke(t, env, append(slices.Clone(args), "--out", plan)...); err != nil {
		return nil, err
	}
	return invoke(t, env, args[0], "--plan", plan, "--confirm")
}

func letterFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("%PDF-1.4 letter"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEveryLetterRouteIsUsed(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	for _, step := range [][]string{{"list", "--student-id", studentID}, {"types"}, {"types", "--student-id", studentID}} {
		if _, err := invoke(t, env, step...); err != nil {
			t.Fatalf("%v: %v", step, err)
		}
	}
	file := letterFile(t, "推荐信.pdf")
	for _, step := range [][]string{
		{"upload", "--student-id", studentID, "--letter-type-id", onlineID, "--package-type-id", tenID, "--file", file},
		{"cancel-bill", "--student-id", studentID, "--letter-id", billedID},
		{"bill", "--student-id", studentID, "--letter-id", twinID, "--contract-id", contractID, "--mentor-id", mentorID},
		{"delete", "--student-id", studentID, "--letter-id", createdID},
	} {
		if _, err := write(t, env, step...); err != nil {
			t.Fatalf("%v: %v", step, err)
		}
	}
	for _, r := range f.routes {
		if letterRoute(r.path) && !f.used[r.method+" "+r.path] {
			t.Errorf("pinned route never used: %s %s", r.method, r.path)
		}
	}
}

func TestRoles(t *testing.T) {
	cases := []struct {
		roles []string
		args  []string
	}{
		{[]string{"mentor"}, []string{"list", "--student-id", studentID}},
		{[]string{"student"}, []string{"types", "--student-id", studentID}},
		{[]string{"Sales"}, []string{"delete", "--student-id", studentID, "--letter-id", twinID, "--out", "x.plan"}},
		{[]string{"PlacementCounselor"}, []string{"bill", "--student-id", studentID, "--letter-id", twinID, "--contract-id", contractID, "--mentor-id", mentorID, "--out", "x.plan"}},
	}
	for _, c := range cases {
		f := newFake(t)
		_, err := invoke(t, f.env(c.roles...), c.args...)
		assertCode(t, err, "FORBIDDEN")
		if len(f.used) != 0 {
			t.Fatalf("roles %v reached the API", c.roles)
		}
	}
	f := newFake(t)
	if _, err := invoke(t, f.env("Sales"), "list", "--student-id", studentID); err != nil {
		t.Fatalf("sales list: %v", err)
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	for _, argv := range [][]string{
		{"list"},
		{"list", "--student-id", "not-a-uuid"},
		{"show", "--student-id", studentID},
		{"upload", "--student-id", studentID, "--letter-type-id", onlineID, "--file", "a.pdf"},
		{"upload", "--student-id", studentID, "--file", "a.pdf", "--out", "a.plan"},
		{"bill", "--student-id", studentID, "--letter-id", twinID, "--contract-id", contractID, "--out", "a.plan"},
		{"bill", "--plan", "a.plan", "--confirm", "--student-id", studentID},
		{"cancel-bill", "--student-id", studentID, "--letter-id", twinID, "--description", strings.Repeat("长", 1001), "--out", "a.plan"},
		{"delete", "--student-id", studentID, "--letter-id", twinID, "--plan", "a.plan"},
	} {
		if _, err := parseOptions(argv); !errors.Is(err, clierr.Argument) {
			t.Fatalf("%v: error = %v", argv, err)
		}
	}
	if _, err := parseOptions([]string{"--help"}); err == nil {
		t.Fatal("help was not reported")
	}
}

func TestListMarksLettersBlockedBySameTypeBilling(t *testing.T) {
	f := newFake(t)
	got, err := invoke(t, f.env("Counselor"), "list", "--student-id", studentID)
	if err != nil {
		t.Fatal(err)
	}
	out := encode(t, got)
	for _, want := range []string{`"billingBlockedBy":"` + billedID + `"`, `"fileName":"paper.docx"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("list lacks %s: %s", want, out)
		}
	}
	if strings.Count(out, "billingBlockedBy") != 1 {
		t.Fatalf("only the unbilled twin is blocked: %s", out)
	}
}

func TestUploadChecksTypesAndResolvesLostResponse(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	file := letterFile(t, "letter.pdf")
	upload := func(extra ...string) []string {
		return append([]string{"upload", "--student-id", studentID, "--file", file, "--out", filepath.Join(t.TempDir(), "u.plan")}, extra...)
	}
	_, err := invoke(t, env, upload("--letter-type-id", paperID)...)
	assertCode(t, err, "RECOMM_LETTER_TYPE_UNAVAILABLE")
	_, err = invoke(t, env, upload("--letter-type-id", onlineID)...)
	assertCode(t, err, "PACKAGE_TYPE_REQUIRED")
	_, err = invoke(t, env, upload("--letter-type-id", onlineID, "--package-type-id", unknownID)...)
	assertCode(t, err, "PACKAGE_TYPE_NOT_APPLICABLE")
	bad := filepath.Join(t.TempDir(), "letter.txt")
	_ = os.WriteFile(bad, []byte("text"), 0600)
	_, err = invoke(t, env, "upload", "--student-id", studentID, "--letter-type-id", onlineID, "--package-type-id", packageID, "--file", bad, "--out", "x.plan")
	assertCode(t, err, "INVALID_RECOMM_LETTER_FILE")

	plan := filepath.Join(t.TempDir(), "upload.plan")
	if _, err := invoke(t, env, "upload", "--student-id", studentID, "--letter-type-id", onlineID, "--package-type-id", packageID, "--file", file, "--out", plan); err != nil {
		t.Fatal(err)
	}
	// Storage fails first: nothing is registered and the same plan still works.
	f.fail["POST /api/files/upload"] = http.StatusServiceUnavailable
	if _, err := invoke(t, env, "upload", "--plan", plan, "--confirm"); err == nil || f.writes != 0 {
		t.Fatalf("storage failure: err=%v writes=%d", err, f.writes)
	}
	delete(f.fail, "POST /api/files/upload")
	// The registration applies but its response is lost.
	f.fail["POST /api/services/recomm-letters/upload"], f.applyOnFail = http.StatusInternalServerError, true
	got, err := invoke(t, env, "upload", "--plan", plan, "--confirm")
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, got); !strings.Contains(out, `"submitted":true`) || !strings.Contains(out, createdID) {
		t.Fatalf("upload result: %s", out)
	}
	body := f.bodies["POST /api/services/recomm-letters/upload"]
	if body["serviceType"] != "OnlineLetter" || body["packageTypeId"] != packageID || body["fileName"] != "letter.pdf" || !slices.Equal(f.folders, []string{"recomm-letters"}) {
		t.Fatalf("register body %v folders %v", body, f.folders)
	}
	_, err = invoke(t, env, "upload", "--plan", plan, "--confirm")
	assertCode(t, err, "STALE_RECOMM_LETTER_PLAN")
	if f.writes != 1 {
		t.Fatalf("writes = %d", f.writes)
	}
}

func TestBillChecksRulesAndRefunds(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	bill := func(letterID string, extra ...string) []string {
		return append([]string{"bill", "--student-id", studentID, "--letter-id", letterID, "--contract-id", contractID, "--mentor-id", mentorID}, extra...)
	}
	for _, c := range []struct {
		args []string
		code string
	}{
		{bill(twinID), "RECOMM_LETTER_TYPE_ALREADY_BILLED"},
		{bill(billedID), "RECOMM_LETTER_ALREADY_BILLED"},
		{bill(paperDocID), "INSUFFICIENT_BALANCE"},
		{bill(unknownID), "RECOMM_LETTER_NOT_FOUND"},
		{[]string{"bill", "--student-id", studentID, "--letter-id", paperDocID, "--contract-id", unknownID, "--mentor-id", mentorID}, "RECOMM_LETTER_CONTRACT_MISMATCH"},
		{[]string{"cancel-bill", "--student-id", studentID, "--letter-id", twinID}, "RECOMM_LETTER_NOT_BILLED"},
		{[]string{"delete", "--student-id", studentID, "--letter-id", billedID}, "BILLED_RECOMM_LETTER_CANNOT_DELETE"},
	} {
		_, err := invoke(t, env, append(c.args, "--out", filepath.Join(t.TempDir(), "p.plan"))...)
		assertCode(t, err, c.code)
	}
	f.balances["PaperLetter"] = balance{Total: 2, Used: 1, Available: 1}
	_, err := invoke(t, env, "bill", "--student-id", studentID, "--letter-id", paperDocID, "--contract-id", contractID, "--mentor-id", unknownID, "--out", filepath.Join(t.TempDir(), "p.plan"))
	assertCode(t, err, "MENTOR_NOT_FOUND")
	if f.writes != 0 {
		t.Fatalf("rejected previews wrote %d times", f.writes)
	}

	plan := filepath.Join(t.TempDir(), "bill.plan")
	preview, err := invoke(t, env, append(bill(paperDocID, "--description", "改了两版"), "--out", plan)...)
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, preview); !strings.Contains(out, `"availableAfter":0`) || !strings.Contains(out, "Test Mentor") {
		t.Fatalf("bill preview: %s", out)
	}
	f.balances["PaperLetter"] = balance{Total: 3, Used: 1, Available: 2}
	_, err = invoke(t, env, "bill", "--plan", plan, "--confirm")
	assertCode(t, err, "STALE_RECOMM_LETTER_PLAN")
	got, err := write(t, env, bill(paperDocID, "--description", "改了两版")...)
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, got); !strings.Contains(out, `"availableQuantity":1`) {
		t.Fatalf("bill result: %s", out)
	}
	if body := f.bodies["POST /api/services/recomm-letters/{letterId}/bill"]; body["description"] != "改了两版" || body["contractId"] != contractID {
		t.Fatalf("bill body %v", body)
	}
	got, err = write(t, env, "cancel-bill", "--student-id", studentID, "--letter-id", paperDocID)
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, got); !strings.Contains(out, `"availableQuantity":2`) {
		t.Fatalf("cancel-bill result: %s", out)
	}
}

func TestUncertainWritesAreReadBack(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	f.fail["POST /api/services/recomm-letters/{letterId}/cancel-bill"] = http.StatusInternalServerError
	_, err := write(t, env, "cancel-bill", "--student-id", studentID, "--letter-id", billedID)
	assertCode(t, err, "OUTCOME_UNKNOWN")
	var problem *clierr.Error
	if !errors.As(err, &problem) || problem.Details["letterId"] != billedID {
		t.Fatalf("details: %v", err)
	}
	f.fail = map[string]int{"DELETE /api/services/recomm-letters/{letterId}": http.StatusInternalServerError}
	f.applyOnFail = true
	if _, err := write(t, env, "delete", "--student-id", studentID, "--letter-id", paperDocID); err != nil {
		t.Fatalf("applied delete: %v", err)
	}
}

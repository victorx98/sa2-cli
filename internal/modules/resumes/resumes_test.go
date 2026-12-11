package resumes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	studentID   = "11111111-1111-4111-8111-111111111111"
	contractID  = "22222222-2222-4222-8222-222222222222"
	userID      = "33333333-3333-4333-8333-333333333333"
	mentorID    = "44444444-4444-4444-8444-444444444444"
	analystID   = "55555555-5555-4555-8555-555555555555"
	engineerID  = "66666666-6666-4666-8666-666666666666"
	finalID     = "77777777-7777-4777-8777-777777777777"
	draftID     = "88888888-8888-4888-8888-888888888888"
	proxyID     = "99999999-9999-4999-8999-999999999999"
	scientistID = "12121212-1212-4212-8212-121212121212"
	unknownID   = "13131313-1313-4313-8313-131313131313"
)

type route struct {
	method  string
	pattern *regexp.Regexp
	path    string
}

// resumeRoute excludes routes that sibling commands own in the shared bundle.
func resumeRoute(path string) bool {
	return !strings.HasPrefix(path, "/api/services/recomm-letter") && !strings.HasPrefix(path, "/api/services/file-") &&
		path != "/api/files/upload"
}

// pinnedRoutes reads the routes from the embedded contract snapshot.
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

type fake struct {
	t        *testing.T
	routes   []route
	used     map[string]bool
	groups   map[string][]group
	hidden   map[string][]string
	proxy    []proxyFile
	balance  balance
	saved    *savedScore
	fail     map[string]int
	bodies   map[string]map[string]any
	keys     map[string][]string
	uploads  map[string]string
	writes   int
	version  int
	stageErr string
}

func newFake(t *testing.T) *fake {
	f := &fake{
		t: t, routes: pinnedRoutes(t), used: map[string]bool{}, fail: map[string]int{},
		bodies: map[string]map[string]any{}, keys: map[string][]string{}, uploads: map[string]string{},
		hidden:  map[string][]string{"domestic": {}, "overseas": {}},
		balance: balance{Total: 3, Used: 1, Available: 2},
		proxy:   []proxyFile{{ID: proxyID, FileName: "proxy.pdf"}},
	}
	f.groups = map[string][]group{
		"domestic": {},
		"overseas": {{
			JobTitleID: analystID, NameEn: "Data Analyst", NameZh: "数据分析师", JobTitleStatus: "active", GroupVersion: f.nextVersion(),
			Resumes: []file{
				{ID: finalID, FileName: "final.pdf", Status: "final", Purposes: []string{"mass", "proxy"}, FinalPurposes: []string{"mass", "proxy"}, ReviewPurposes: []string{}},
				{ID: draftID, FileName: "draft.pdf", Status: "uploaded", Purposes: []string{"mass"}, FinalPurposes: []string{}, ReviewPurposes: []string{}, CanChangeMarket: true},
			},
		}},
		"history": {},
	}
	return f
}

func (f *fake) nextVersion() string {
	f.version++
	return fmt.Sprintf("aaaaaaaa-aaaa-4aaa-8aaa-%012d", f.version)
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
	raw := []byte(nil)
	if value != nil {
		raw, _ = json.Marshal(value)
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(raw)))}
}

func (f *fake) find(resumeID string) (string, int, int) {
	for market, groups := range f.groups {
		for i, g := range groups {
			for j, r := range g.Resumes {
				if r.ID == resumeID {
					return market, i, j
				}
			}
		}
	}
	return "", -1, -1
}

func (f *fake) serve(r *http.Request) (*http.Response, error) {
	var pinned string
	for _, candidate := range f.routes {
		if candidate.method == r.Method && candidate.pattern.MatchString(r.URL.Path) {
			pinned = candidate.method + " " + candidate.path
		}
	}
	if pinned == "" {
		f.t.Fatalf("request outside the pinned contract: %s %s", r.Method, r.URL.Path)
	}
	f.used[pinned] = true
	if r.Method != http.MethodGet {
		f.writes++
	}
	if status, ok := f.fail[pinned]; ok {
		return reply(status, map[string]string{"message": "BOOM"}), nil
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/"), "/")
	body := map[string]any{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	f.bodies[pinned] = body
	if key := r.Header.Get("X-Idempotency-Key"); key != "" {
		f.keys[pinned] = append(f.keys[pinned], key)
	}
	switch pinned {
	case "GET /api/services/resumes/student/{studentId}/capabilities":
		return reply(200, map[string]bool{"manage": true, "upload": true, "addJob": true}), nil
	case "GET /api/services/resumes/student/{studentId}/markets/{marketCode}/management":
		return reply(200, f.groups[parts[5]]), nil
	case "GET /api/services/resumes/student/{studentId}/history":
		return reply(200, f.groups["history"]), nil
	case "GET /api/services/resumes/student/{studentId}/markets/{marketCode}/jobs/hidden":
		return reply(200, f.hidden[parts[5]]), nil
	case "PUT /api/services/resumes/student/{studentId}/markets/{marketCode}/jobs/{jobTitleId}":
		f.groups[parts[5]] = append(f.groups[parts[5]], group{JobTitleID: parts[7], NameEn: "Engineer", JobTitleStatus: "active", Resumes: []file{}})
		return reply(204, nil), nil
	case "PATCH /api/services/resumes/student/{studentId}/markets/{marketCode}/jobs/{jobTitleId}":
		for i := range f.groups[parts[5]] {
			if f.groups[parts[5]][i].JobTitleID == parts[7] {
				f.groups[parts[5]][i].JobTitleID = body["jobTitleId"].(string)
			}
		}
		return reply(204, nil), nil
	case "DELETE /api/services/resumes/student/{studentId}/markets/{marketCode}/jobs/{jobTitleId}":
		f.groups[parts[5]] = slices.DeleteFunc(f.groups[parts[5]], func(g group) bool { return g.JobTitleID == parts[7] })
		f.hidden[parts[5]] = append(f.hidden[parts[5]], parts[7])
		return reply(204, nil), nil
	case "POST /api/services/resumes/student/{studentId}/stage-upload":
		return f.stage(r)
	case "POST /api/services/resumes/upload":
		return f.register(r, body)
	case "PUT /api/services/resumes/student/{studentId}/{resumeId}/market":
		market, i, j := f.find(parts[4])
		moved := f.groups[market][i].Resumes[j]
		f.groups[market][i].Resumes = slices.Delete(f.groups[market][i].Resumes, j, j+1)
		target := body["marketCode"].(string)
		jobTitleID := f.groups[market][i].JobTitleID
		if findTab(f.groups[target], jobTitleID) == nil {
			f.groups[target] = append(f.groups[target], group{JobTitleID: jobTitleID, NameEn: "Data Analyst", GroupVersion: f.nextVersion(), Resumes: []file{}})
		}
		tab := findTab(f.groups[target], jobTitleID)
		tab.Resumes = append(tab.Resumes, moved)
		return reply(204, nil), nil
	case "PATCH /api/services/resumes/student/{studentId}/{resumeId}/purposes":
		market, i, j := f.find(parts[4])
		r := &f.groups[market][i].Resumes[j]
		for _, code := range body["add"].([]any) {
			r.Purposes = append(r.Purposes, code.(string))
		}
		for _, code := range body["remove"].([]any) {
			r.Purposes = slices.DeleteFunc(r.Purposes, func(p string) bool { return p == code })
		}
		return reply(204, nil), nil
	case "GET /api/services/resumes/{resumeId}/text":
		return reply(200, map[string]any{"data": map[string]string{"resumeId": parts[2], "fileName": "final.pdf", "text": "resume text"}}), nil
	case "POST /api/services/resumes/{resumeId}/ats-score":
		return reply(200, map[string]any{"data": map[string]any{"resumeId": parts[2], "result": map[string]int{"total": 70}, "savedAt": nil}}), nil
	case "GET /api/services/resumes/{resumeId}/ats-score":
		return reply(200, map[string]any{"data": f.saved}), nil
	case "POST /api/services/resumes/{resumeId}/ats-score/save":
		savedAt := "2026-12-11T00:00:00Z"
		f.saved = &savedScore{ResumeID: parts[2], JobTitle: "Data Analyst", SavedAt: &savedAt, Result: json.RawMessage(`{"total":70}`)}
		return reply(200, map[string]any{"data": f.saved}), nil
	case "POST /api/services/resumes/{resumeId}/set-final", "POST /api/services/resumes/{resumeId}/cancel-final":
		market, i, j := f.find(parts[2])
		g := &f.groups[market][i]
		for _, code := range body["purposes"].([]any) {
			for k := range g.Resumes {
				g.Resumes[k].FinalPurposes = slices.DeleteFunc(g.Resumes[k].FinalPurposes, func(p string) bool { return p == code })
			}
			if parts[3] == "set-final" {
				g.Resumes[j].FinalPurposes = append(g.Resumes[j].FinalPurposes, code.(string))
			}
		}
		for k := range g.Resumes {
			g.Resumes[k].Status = map[bool]string{true: "final", false: "uploaded"}[len(g.Resumes[k].FinalPurposes) > 0]
		}
		g.GroupVersion = f.nextVersion()
		return reply(200, map[string]any{"data": map[string]any{"id": parts[2]}}), nil
	case "POST /api/services/resumes/{resumeId}/bill":
		market, i, j := f.find(parts[2])
		mentor, billedAt := body["mentorId"].(string), "2026-12-11T00:00:00Z"
		f.groups[market][i].Resumes[j].MentorUserID, f.groups[market][i].Resumes[j].BilledAt = &mentor, &billedAt
		f.balance.Used++
		f.balance.Available--
		return reply(200, map[string]any{"data": map[string]any{"id": parts[2]}}), nil
	case "POST /api/services/resumes/{resumeId}/cancel-bill":
		market, i, j := f.find(parts[2])
		f.groups[market][i].Resumes[j].MentorUserID, f.groups[market][i].Resumes[j].BilledAt = nil, nil
		f.balance.Used--
		f.balance.Available++
		return reply(200, map[string]any{"data": map[string]any{"id": parts[2]}}), nil
	case "DELETE /api/services/resumes/{resumeId}":
		market, i, j := f.find(parts[2])
		f.groups[market][i].Resumes = slices.Delete(f.groups[market][i].Resumes, j, j+1)
		return reply(200, map[string]any{"data": nil}), nil
	case "GET /api/services/resumes/student/{studentId}/proxy-materials":
		return reply(200, f.proxy), nil
	case "POST /api/services/resumes/student/{studentId}/proxy-materials/{fileId}/migrate":
		f.proxy = []proxyFile{}
		f.groups[body["marketCode"].(string)][0].Resumes = append(f.groups[body["marketCode"].(string)][0].Resumes,
			file{ID: parts[5], FileName: "proxy.pdf", Status: "uploaded", Purposes: []string{"proxy"}})
		return reply(200, map[string]string{"resumeId": parts[5]}), nil
	case "DELETE /api/services/resumes/student/{studentId}/proxy-materials/{fileId}/duplicate":
		f.proxy = []proxyFile{}
		return reply(204, nil), nil
	case "GET /api/reference/job-titles/{id}":
		names := map[string]string{analystID: "Data Analyst", engineerID: "Data Engineer", scientistID: "Data Scientist"}
		if names[parts[2]] == "" {
			return reply(404, map[string]string{"message": "Not Found"}), nil
		}
		return reply(200, jobTitle{ID: parts[2], NameEn: names[parts[2]], NameZh: "岗位", Status: "active"}), nil
	case "GET /api/contracts/students/{studentId}/with-stats":
		return reply(200, map[string]any{"data": []contract{{ID: contractID, ContractNumber: "C-1", ProductName: "Plan", Status: "In progress"}}}), nil
	case "GET /api/students/{studentId}/contracts/{contractId}/entitlements/{serviceType}/balance":
		if parts[5] != "Resume" {
			f.t.Fatalf("balance for %s", parts[5])
		}
		return reply(200, []balance{f.balance}), nil
	case "GET /api/mentors/find":
		if r.URL.Query().Get("mentorId") != mentorID {
			return reply(200, []mentor{}), nil
		}
		return reply(200, []mentor{{ID: mentorID, NameEn: "Mentor"}}), nil
	}
	f.t.Fatalf("unhandled pinned route %s", pinned)
	return nil, nil
}

func (f *fake) stage(r *http.Request) (*http.Response, error) {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || r.Header.Get("X-Idempotency-Key") == "" {
		f.t.Fatalf("stage upload headers %v", r.Header)
	}
	part, err := multipart.NewReader(r.Body, params["boundary"]).NextPart()
	if err != nil || part.FormName() != "file" || part.Header.Get("Content-Type") != "application/pdf" {
		f.t.Fatalf("stage upload part %v %v", part, err)
	}
	content, _ := io.ReadAll(part)
	if string(content) != "%PDF-1.4 resume" {
		f.t.Fatalf("stage upload content %q", content)
	}
	return reply(201, map[string]string{"s3Key": "resumes/staged/one.pdf", "fileName": part.FileName()}), nil
}

func (f *fake) register(r *http.Request, body map[string]any) (*http.Response, error) {
	key := r.Header.Get("X-Idempotency-Key")
	if id := f.uploads[key]; id != "" {
		return reply(201, map[string]any{"data": map[string]string{"id": id}}), nil
	}
	id := fmt.Sprintf("bbbbbbbb-bbbb-4bbb-8bbb-%012d", len(f.uploads)+1)
	f.uploads[key] = id
	market, jobTitleID := body["marketCode"].(string), body["jobTitleId"].(string)
	if findTab(f.groups[market], jobTitleID) == nil {
		if body["addMarketJob"] != true {
			return reply(400, map[string]string{"message": "STUDENT_JOB_TITLE_NOT_FOUND"}), nil
		}
		f.groups[market] = append(f.groups[market], group{JobTitleID: jobTitleID, NameEn: body["jobTitle"].(string), GroupVersion: f.nextVersion(), Resumes: []file{}})
	}
	tab := findTab(f.groups[market], jobTitleID)
	tab.Resumes = append(tab.Resumes, file{ID: id, FileName: body["fileName"].(string), Status: "uploaded", Purposes: []string{"proxy"}, CanChangeMarket: true})
	return reply(201, map[string]any{"data": map[string]string{"id": id}}), nil
}

func invoke(t *testing.T, env app.Env, args ...string) (any, error) {
	t.Helper()
	registry := app.NewRegistry(Module)
	group, remaining, ok := registry.Lookup(append([]string{"resumes"}, args...))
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

func planPath(t *testing.T, name string) string { return filepath.Join(t.TempDir(), name+".plan") }

func TestEveryPinnedRouteIsUsed(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	dir := t.TempDir()
	resume := filepath.Join(dir, "resume.pdf")
	if err := os.WriteFile(resume, []byte("%PDF-1.4 resume"), 0600); err != nil {
		t.Fatal(err)
	}
	steps := [][]string{
		{"list", "--student-id", studentID},
		{"text", "--resume-id", finalID},
		{"jobs", "hidden", "--student-id", studentID, "--market", "overseas"},
		{"ats", "get", "--resume-id", finalID},
		{"ats", "check", "--resume-id", finalID},
		{"proxy", "list", "--student-id", studentID},
	}
	for _, step := range steps {
		if _, err := invoke(t, env, step...); err != nil {
			t.Fatalf("%v: %v", step, err)
		}
	}
	writes := [][]string{
		{"upload", "--student-id", studentID, "--contract-id", contractID, "--market", "domestic", "--job-title-id", engineerID, "--purposes", "proxy", "--file", resume},
		{"purposes", "--student-id", studentID, "--resume-id", draftID, "--add", "proxy"},
		{"set-final", "--student-id", studentID, "--resume-id", draftID, "--purposes", "mass"},
		{"cancel-final", "--student-id", studentID, "--resume-id", draftID, "--purposes", "mass"},
		{"ats", "save", "--student-id", studentID, "--resume-id", finalID},
		{"bill", "--student-id", studentID, "--resume-id", draftID, "--contract-id", contractID, "--mentor-id", mentorID},
		{"cancel-bill", "--student-id", studentID, "--resume-id", draftID},
		{"move", "--student-id", studentID, "--resume-id", draftID, "--market", "domestic"},
		{"delete", "--student-id", studentID, "--resume-id", draftID},
		{"jobs", "add", "--student-id", studentID, "--market", "overseas", "--job-title-id", engineerID},
		{"proxy", "migrate", "--student-id", studentID, "--file-id", proxyID, "--market", "overseas", "--job-title-id", analystID, "--purposes", "proxy"},
	}
	for i, step := range writes {
		plan := filepath.Join(dir, fmt.Sprintf("step-%d.plan", i))
		action := step[0]
		if action == "jobs" || action == "ats" || action == "proxy" {
			action += " " + step[1]
		}
		if _, err := invoke(t, env, append(slices.Clone(step), "--out", plan)...); err != nil {
			t.Fatalf("preview %v: %v", step, err)
		}
		head := strings.Fields(action)
		if _, err := invoke(t, env, append(head, "--plan", plan, "--confirm")...); err != nil {
			t.Fatalf("confirm %v: %v", step, err)
		}
	}
	// The move above left an empty Data Analyst tab in the domestic market.
	for i, step := range [][]string{
		{"jobs", "remove", "--student-id", studentID, "--market", "domestic", "--job-title-id", analystID},
		{"proxy", "discard-duplicate", "--student-id", studentID, "--file-id", proxyID},
	} {
		if step[0] == "proxy" {
			f.proxy = []proxyFile{{ID: proxyID, FileName: "proxy.pdf"}}
		}
		plan := filepath.Join(dir, fmt.Sprintf("tail-%d.plan", i))
		if _, err := invoke(t, env, append(slices.Clone(step), "--out", plan)...); err != nil {
			t.Fatalf("preview %v: %v", step, err)
		}
		if _, err := invoke(t, env, step[0], step[1], "--plan", plan, "--confirm"); err != nil {
			t.Fatalf("confirm %v: %v", step, err)
		}
	}
	f.groups["domestic"] = append(f.groups["domestic"], group{JobTitleID: analystID, NameEn: "Data Analyst", GroupVersion: f.nextVersion(), Resumes: []file{}})
	plan := filepath.Join(dir, "replace.plan")
	replace := []string{"jobs", "replace", "--student-id", studentID, "--market", "domestic", "--job-title-id", analystID, "--new-job-title-id", scientistID}
	if _, err := invoke(t, env, append(replace, "--out", plan)...); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, env, "jobs", "replace", "--plan", plan, "--confirm"); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.routes {
		if !resumeRoute(r.path) {
			continue
		}
		if !f.used[r.method+" "+r.path] {
			t.Errorf("pinned route never used: %s %s", r.method, r.path)
		}
	}
}

func TestRoles(t *testing.T) {
	for _, roles := range [][]string{{"mentor"}, {"student"}, {"Sales"}, {"PlacementCounselorManager"}, nil} {
		f := newFake(t)
		_, err := invoke(t, f.env(roles...), "list", "--student-id", studentID)
		assertCode(t, err, "FORBIDDEN")
		if len(f.used) != 0 {
			t.Fatalf("roles %v reached the API", roles)
		}
	}
	f := newFake(t)
	if _, err := invoke(t, f.env("PlacementCounselor"), "list", "--student-id", studentID); err != nil {
		t.Fatal(err)
	}
	_, err := invoke(t, f.env("PlacementCounselor"), "bill", "--student-id", studentID, "--resume-id", draftID,
		"--contract-id", contractID, "--mentor-id", mentorID, "--out", planPath(t, "bill"))
	assertCode(t, err, "FORBIDDEN")
}

func TestParseRejectsInvalidInput(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	out := planPath(t, "x")
	for _, args := range [][]string{
		{"list"},
		{"list", "--student-id", "not-a-uuid"},
		{"list", "--student-id", studentID, "--market", "europe"},
		{"set-final", "--student-id", studentID, "--resume-id", draftID, "--purposes", "mass"},
		{"set-final", "--student-id", studentID, "--resume-id", draftID, "--purposes", "mass,unknown", "--out", out},
		{"move", "--student-id", studentID, "--resume-id", draftID, "--market", "history", "--out", out},
		{"purposes", "--student-id", studentID, "--resume-id", draftID, "--out", out},
		{"purposes", "--student-id", studentID, "--resume-id", draftID, "--add", "mass", "--remove", "mass", "--out", out},
		{"bill", "--student-id", studentID, "--resume-id", draftID, "--contract-id", contractID, "--mentor-id", mentorID, "--description", strings.Repeat("x", 1001), "--out", out},
		{"delete", "--plan", out, "--confirm", "--student-id", studentID},
		{"jobs"},
		{"jobs", "rename", "--student-id", studentID},
		{"text", "--resume-id", draftID, "--out", out},
	} {
		_, err := invoke(t, env, args...)
		assertCode(t, err, "INVALID_ARGUMENT")
	}
	if len(f.used) != 0 {
		t.Fatal("invalid input reached the API")
	}
}

func TestListShowsMarketsHistoryAndLegacyGroups(t *testing.T) {
	f := newFake(t)
	f.groups["history"] = []group{{NameEn: "Old title", GroupVersion: f.nextVersion(), Resumes: []file{{ID: proxyID, FileName: "old.pdf", Status: "final"}}}}
	output, err := invoke(t, f.env("Counselor"), "list", "--student-id", studentID)
	if err != nil {
		t.Fatal(err)
	}
	raw := encode(t, output)
	for _, want := range []string{`"capabilities":{`, `"domestic":[]`, `"overseas":[{`, `"history":[{`, `"needsWeb":true`, `"reviewPurposes":[]`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("list output lacks %s: %s", want, raw)
		}
	}
	if strings.Count(raw, `"needsWeb":true`) != 1 {
		t.Fatalf("only the legacy history group needs the web page: %s", raw)
	}
}

func TestSetFinalSendsObservedHoldersAndRejectsStalePlans(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	plan := planPath(t, "final")
	preview, err := invoke(t, env, "set-final", "--student-id", studentID, "--resume-id", draftID, "--purposes", "mass", "--out", plan)
	if err != nil {
		t.Fatal(err)
	}
	if raw := encode(t, preview); !strings.Contains(raw, `"replaces":[{"fileName":"final.pdf","purpose":"mass","resumeId":"`+finalID+`"}]`) || f.writes != 0 {
		t.Fatalf("preview = %s, writes = %d", raw, f.writes)
	}
	version := f.groups["overseas"][0].GroupVersion
	result, err := invoke(t, env, "set-final", "--plan", plan, "--confirm")
	if err != nil {
		t.Fatal(err)
	}
	body := f.bodies["POST /api/services/resumes/{resumeId}/set-final"]
	if encode(t, body) != `{"expectedFinals":[{"purpose":"mass","resumeId":"`+finalID+`"}],"expectedGroupVersion":"`+version+`","purposes":["mass"]}` {
		t.Fatalf("set-final body = %s", encode(t, body))
	}
	if raw := encode(t, result); !strings.Contains(raw, `"finalPurposes":["mass"]`) || !strings.Contains(raw, `"submitted":true`) {
		t.Fatalf("result = %s", raw)
	}

	plan = planPath(t, "cancel")
	if _, err := invoke(t, env, "cancel-final", "--student-id", studentID, "--resume-id", finalID, "--purposes", "proxy", "--out", plan); err != nil {
		t.Fatal(err)
	}
	f.groups["overseas"][0].GroupVersion = f.nextVersion()
	writes := f.writes
	_, err = invoke(t, env, "cancel-final", "--plan", plan, "--confirm")
	assertCode(t, err, "STALE_RESUME_PLAN")
	if f.writes != writes {
		t.Fatal("a stale plan was submitted")
	}
	_, err = invoke(t, env, "set-final", "--plan", plan, "--confirm")
	assertCode(t, err, "INVALID_PLAN_FILE")
	other := env
	other.Identity.ID = mentorID
	_, err = invoke(t, other, "cancel-final", "--plan", plan, "--confirm")
	assertCode(t, err, "INVALID_PLAN_FILE")
}

func TestFinalChecksStopBeforeWriting(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	cases := []struct {
		args []string
		code string
	}{
		{[]string{"set-final", "--resume-id", draftID, "--purposes", "proxy"}, "FINAL_PURPOSE_NOT_APPLICABLE"},
		{[]string{"set-final", "--resume-id", finalID, "--purposes", "mass"}, "NO_CHANGE"},
		{[]string{"cancel-final", "--resume-id", draftID, "--purposes", "mass"}, "FINAL_PURPOSE_NOT_HELD"},
		{[]string{"purposes", "--resume-id", finalID, "--remove", "mass"}, "CANCEL_FINAL_PURPOSE_FIRST"},
		{[]string{"purposes", "--resume-id", draftID, "--add", "mass"}, "NO_CHANGE"},
		{[]string{"delete", "--resume-id", finalID}, "RESUME_IS_FINAL"},
		{[]string{"move", "--resume-id", finalID, "--market", "domestic"}, "RESUME_MARKET_FINAL"},
		{[]string{"move", "--resume-id", draftID, "--market", "overseas"}, "NO_CHANGE"},
		{[]string{"ats", "save", "--resume-id", draftID}, "RESUME_NOT_FINAL"},
		{[]string{"cancel-bill", "--resume-id", draftID}, "RESUME_NOT_BILLED"},
		{[]string{"set-final", "--resume-id", "abababab-abab-4bab-8bab-abababababab", "--purposes", "mass"}, "RESUME_NOT_FOUND"},
	}
	for i, tc := range cases {
		head := tc.args[:1]
		rest := tc.args[1:]
		if tc.args[0] == "ats" {
			head, rest = tc.args[:2], tc.args[2:]
		}
		args := append(append(slices.Clone(head), "--student-id", studentID), rest...)
		_, err := invoke(t, env, append(args, "--out", planPath(t, fmt.Sprint(i)))...)
		assertCode(t, err, tc.code)
	}
	f.groups["overseas"][0].Resumes[1].ReviewPurposes = []string{"mass"}
	_, err := invoke(t, env, "set-final", "--student-id", studentID, "--resume-id", draftID, "--purposes", "mass", "--out", planPath(t, "legacy"))
	assertCode(t, err, "RESUME_NEEDS_WEB")
	if f.writes != 0 {
		t.Fatalf("writes = %d", f.writes)
	}
}

func TestUploadUsesOneIdempotencyKey(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	dir := t.TempDir()
	resume := filepath.Join(dir, "简历 v1.pdf")
	if err := os.WriteFile(resume, []byte("%PDF-1.4 resume"), 0600); err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(dir, "upload.plan")
	args := []string{"upload", "--student-id", studentID, "--contract-id", contractID, "--market", "domestic", "--job-title-id", engineerID, "--purposes", "proxy,mass"}
	preview, err := invoke(t, env, append(slices.Clone(args), "--file", resume, "--out", plan)...)
	if err != nil {
		t.Fatal(err)
	}
	if raw := encode(t, preview); !strings.Contains(raw, `"addsTab":true`) || !strings.Contains(raw, `"nameEn":"Data Engineer"`) || f.writes != 0 {
		t.Fatalf("preview = %s", raw)
	}
	first, err := invoke(t, env, "upload", "--plan", plan, "--confirm")
	if err != nil {
		t.Fatal(err)
	}
	again, err := invoke(t, env, "upload", "--plan", plan, "--confirm")
	if err != nil || encode(t, first) != encode(t, again) {
		t.Fatalf("replay = %v, %v", again, err)
	}
	stageKeys := f.keys["POST /api/services/resumes/student/{studentId}/stage-upload"]
	uploadKeys := f.keys["POST /api/services/resumes/upload"]
	if len(stageKeys) != 2 || len(uploadKeys) != 2 || stageKeys[0] != stageKeys[1] || stageKeys[0] != uploadKeys[0] || uploadKeys[0] != uploadKeys[1] {
		t.Fatalf("keys = %v / %v", stageKeys, uploadKeys)
	}
	body := encode(t, f.bodies["POST /api/services/resumes/upload"])
	for _, want := range []string{`"addMarketJob":true`, `"jobTitle":"Data Engineer"`, `"s3Key":"resumes/staged/one.pdf"`, `"purposes":["proxy","mass"]`, `"fileName":"简历 v1.pdf"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("upload body lacks %s: %s", want, body)
		}
	}
	if len(findTab(f.groups["domestic"], engineerID).Resumes) != 1 {
		t.Fatal("the replay created a second resume")
	}

	plan = filepath.Join(dir, "changed.plan")
	if _, err := invoke(t, env, append(slices.Clone(args), "--file", resume, "--out", plan)...); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resume, []byte("%PDF-1.4 changed"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = invoke(t, env, "upload", "--plan", plan, "--confirm")
	assertCode(t, err, "STALE_RESUME_PLAN")

	for _, name := range []string{"resume.txt", "empty.pdf"} {
		path := filepath.Join(dir, name)
		content := []byte("x")
		if name == "empty.pdf" {
			content = nil
		}
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
		_, err = invoke(t, env, append(slices.Clone(args), "--file", path, "--out", filepath.Join(dir, name+".plan"))...)
		assertCode(t, err, "INVALID_RESUME_FILE")
	}
	_, err = invoke(t, env, "upload", "--student-id", studentID, "--contract-id", contractID, "--market", "domestic",
		"--job-title-id", unknownID, "--purposes", "proxy", "--file", resume, "--out", filepath.Join(dir, "title.plan"))
	assertCode(t, err, "JOB_TITLE_NOT_FOUND")
}

func TestBillShowsBalanceAndChecksEntitlement(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	plan := planPath(t, "bill")
	args := []string{"bill", "--student-id", studentID, "--resume-id", draftID, "--contract-id", contractID, "--mentor-id", mentorID, "--description", " polished "}
	preview, err := invoke(t, env, append(slices.Clone(args), "--out", plan)...)
	if err != nil {
		t.Fatal(err)
	}
	if raw := encode(t, preview); !strings.Contains(raw, `"availableAfter":1`) || !strings.Contains(raw, `"nameEn":"Mentor"`) || !strings.Contains(raw, `"contractNumber":"C-1"`) {
		t.Fatalf("preview = %s", raw)
	}
	result, err := invoke(t, env, "bill", "--plan", plan, "--confirm")
	if err != nil {
		t.Fatal(err)
	}
	if body := encode(t, f.bodies["POST /api/services/resumes/{resumeId}/bill"]); body != `{"contractId":"`+contractID+`","description":"polished","mentorId":"`+mentorID+`","serviceType":"Resume","studentId":"`+studentID+`"}` {
		t.Fatalf("bill body = %s", body)
	}
	if raw := encode(t, result); !strings.Contains(raw, `"balanceAfter":{"exists":true,"totalQuantity":3,"consumedQuantity":2,"heldQuantity":0,"availableQuantity":1}`) {
		t.Fatalf("result = %s", raw)
	}
	_, err = invoke(t, env, append(slices.Clone(args), "--out", planPath(t, "again"))...)
	assertCode(t, err, "RESUME_ALREADY_BILLED")

	f = newFake(t)
	f.balance = balance{Total: 1, Used: 1}
	_, err = invoke(t, f.env("Counselor"), append(slices.Clone(args), "--out", planPath(t, "empty"))...)
	assertCode(t, err, "INSUFFICIENT_BALANCE")
	f = newFake(t)
	args[8] = unknownID
	_, err = invoke(t, f.env("Counselor"), append(slices.Clone(args), "--out", planPath(t, "mentor"))...)
	assertCode(t, err, "MENTOR_NOT_FOUND")
}

func TestUncertainWritesAreReportedAsUnknown(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	plan := planPath(t, "final")
	if _, err := invoke(t, env, "set-final", "--student-id", studentID, "--resume-id", draftID, "--purposes", "mass", "--out", plan); err != nil {
		t.Fatal(err)
	}
	f.fail["POST /api/services/resumes/{resumeId}/set-final"] = http.StatusBadGateway
	_, err := invoke(t, env, "set-final", "--plan", plan, "--confirm")
	assertCode(t, err, "OUTCOME_UNKNOWN")
	var problem *clierr.Error
	if !errors.As(err, &problem) || problem.Details["resumeId"] != draftID || problem.Details["action"] != "set-final" {
		t.Fatalf("details = %#v", problem)
	}
	delete(f.fail, "POST /api/services/resumes/{resumeId}/set-final")
	f.fail["POST /api/services/resumes/{resumeId}/cancel-final"] = http.StatusConflict
	plan = planPath(t, "cancel")
	if _, err := invoke(t, env, "cancel-final", "--student-id", studentID, "--resume-id", finalID, "--purposes", "proxy", "--out", plan); err != nil {
		t.Fatal(err)
	}
	_, err = invoke(t, env, "cancel-final", "--plan", plan, "--confirm")
	assertCode(t, err, "BOOM")
}

func TestJobTabsAndProxyMaterials(t *testing.T) {
	f := newFake(t)
	env := f.env("Counselor")
	_, err := invoke(t, env, "jobs", "remove", "--student-id", studentID, "--market", "overseas", "--job-title-id", analystID, "--out", planPath(t, "remove"))
	assertCode(t, err, "RESUME_MARKET_JOB_NOT_EMPTY")
	_, err = invoke(t, env, "jobs", "add", "--student-id", studentID, "--market", "overseas", "--job-title-id", analystID, "--out", planPath(t, "add"))
	assertCode(t, err, "NO_CHANGE")
	_, err = invoke(t, env, "jobs", "replace", "--student-id", studentID, "--market", "overseas", "--job-title-id", engineerID, "--new-job-title-id", analystID, "--out", planPath(t, "replace"))
	assertCode(t, err, "RESUME_MARKET_JOB_NOT_FOUND")

	plan := planPath(t, "replace-ok")
	preview, err := invoke(t, env, "jobs", "replace", "--student-id", studentID, "--market", "overseas", "--job-title-id", analystID, "--new-job-title-id", engineerID, "--out", plan)
	if err != nil || !strings.Contains(encode(t, preview), `"movesResumes":2`) {
		t.Fatalf("preview = %v, %v", preview, err)
	}
	if _, err := invoke(t, env, "jobs", "replace", "--plan", plan, "--confirm"); err != nil {
		t.Fatal(err)
	}
	if f.groups["overseas"][0].JobTitleID != engineerID {
		t.Fatal("tab was not replaced")
	}

	_, err = invoke(t, env, "proxy", "migrate", "--student-id", studentID, "--file-id", draftID, "--market", "overseas", "--job-title-id", engineerID, "--purposes", "proxy", "--out", planPath(t, "missing"))
	assertCode(t, err, "PROXY_FILE_UNAVAILABLE")
	plan = planPath(t, "migrate")
	if _, err := invoke(t, env, "proxy", "migrate", "--student-id", studentID, "--file-id", proxyID, "--market", "overseas", "--job-title-id", engineerID, "--purposes", "proxy,referral", "--out", plan); err != nil {
		t.Fatal(err)
	}
	result, err := invoke(t, env, "proxy", "migrate", "--plan", plan, "--confirm")
	if err != nil || !strings.Contains(encode(t, result), `"id":"`+proxyID+`"`) {
		t.Fatalf("migrate = %v, %v", result, err)
	}
	if body := encode(t, f.bodies["POST /api/services/resumes/student/{studentId}/proxy-materials/{fileId}/migrate"]); body != `{"jobTitleId":"`+engineerID+`","marketCode":"overseas","purposes":["proxy","referral"]}` {
		t.Fatalf("migrate body = %s", body)
	}
}

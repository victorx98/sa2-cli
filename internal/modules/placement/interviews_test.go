package placement

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/victorx98/sa2-cli/contracts"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const (
	viewerID  = "44444444-4444-4444-8444-444444444444"
	otherApp  = "55555555-5555-4555-8555-555555555555"
	contractA = "66666666-6666-4666-8666-666666666666"
)

// interviewServer is a small SA2: one student, their applications and the
// registrations the signed-in user can open.
type interviewServer struct {
	t       *testing.T
	served  bool // the student is on the user's team
	visible bool // registered applications are on the user's list
	apps    map[string]map[string]any
	history map[string][]map[string]any
	calls   []string
	bodies  map[string]map[string]any
	headers map[string]http.Header
	// fail answers a write instead of applying it; lose applies it and drops the response.
	fail map[string]int
	lose string
}

func newInterviewServer(t *testing.T) *interviewServer {
	return &interviewServer{t: t, served: true, visible: true, apps: map[string]map[string]any{}, history: map[string][]map[string]any{},
		bodies: map[string]map[string]any{}, headers: map[string]http.Header{}, fail: map[string]int{}}
}

func (s *interviewServer) add(id, kind, status string, rounds map[string]any) {
	if rounds == nil {
		rounds = map[string]any{}
	}
	s.apps[id] = map[string]any{"type": kind, "status": status, "rounds": rounds, "company": "Acme", "title": "Analyst"}
	s.history[id] = []map[string]any{{"newStatus": status, "changedAt": "2026-12-01T00:00:00Z", "changeMetadata": map[string]any{}}}
}

func (s *interviewServer) registered(id string) bool {
	return slices.ContainsFunc(s.history[id], func(row map[string]any) bool {
		status, _ := row["newStatus"].(string)
		return registersInterview(status)
	})
}

func (s *interviewServer) record(id, status string, metadata map[string]any) {
	s.history[id] = append(s.history[id], map[string]any{"previousStatus": s.apps[id]["status"], "newStatus": status,
		"changedAt": "2026-12-02T00:00:00Z", "changeMetadata": metadata})
	s.apps[id]["status"] = status
}

func (s *interviewServer) row(id string) map[string]any {
	a := s.apps[id]
	rounds := map[string]any{}
	for _, name := range interviewRounds {
		rounds[name] = map[string]any{"status": nil, "at": nil, "participation": nil}
		if state, ok := a["rounds"].(map[string]any)[name]; ok {
			rounds[name] = state
		}
	}
	teacher := []any{}
	if id, ok := a["teacher"]; ok {
		teacher = append(teacher, map[string]any{"id": id, "name": "Teacher"})
	}
	return map[string]any{"id": id, "studentId": studentID, "rounds": rounds,
		"item": map[string]any{"id": id, "applicationType": a["type"], "status": a["status"], "companyName": a["company"], "jobTitle": a["title"],
			"gotOfferAt": a["offerAt"], "receiveInterviewTime": a["receivedAt"], "interviewRemarks": a["remarks"],
			"student": map[string]any{"nameEn": "Test Student", "email": "private@example.invalid"}},
		"values": map[string]any{"interviewRemarks": a["remarks"], "companyName": a["company"], "proxyTeacher": teacher, "offerAccepted": a["accepted"]}}
}

func (s *interviewServer) serve(r *http.Request) (int, any) {
	path := r.URL.Path
	var body map[string]any
	if r.Body != nil && !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
	}
	key := r.Method + " " + path
	s.calls = append(s.calls, key)
	s.bodies[key], s.headers[key] = body, r.Header.Clone()
	if status, ok := s.fail[key]; ok {
		return status, map[string]any{"message": "rejected by fixture"}
	}
	id := ""
	if parts := strings.Split(path, "/"); strings.HasPrefix(path, interviewGrid+"/") && len(parts) > 4 {
		id = parts[3]
	} else if strings.HasPrefix(path, interviewWrite+"/") {
		id = parts[4]
	} else if strings.HasPrefix(path, interviewHistory+"/") {
		id = parts[5]
	}
	metadata := map[string]any{"idempotencyKey": r.Header.Get("X-Idempotency-Key")}
	switch {
	case key == "GET "+studentDirectory:
		data := []any{}
		if s.served || r.URL.Query().Get("scope") == "all" {
			data = append(data, map[string]any{"id": studentID, "nameEn": "Test Student", "nameZh": "测试"})
		}
		return 200, map[string]any{"data": data}
	case key == "POST "+interviewGrid+"/query":
		rows := []any{}
		for id := range s.apps {
			if s.visible && s.registered(id) {
				rows = append(rows, s.row(id))
			}
		}
		return 201, map[string]any{"rows": rows, "total": len(rows), "page": 1, "pageSize": 200, "groups": []any{}}
	case key == "GET "+interviewGrid+"/candidates":
		rows := []any{}
		for id, a := range s.apps {
			rows = append(rows, map[string]any{"id": id, "applicationType": a["type"], "status": a["status"], "companyName": a["company"],
				"jobTitle": a["title"], "registered": s.registered(id), "match": "company", "proxyTeacher": a["candidateTeacher"]})
		}
		return 200, rows
	case key == "GET "+interviewGrid+"/student-grade":
		return 200, map[string]any{"grade": "A"}
	case key == "GET "+interviewGrid+"/people-options":
		return 200, []any{map[string]any{"id": viewerID, "name": "Vera Viewer"}}
	case key == "GET "+interviewGrid+"/layout":
		return 200, map[string]any{"fields": []any{
			map[string]any{"key": "interviewRemarks", "type": "text", "editable": true},
			map[string]any{"key": "companyName", "type": "text", "editable": true},
			map[string]any{"key": "proxyTeacher", "type": "people", "editable": true},
			map[string]any{"key": "studentGrade", "type": "enum", "editable": false},
			map[string]any{"key": "firstInterviewAt", "type": "date", "editable": true},
			map[string]any{"key": "offerAccepted", "type": "enum", "options": []any{"yes", "no"}, "editable": true}}}
	case key == "GET "+applicationsQuery:
		data := []any{}
		for id, a := range s.apps {
			data = append(data, map[string]any{"id": id, "studentId": studentID, "status": a["status"], "applicationType": a["type"]})
		}
		return 200, map[string]any{"data": data, "page": 1, "pageSize": 100, "totalPages": 1}
	case strings.HasPrefix(key, "GET "+studentContracts):
		return 200, map[string]any{"data": []any{map[string]any{"id": contractA, "contractNumber": "C-1"}}}
	case strings.HasPrefix(key, "GET "+interviewHistory):
		if !s.registered(id) {
			return 404, map[string]any{"message": "Interview registration not found"}
		}
		return 200, s.history[id]
	case key == "POST /api/files/upload":
		_ = r.ParseMultipartForm(1 << 20)
		return 201, map[string]any{"data": map[string]any{"s3Key": r.FormValue("folder") + "/stored.png", "fileName": "offer.png"}}
	case strings.HasSuffix(path, "/upload") && r.Method == "DELETE":
		return 204, nil
	case strings.HasSuffix(path, "/register"):
		s.add(id, body["applicationType"].(string), "submitted", nil)
		s.record(id, "interview_invitation", metadata)
		return 204, nil
	case strings.HasSuffix(path, "/register-existing"):
		s.record(id, "interview_invitation", metadata)
		return 204, nil
	case strings.Contains(path, "/rounds/"):
		rounds := s.apps[id]["rounds"].(map[string]any)
		name := path[strings.LastIndex(path, "/")+1:]
		state, _ := rounds[name].(map[string]any)
		if state == nil {
			state = map[string]any{"status": nil, "at": nil, "participation": nil}
		}
		next := map[string]any{"status": state["status"], "at": state["at"], "participation": state["participation"]}
		for from, to := range map[string]string{"status": "status", "interviewAt": "at", "participation": "participation"} {
			if value, ok := body[from]; ok {
				next[to] = value
			}
		}
		rounds[name] = next
		return 200, next
	case strings.HasSuffix(path, "/offer"):
		s.apps[id]["offerAt"] = body["at"]
		s.record(id, "got_offer", metadata)
		return 204, nil
	case strings.HasSuffix(path, "/milestone"):
		s.apps[id][map[string]string{"gotOfferAt": "offerAt", "receiveInterviewTime": "receivedAt"}[body["field"].(string)]] = body["at"]
		return 204, nil
	case strings.HasSuffix(path, "/cell"):
		target := map[string]string{"interviewRemarks": "remarks", "companyName": "company", "proxyTeacher": "teacher", "offerAccepted": "accepted"}
		s.apps[id][target[body["field"].(string)]] = body["value"]
		return 204, nil
	case key == "POST "+interviewGrid+"/delete":
		for _, id := range body["applicationIds"].([]any) {
			s.history[id.(string)] = nil
			s.apps[id.(string)]["status"] = "submitted"
		}
		return 200, map[string]any{"deleted": 1}
	case strings.HasPrefix(path, interviewWrite+"/") && strings.HasSuffix(path, "/status"):
		s.record(id, body["status"].(string), metadata)
		return 204, nil
	case strings.HasPrefix(path, applicationsWrite+"/") && strings.HasSuffix(path, "/status"):
		return 200, map[string]any{"data": map[string]any{"id": appID, "status": body["status"]}}
	}
	s.t.Errorf("unexpected request %s", key)
	return 500, nil
}

func (s *interviewServer) env(roles ...string) app.Env {
	transport := testkit.Transport(func(r *http.Request) (*http.Response, error) {
		status, body := s.serve(r)
		if s.lose != "" && strings.HasSuffix(r.URL.Path, s.lose) {
			return nil, io.ErrUnexpectedEOF
		}
		raw := []byte{}
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	return app.Env{API: api.Client{HTTP: &http.Client{Transport: transport}}, Origin: "https://fixture.invalid", Token: []byte("fixture"),
		Identity: api.Identity{ID: viewerID, Roles: roles}}
}

// run goes through the registry, as main does, so the confirmation policy applies.
func (s *interviewServer) run(roles []string, argv ...string) (map[string]any, error) {
	s.t.Helper()
	command, rest, ok := app.NewRegistry(Module).Lookup(argv)
	if !ok {
		s.t.Fatalf("no command for %v", argv)
	}
	invocation, err := command.Parse(rest)
	if err != nil {
		return nil, err
	}
	out, err := invocation.Run(s.t.Context(), s.env(roles...))
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(out)
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		s.t.Fatal(err)
	}
	return result, nil
}

// write previews and confirms one interview-registrations command.
func (s *interviewServer) write(roles []string, action string, argv ...string) (map[string]any, map[string]any, error) {
	s.t.Helper()
	plan := filepath.Join(s.t.TempDir(), "write.plan")
	preview, err := s.run(roles, append([]string{"interview-registrations", action, "--out", plan}, argv...)...)
	if err != nil {
		return nil, nil, err
	}
	result, err := s.run(roles, "interview-registrations", action, "--plan", plan, "--confirm")
	return preview, result, err
}

func (s *interviewServer) called(key string) bool { return slices.Contains(s.calls, key) }

func failure(err error) string {
	if public, ok := clierr.Public(err); ok {
		return public.Code
	}
	if rejected, ok := err.(*api.BusinessError); ok {
		return rejected.Code
	}
	return ""
}

func wantCode(t *testing.T, err error, want string) {
	t.Helper()
	if failure(err) != want {
		t.Fatalf("got %v (%s), want %s", err, failure(err), want)
	}
}

var (
	counselor = []string{"Counselor"}
	teacher   = []string{"PlacementCounselor"}
	manager   = []string{"PlacementCounselorManager"}
	target    = []string{"--student-id", studentID, "--id", appID}
	past      = time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	recent    = time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	future    = time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
)

func with(base []string, more ...string) []string { return append(slices.Clone(base), more...) }

func round(status, at string) map[string]any {
	return map[string]any{"status": status, "at": at, "participation": nil}
}

func TestInterviewStatusGoesToOneCommandPerPerson(t *testing.T) {
	change := func(status string) []string {
		return with([]string{"applications", "status", "--status", status}, target...)
	}
	counselorBD := []string{"Counselor", "BD"}
	for _, tc := range []struct {
		name            string
		roles           []string
		from, to        string
		served, visible bool
		redirected      bool
	}{
		{"counselor, registered", counselor, "interview_invitation", "interviewed", true, true, true},
		{"counselor, not registered yet", counselor, "submitted", "interview_scheduled", true, true, true},
		{"rejected after an interview", counselor, "interviewed", "rejected", true, true, true},
		{"rejected without an interview", counselor, "submitted", "rejected", true, true, false},
		{"back to submitted", counselor, "interviewed", "submitted", true, true, false},
		{"placement manager", manager, "submitted", "got_offer", false, true, true},
		{"placement manager, rejected after an interview", manager, "interviewed", "rejected", false, true, true},
		{"placement manager, rejected without one", manager, "submitted", "rejected", false, true, false},
		{"BD only", []string{"BD"}, "submitted", "interviewed", false, false, false},
		{"mentor only", []string{"Mentor"}, "submitted", "got_offer", false, false, false},
		{"counselor and BD, own student", counselorBD, "submitted", "interviewed", true, true, true},
		{"counselor and BD, someone else's student", counselorBD, "submitted", "interviewed", false, false, false},
		{"counselor and BD, registered by someone else", counselorBD, "interview_scheduled", "interviewed", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newInterviewServer(t)
			s.served, s.visible = tc.served, tc.visible
			s.add(appID, "bd", tc.from, nil)
			out, err := s.run(tc.roles, change(tc.to)...)
			if tc.redirected {
				wantCode(t, err, "USE_INTERVIEW_REGISTRATIONS")
				return
			}
			if err != nil || out["submitted"] != false || out["to"] != tc.to {
				t.Fatalf("preview %v %v", out, err)
			}
			onlyHere := len(tc.roles) == 2
			if (out["route"] != nil) != onlyHere {
				t.Fatalf("route explanation %v", out["route"])
			}
		})
	}
	// The proxy teacher of an application records it even without the student on the team.
	s := newInterviewServer(t)
	s.served = false
	s.add(appID, "proxy", "submitted", nil)
	s.apps[appID]["candidateTeacher"] = map[string]any{"id": viewerID}
	_, err := s.run(teacher, change("interviewed")...)
	wantCode(t, err, "USE_INTERVIEW_REGISTRATIONS")
}

func TestRegisterExistingApplication(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "proxy", "submitted", nil)
	base := with(target, "--stage", "interview_invitation", "--received-at", past)
	_, _, err := s.write(counselor, "register", base...)
	wantCode(t, err, "INTERVIEW_ATTACHMENT_REQUIRED")

	image := filepath.Join(t.TempDir(), "offer.png")
	if err := os.WriteFile(image, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, result, err := s.write(counselor, "register", with(base, "--file", image)...)
	if err != nil || preview["submitted"] != false || result["verified"] != true {
		t.Fatalf("preview %v result %v err %v", preview, result, err)
	}
	route := "POST " + interviewWrite + "/" + appID + "/register-existing"
	body := s.bodies[route]
	if body["attachmentUrl"] != "interview-registrations/"+appID+"/stored.png" || body["attachmentType"] != "screenshot" ||
		body["studentId"] != studentID || body["businessTimezone"] != "America/New_York" || body["stage"] != "interview_invitation" {
		t.Fatalf("sent %v", body)
	}
	if s.headers[route].Get("X-Idempotency-Key") == "" {
		t.Fatal("no idempotency key")
	}
	_, _, err = s.write(counselor, "register", with(base, "--file", image)...)
	wantCode(t, err, "INTERVIEW_ALREADY_REGISTERED")

	s.served = false
	s.add(otherApp, "proxy", "submitted", nil)
	_, _, err = s.write(counselor, "register", "--student-id", studentID, "--id", otherApp, "--stage", "first_interview", "--received-at", past, "--interview-at", future)
	wantCode(t, err, "FORBIDDEN")
}

func TestRegisterNewApplicationShowsSimilarOnes(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "proxy", "submitted", nil)
	argv := []string{"--student-id", studentID, "--type", "proxy", "--company", "Acme", "--job-title", "Analyst", "--job-link", "https://jobs.example/1",
		"--contract-id", contractA, "--stage", "interview_invitation", "--received-at", past, "--attachment-url", "https://mail.example/1"}
	preview, result, err := s.write(counselor, "register", argv...)
	if err != nil || result["verified"] != true {
		t.Fatalf("result %v err %v", result, err)
	}
	if similar := preview["similarApplications"].([]any); len(similar) != 1 || preview["contract"].(map[string]any)["contractNumber"] != "C-1" {
		t.Fatalf("preview %v", preview)
	}
	if created := result["applicationId"].(string); created != preview["applicationId"] || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(created) {
		t.Fatalf("created %v", created)
	}
	argv[11] = strings.Repeat("7", 8) + contractA[8:]
	_, _, err = s.write(counselor, "register", argv...)
	wantCode(t, err, "INTERVIEW_CONTRACT_MISMATCH")
}

func TestRejectedWriteRemovesItsUpload(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "direct", "interviewed", map[string]any{"first_interview": round("interviewed", past)})
	image := filepath.Join(t.TempDir(), "offer.png")
	if err := os.WriteFile(image, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.fail["PUT "+interviewGrid+"/"+appID+"/offer"] = 400
	if _, _, err := s.write(counselor, "offer", with(target, "--at", recent, "--file", image)...); err == nil {
		t.Fatal("the rejection was hidden")
	}
	if !s.called("DELETE " + interviewWrite + "/" + appID + "/upload") {
		t.Fatal("the unused upload was left behind")
	}
}

func TestRoundRules(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   string
		roles  []string
		argv   []string
		rounds map[string]any
		want   string
	}{
		{"new round needs a status", "proxy", counselor, []string{"--round", "second_interview", "--interview-at", recent}, nil, "ROUND_STATUS_REQUIRED"},
		{"new round needs a time", "proxy", counselor, []string{"--round", "first_interview", "--status", "interviewed"}, nil, "INTERVIEW_TIME_REQUIRED"},
		{"earlier round keeps its status", "proxy", counselor, []string{"--round", "first_interview", "--status", "rejected"},
			map[string]any{"first_interview": round("interviewed", past), "second_interview": round("interview_scheduled", future)}, "ROUND_NOT_LATEST"},
		{"referral needs evidence", "referral", counselor, []string{"--round", "first_interview", "--status", "interviewed"},
			map[string]any{"first_interview": round("interview_scheduled", past)}, "INTERVIEW_ATTACHMENT_REQUIRED"},
		{"attachment without a change", "proxy", counselor, []string{"--round", "first_interview", "--interview-at", recent, "--attachment-url", "https://x.example"},
			map[string]any{"first_interview": round("interviewed", past)}, "ATTACHMENT_NOT_APPLICABLE"},
		{"proxy teacher cannot answer participation", "proxy", teacher, []string{"--round", "first_interview", "--participation", "yes"}, nil, "FORBIDDEN"},
		{"termination needs a reason", "proxy", counselor, []string{"--round", "first_interview", "--status", "interview_terminated"}, nil, "INVALID_ARGUMENT"},
		{"held", "proxy", counselor, []string{"--round", "first_interview", "--status", "interviewed", "--participation", "yes"},
			map[string]any{"first_interview": round("interview_scheduled", past)}, ""},
		{"participation before the round", "proxy", counselor, []string{"--round", "first_interview", "--participation", "pending"}, nil, ""},
		{"rescheduled", "proxy", teacher, []string{"--round", "first_interview", "--interview-at", future},
			map[string]any{"first_interview": round("interview_scheduled", past)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newInterviewServer(t)
			s.add(appID, tc.kind, "interview_invitation", tc.rounds)
			_, result, err := s.write(tc.roles, "round", with(target, tc.argv...)...)
			if tc.want != "" {
				wantCode(t, err, tc.want)
				return
			}
			if err != nil || result["verified"] != true {
				t.Fatalf("result %v err %v", result, err)
			}
		})
	}
}

func TestInterviewImpactNamesBilling(t *testing.T) {
	for _, tc := range []struct {
		kind, status string
		notes        int
	}{{"direct", "got_offer", 0}, {"bd", "got_offer", 0}, {"proxy", "interviewed", 1}, {"referral", "interviewed", 2}, {"referral", "interview_scheduled", 0}} {
		if got := interviewImpact(tc.kind, tc.status); len(got) != tc.notes {
			t.Errorf("%s %s: %v", tc.kind, tc.status, got)
		}
	}
}

func TestInterviewPlanGoesStale(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "proxy", "interview_invitation", nil)
	plan := filepath.Join(t.TempDir(), "status.plan")
	if _, err := s.run(counselor, with([]string{"interview-registrations", "status", "--status", "rejected", "--at", recent, "--out", plan}, target...)...); err != nil {
		t.Fatal(err)
	}
	s.apps[appID]["remarks"] = "changed by someone else"
	_, err := s.run(counselor, "interview-registrations", "status", "--plan", plan, "--confirm")
	wantCode(t, err, "STALE_INTERVIEW_PLAN")
	if s.called("POST " + interviewWrite + "/" + appID + "/status") {
		t.Fatal("a stale plan was submitted")
	}
	s.visible = false
	_, err = s.run(counselor, "interview-registrations", "status", "--plan", plan, "--confirm")
	wantCode(t, err, "INTERVIEW_REGISTRATION_NOT_FOUND")
}

func TestLostInterviewResponseIsReadBack(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "direct", "interview_invitation", nil)
	s.lose = "/milestone"
	s.apps[appID]["receivedAt"] = past
	_, result, err := s.write(counselor, "correct-time", with(target, "--field", "receiveInterviewTime", "--at", recent)...)
	if err != nil || result["verified"] != true {
		t.Fatalf("result %v err %v", result, err)
	}
	s.lose = ""
	s.fail["PATCH "+interviewGrid+"/"+appID+"/milestone"] = 502
	_, _, err = s.write(counselor, "correct-time", with(target, "--field", "receiveInterviewTime", "--at", past)...)
	wantCode(t, err, "PLACEMENT_OUTCOME_UNKNOWN")
}

func TestUpdateChecksTheField(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "proxy", "interviewed", nil)
	for field, want := range map[string]string{"studentGrade": "INTERVIEW_FIELD_NOT_EDITABLE", "firstInterviewAt": "INTERVIEW_FIELD_HAS_COMMAND",
		"offerAccepted": "OFFER_REQUIRED", "cf_abcdefgh": "INTERVIEW_FIELD_NOT_FOUND", "proxyTeacher": "INVALID_ARGUMENT"} {
		_, _, err := s.write(counselor, "update", with(target, "--field", field, "--value", "yes")...)
		wantCode(t, err, want)
	}
	for _, change := range [][]string{{"--field", "interviewRemarks", "--value", "line one\nline two"}, {"--field", "interviewRemarks", "--clear"}, {"--field", "proxyTeacher", "--value", viewerID}} {
		_, result, err := s.write(counselor, "update", with(target, change...)...)
		if err != nil || result["verified"] != true {
			t.Fatalf("%v: %v %v", change, result, err)
		}
	}
	s.apps[appID]["type"] = "referral"
	_, _, err := s.write(counselor, "update", with(target, "--field", "companyName", "--value", "Beta")...)
	wantCode(t, err, "REFERRAL_FOLLOWS_JOB")
}

func TestRemoveRegistrations(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "proxy", "interviewed", nil)
	s.add(otherApp, "referral", "interviewed", nil)
	both := []string{"--student-id", studentID, "--id", appID + "," + otherApp}
	_, _, err := s.write(counselor, "remove", target...)
	wantCode(t, err, "FORBIDDEN")
	_, _, err = s.write(manager, "remove", both...)
	wantCode(t, err, "REGISTRATION_NOT_REMOVABLE")
	if s.called("POST " + interviewGrid + "/delete") {
		t.Fatal("a refused removal was sent")
	}
	preview, result, err := s.write(manager, "remove", target...)
	if err != nil || result["verified"] != true || result["applicationStatus"].(map[string]any)[appID] != "submitted" || len(preview["impact"].([]any)) == 0 {
		t.Fatalf("preview %v result %v err %v", preview, result, err)
	}
	if body := s.bodies["POST "+interviewGrid+"/delete"]; body["withApplications"] != false {
		t.Fatalf("sent %v", body)
	}
}

func TestInterviewListBuildsFilters(t *testing.T) {
	s := newInterviewServer(t)
	s.add(appID, "proxy", "interviewed", map[string]any{"first_interview": round("interviewed", "2026-12-01T20:00:00Z")})
	out, err := s.run(counselor, "interview-registrations", "list", "--status", "interviewed,got_offer", "--from", "2026-12-01", "--to", "2026-12-31",
		"--filter", "firstParticipation:isEmpty", "--filter", "proxyTeacher:in:"+viewerID, "--group-by", "proxyTeacher", "--timezone", "Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	filters := canonical(s.bodies["POST "+interviewGrid+"/query"]["filters"])
	if want := `[{"field":"status","operator":"in","value":["interviewed","got_offer"]},{"field":"receiveInterviewTime","operator":"between","value":["2026-12-01","2026-12-31"]},` +
		`{"field":"firstParticipation","operator":"isEmpty","value":null},{"field":"proxyTeacher","operator":"in","value":["` + viewerID + `"]}]`; filters != want {
		t.Fatalf("filters %s", filters)
	}
	row := out["registrations"].([]any)[0].(map[string]any)
	if at := row["rounds"].(map[string]any)["first_interview"].(map[string]any)["at"]; at != "2026-12-02T04:00:00+08:00" {
		t.Fatalf("round at %v", at)
	}
	if strings.Contains(canonical(out), "private@example.invalid") || out["groups"] == nil {
		t.Fatalf("output %v", out)
	}
	out, err = s.run(counselor, "interview-registrations", "list", "--student-id", studentID)
	if err != nil || out["total"] != float64(1) || s.bodies["POST "+interviewGrid+"/query"]["search"] != "Test Student" {
		t.Fatalf("student list %v %v", out, err)
	}
	_, err = s.run([]string{"BD"}, "interview-registrations", "list")
	wantCode(t, err, "FORBIDDEN")
}

func TestInterviewArgumentsAreCheckedBeforeAnyRequest(t *testing.T) {
	registry := app.NewRegistry(Module)
	out := []string{"--out", "x.plan"}
	for _, argv := range [][]string{
		{"list", "--filter", "unknown:isEmpty"}, {"list", "--filter", "status"}, {"list", "--filter", "counselor:in:Vera"}, {"list", "--filter", "submittedAt:between:2026-12-01"},
		{"list", "--group-by", "jobLink"}, {"list", "--sort", "counselor"}, {"list", "--page-size", "30"}, {"list", "--student-id", studentID, "--page", "2"},
		{"list", "--from", "2026-12-31", "--to", "2026-12-01"}, {"get", "--id", appID}, {"people", "--field", "student"},
		with([]string{"register", "--student-id", studentID, "--stage", "got_offer", "--received-at", past}, out...),
		with(with([]string{"register", "--stage", "first_interview", "--received-at", past}, target...), out...),
		with(with([]string{"register", "--stage", "first_interview", "--received-at", future, "--interview-at", past}, target...), out...),
		with(with([]string{"register", "--stage", "got_offer", "--received-at", past, "--company", "Acme"}, target...), out...),
		with([]string{"register", "--student-id", studentID, "--type", "proxy", "--company", "A", "--job-title", "B", "--job-link", "https://x.example", "--stage", "got_offer", "--received-at", past}, out...),
		with(with([]string{"round", "--round", "first_interview"}, target...), out...),
		with(with([]string{"round", "--round", "second_interview", "--participation", "pending"}, target...), out...),
		with(with([]string{"status", "--status", "interviewed", "--at", past}, target...), out...),
		with(with([]string{"offer", "--at", "2026-12-01"}, target...), out...),
		with(with([]string{"offer", "--at", past, "--file", "a.png", "--attachment-url", "https://x.example"}, target...), out...),
		with(with([]string{"update", "--field", "interviewRemarks", "--value", "x", "--clear"}, target...), out...),
		with([]string{"offer", "--at", past}, target...),
		with([]string{"offer", "--plan", "x.plan", "--confirm"}, target...),
		{"offer", "--plan", "x.plan"}, {"unknown"},
	} {
		if err := registry.Validate(append([]string{"interview-registrations"}, argv...)); err == nil {
			t.Errorf("%v was accepted", argv)
		} else if public, ok := clierr.Public(err); !ok || public.Exit != 2 {
			t.Errorf("%v: %v", argv, err)
		}
	}
}

// Every interview route the code calls is pinned, and every pinned one is called.
func TestInterviewRoutesArePinned(t *testing.T) {
	used := map[string]bool{}
	s := newInterviewServer(t)
	image := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(image, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.add(appID, "proxy", "submitted", nil)
	steps := [][]string{
		with(target, "register", "--stage", "interview_invitation", "--received-at", past, "--file", image),
		{"--student-id", studentID, "register", "--type", "proxy", "--company", "Beta", "--job-title", "B", "--job-link", "https://x.example", "--contract-id", contractA,
			"--stage", "interview_invitation", "--received-at", past, "--attachment-url", "https://x.example"},
		with(target, "round", "--round", "first_interview", "--status", "interviewed", "--interview-at", recent),
		with(target, "offer", "--at", recent, "--file", image),
		with(target, "correct-time", "--field", "gotOfferAt", "--at", past),
		with(target, "update", "--field", "proxyTeacher", "--value", viewerID),
		with(target, "status", "--status", "rejected", "--at", recent),
		with(target, "remove"),
	}
	for _, step := range steps {
		action := slices.IndexFunc(step, func(arg string) bool { return slices.Contains(interviewWrites, arg) })
		argv := append(slices.Clone(step[:action]), step[action+1:]...)
		if _, _, err := s.write(manager, step[action], argv...); err != nil {
			t.Fatalf("%v: %v", step, err)
		}
	}
	s.add(appID, "proxy", "interviewed", nil)
	for _, argv := range [][]string{with([]string{"get"}, target...), {"candidates", "--student-id", studentID}, {"fields"}} {
		if _, err := s.run(manager, append([]string{"interview-registrations"}, argv...)...); err != nil {
			t.Fatal(err)
		}
	}
	s.fail["PUT "+interviewGrid+"/"+appID+"/offer"] = 400
	_, _, _ = s.write(manager, "offer", with(target, "--at", recent, "--file", image)...)

	var document struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(contracts.PlacementOpenAPI, &document); err != nil {
		t.Fatal(err)
	}
	for _, call := range s.calls {
		method, path, _ := strings.Cut(call, " ")
		matched := ""
		for template, operations := range document.Paths {
			pattern := "^" + regexp.MustCompile(`\\\{[^}]+\\\}`).ReplaceAllString(regexp.QuoteMeta(template), `[^/]+`) + "$"
			if operations[strings.ToLower(method)] != nil && regexp.MustCompile(pattern).MatchString(path) && (matched == "" || !strings.Contains(template, "{")) {
				matched = template
			}
		}
		if matched == "" {
			t.Errorf("%s is not pinned", call)
		}
		used[method+" "+matched] = true
	}
	for template, operations := range document.Paths {
		if !strings.Contains(template, "interview-registration") {
			continue
		}
		for method := range operations {
			if key := strings.ToUpper(method) + " " + template; !used[key] {
				t.Errorf("%s is pinned but never called", key)
			}
		}
	}
}

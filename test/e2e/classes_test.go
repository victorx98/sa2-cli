package e2e

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestClassOperationsThroughCLI(t *testing.T) {
	const (
		classID     = "21111111-1111-4111-8111-111111111111"
		mentorID    = "31111111-1111-4111-8111-111111111111"
		studentID   = "41111111-1111-4111-8111-111111111111"
		contractID  = "51111111-1111-4111-8111-111111111111"
		sessionID   = "61111111-1111-4111-8111-111111111111"
		classPath   = "/api/services/classes"
		sessionPath = "/api/services/class-sessions"
		start       = "2027-01-15T09:00:00+08:00"
		utcStart    = "2027-01-15T01:00:00Z"
	)
	class := map[string]any{"id": classID, "name": "Class", "type": "session", "status": "Active", "totalSessions": 4}
	classURL := classPath + "/" + classID
	sessionURL := sessionPath + "/" + sessionID
	var mu sync.Mutex
	var writes []string
	var counselor, mentor, enrolled bool
	var reads int
	status := "pending_meeting"
	revision := "2027-01-01T01:00:00.000Z"
	duration := 60

	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/refresh" {
			writeJSON(w, 200, map[string]any{"accessToken": mockAccess, "refreshToken": mockRefresh,
				"user": map[string]any{"id": boundaryID, "email": "243099926@qq.com",
					"roles": []map[string]string{{"enName": "Counselor"}}}})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+mockAccess {
			t.Error("missing business credential")
		}
		key := r.Method + " " + r.URL.Path
		if r.Method != http.MethodGet && r.URL.Path != sessionPath+"/preview" {
			writes = append(writes, key)
		}
		checkBody := func(want map[string]any) {
			t.Helper()
			if got := decodeBody(t, r); !reflect.DeepEqual(got, want) {
				t.Errorf("%s body = %#v, want %#v", key, got, want)
			}
		}
		writeRoster := func(kind, userID string, present bool) {
			entries := []any{}
			if present {
				entries = append(entries, map[string]any{"userId": userID, "name": map[string]string{"en": "Fixture"}})
			}
			writeJSON(w, 200, map[string]any{"classId": classID, kind: entries})
		}
		switch key {
		case "GET " + classURL:
			writeJSON(w, 200, class)
		case "PATCH " + classURL:
			checkBody(map[string]any{"description": "Updated"})
			class["description"] = "Updated"
			writeJSON(w, 200, class)
		case "PATCH " + classURL + "/status":
			checkBody(map[string]any{"status": "Inactive"})
			class["status"] = "Inactive"
			writeJSON(w, 200, map[string]any{"classId": classID, "status": "Inactive"})
		case "POST " + classPath:
			checkBody(map[string]any{"name": "Class", "type": "session", "startDate": "2027-01-15T00:00:00Z", "totalSessions": float64(4)})
			writeJSON(w, 201, map[string]any{"classId": classID, "name": "Class", "type": "session", "status": "Active"})
		case "GET " + classURL + "/counselors":
			writeRoster("counselors", boundaryID, counselor)
		case "GET /api/counselors/find":
			if r.URL.Query().Get("text") != boundaryID {
				t.Error("counselor lookup must use the exact ID")
			}
			writeJSON(w, 200, []any{map[string]any{"userId": boundaryID}})
		case "POST " + classURL + "/counselors":
			checkBody(map[string]any{"counselorUserId": boundaryID})
			counselor = true
			writeJSON(w, 201, map[string]any{"classId": classID, "added": true, "counselorId": boundaryID})
		case "GET " + classURL + "/mentors":
			writeRoster("mentors", mentorID, mentor)
		case "GET /api/mentors/find":
			if r.URL.Query().Get("text") != mentorID {
				t.Error("mentor lookup must use the exact ID")
			}
			writeJSON(w, 200, []any{map[string]any{"userId": mentorID}})
		case "POST " + classURL + "/mentors":
			checkBody(map[string]any{"mentorUserId": mentorID, "price": float64(120), "currency": "USD"})
			mentor = true
			writeJSON(w, 201, map[string]any{"classId": classID, "added": true, "mentorId": mentorID})
		case "GET " + classURL + "/enrollment-candidates":
			if q := r.URL.Query(); q.Get("scope") != "mine" || q.Get("text") != "Student" || q.Get("page") != "2" {
				t.Errorf("candidate query: %v", q)
			}
			writeJSON(w, 200, map[string]any{"page": 2, "total": 21, "canViewAll": true, "data": []any{
				map[string]any{"id": studentID, "isOwn": true, "enrolled": enrolled,
					"contracts": []any{map[string]string{"id": contractID, "label": "Fixture contract"}}},
			}})
		case "POST " + classURL + "/students":
			checkBody(map[string]any{"studentUserId": studentID, "contractId": contractID})
			enrolled = true
			writeJSON(w, 201, map[string]any{"classId": classID, "added": true, "studentId": studentID})
		case "DELETE " + classURL + "/students/" + studentID:
			if r.ContentLength != 0 {
				t.Errorf("student removal should have no body")
			}
			enrolled = false
			writeJSON(w, 200, map[string]any{"classId": classID, "removed": true, "studentId": studentID})
		case "GET " + classURL + "/students":
			writeRoster("students", studentID, enrolled)
		case "POST " + sessionPath + "/preview":
			checkBody(map[string]any{"classId": classID, "mentorId": mentorID, "title": "Lesson",
				"scheduledAt": utcStart, "durationMins": float64(60), "meetingProvider": "feishu"})
			writeJSON(w, 200, map[string]bool{"canSchedule": true})
		case "POST " + sessionPath:
			checkBody(map[string]any{"classId": classID, "mentorId": mentorID, "title": "Lesson",
				"scheduledAt": utcStart, "durationMins": float64(60), "meetingProvider": "feishu"})
			writeJSON(w, 201, map[string]any{"sessionId": sessionID, "status": status, "scheduledAt": utcStart})
		case "GET " + sessionURL:
			reads++
			if reads > 1 && status == "pending_meeting" {
				status = "scheduled"
			}
			data := map[string]any{"id": sessionID, "classId": classID, "mentorUserId": mentorID,
				"title": "Lesson", "scheduledAt": utcStart, "status": status, "revision": revision}
			if status == "scheduled" {
				data["meetingId"] = sessionID
				data["meeting"] = map[string]any{"meetingUrl": "https://meeting.example/fixture", "status": "scheduled",
					"scheduleDurationMins": duration, "scheduleStartTime": utcStart}
				data["durationMins"] = duration
				data["calendarDurationMins"] = duration
			} else if status == "cancelled" {
				data["meetingId"] = sessionID
				data["meeting"] = map[string]any{"status": "cancelled"}
			}
			writeJSON(w, 200, data)
		case "PATCH " + sessionURL:
			checkBody(map[string]any{"durationMins": float64(90)})
			if r.Header.Get("If-Match") != `"`+revision+`"` {
				t.Error("missing preview revision on update")
			}
			revision = "2027-01-01T02:00:00.000Z"
			duration = 90
			writeJSON(w, 200, map[string]any{"sessionId": sessionID, "title": "Lesson", "scheduledAt": utcStart, "durationMins": 90, "updatedAt": revision})
		case "POST " + sessionURL + "/cancel":
			checkBody(map[string]any{"reason": "Fixture"})
			if r.Header.Get("If-Match") != `"`+revision+`"` {
				t.Error("missing preview revision on cancel")
			}
			revision = "2027-01-01T03:00:00.000Z"
			status = "cancelled"
			writeJSON(w, 200, map[string]any{"sessionId": sessionID, "status": status, "updatedAt": revision})
		default:
			t.Errorf("unexpected request %s", key)
			w.WriteHeader(404)
		}
	})
	h.login()
	run := func(args ...string) json.RawMessage {
		t.Helper()
		return h.expect(h.command("", "", append([]string{"classes"}, args...)...), 0, "")
	}
	write := func(args ...string) json.RawMessage {
		t.Helper()
		mu.Lock()
		previous := len(writes)
		mu.Unlock()
		if data := run(args...); !strings.Contains(string(data), `"preview":true`) {
			t.Fatalf("preview = %s", data)
		}
		mu.Lock()
		count := len(writes)
		mu.Unlock()
		if count != previous {
			t.Fatalf("preview submitted %d writes", count-previous)
		}
		return run(append(args, "--confirm")...)
	}
	write("create", "--name", "Class", "--type", "session", "--start-date", "2027-01-15", "--total-sessions", "4")
	h.expect(h.command("", "", "classes", "mentors", "add", "--class-id", classID, "--mentor-id", mentorID, "--price", "120", "--confirm"), 1, "FORBIDDEN")
	write("counselors", "add", "--class-id", classID, "--counselor-id", boundaryID)
	write("update", "--id", classID, "--description", "Updated")
	write("mentors", "add", "--class-id", classID, "--mentor-id", mentorID, "--price", "120")
	write("students", "add", "--class-id", classID, "--student-id", studentID, "--contract-id", contractID, "--text", "Student", "--page", "2")
	run("students", "list", "--class-id", classID)
	write("sessions", "create", "--class-id", classID, "--mentor-id", mentorID, "--title", "Lesson", "--start", start)
	if data := run("sessions", "wait", "--id", sessionID, "--timeout", "5s"); !strings.Contains(string(data), `"meetingUrl":"https://meeting.example/fixture"`) {
		t.Fatalf("wait result = %s", data)
	}
	updatePlan := filepath.Join(h.dir, "update.plan")
	cancelPlan := filepath.Join(h.dir, "cancel.plan")
	run("sessions", "cancel", "--id", sessionID, "--reason", "Fixture", "--out", cancelPlan)
	run("sessions", "update", "--id", sessionID, "--duration", "90", "--out", updatePlan)
	if data := run("sessions", "update", "--plan", updatePlan, "--confirm"); !strings.Contains(string(data), `"externalMeetingSync":"unverified"`) {
		t.Fatalf("update = %s", data)
	}
	run("sessions", "wait", "--id", sessionID, "--for", "update", "--revision", "2027-01-01T02:00:00.000Z", "--duration", "90")
	h.expect(h.command("", "", "classes", "sessions", "cancel", "--plan", cancelPlan, "--confirm"), 1, "STALE_SESSION")
	cancelPlan = filepath.Join(h.dir, "cancel-current.plan")
	run("sessions", "cancel", "--id", sessionID, "--reason", "Fixture", "--out", cancelPlan)
	run("sessions", "cancel", "--plan", cancelPlan, "--confirm")
	run("sessions", "wait", "--id", sessionID, "--for", "cancel", "--revision", "2027-01-01T03:00:00.000Z")
	write("students", "remove", "--class-id", classID, "--student-id", studentID)
	write("set-status", "--id", classID, "--status", "Inactive")
	mu.Lock()
	defer mu.Unlock()
	want := []string{"POST " + classPath, "POST " + classURL + "/counselors", "PATCH " + classURL, "POST " + classURL + "/mentors",
		"POST " + classURL + "/students", "POST " + sessionPath, "PATCH " + sessionURL, "POST " + sessionURL + "/cancel",
		"DELETE " + classURL + "/students/" + studentID, "PATCH " + classURL + "/status"}
	if !reflect.DeepEqual(writes, want) {
		t.Fatalf("writes = %v, want %v", writes, want)
	}
}

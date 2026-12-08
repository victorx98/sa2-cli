package e2e

import (
	"bytes"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/victorx98/sa2-cli/cmd/sa2/commands"
	"github.com/victorx98/sa2-cli/internal/app"
)

const fixtureMentorID = "22222222-2222-4222-8222-222222222222"
const fixtureMentorPath = "/api/students/" + boundaryID + "/mentors"

func TestStudentMentorsRecommendAndAssign(t *testing.T) {
	server := new(fixture)
	h := startHarness(t, server.serve)
	var posts atomic.Int32
	relation := map[string]any{
		"id": "33333333-3333-4333-8333-333333333333", "mentorId": fixtureMentorID,
		"nameEn": "Example Mentor", "email": "private@example.test", "priceLevel": 2,
	}
	server.set(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+mockAccess {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == fixtureMentorPath+"/recommended":
			query := r.URL.Query()
			if len(query) != 2 || query.Get("page") != "2" || query.Get("pageSize") != "1" {
				t.Errorf("unexpected recommendation query: %s", r.URL.RawQuery)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"data": []map[string]any{{"mentorId": fixtureMentorID, "nameEn": "Example Mentor", "title": "Analyst", "priceLevel": 2, "rating": 4.5}},
				"page": 2, "pageSize": 1, "total": 2, "totalPages": 2,
			})
		case r.Method == http.MethodGet && r.URL.Path == fixtureMentorPath:
			rows := []map[string]any{}
			if posts.Load() > 0 {
				rows = append(rows, relation)
			}
			writeJSON(w, http.StatusOK, rows)
		case r.Method == http.MethodPost && r.URL.Path == fixtureMentorPath:
			body := decodeBody(t, r)
			if len(body) != 1 || body["mentorId"] != fixtureMentorID {
				t.Errorf("unexpected assignment body: %v", body)
			}
			posts.Add(1)
			writeJSON(w, http.StatusCreated, relation)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	})

	h.login()
	assertResult := func(args []string, want ...string) {
		t.Helper()
		result := h.expect(h.command("", "", args...), 0, "")
		for _, field := range want {
			if !bytes.Contains(result, []byte(field)) {
				t.Fatalf("missing %q in %s", field, result)
			}
		}
		if bytes.Contains(result, []byte("private@example.test")) {
			t.Fatalf("private email exposed in %s", result)
		}
	}
	list := []string{"students", "mentors", "list", "--student-id", boundaryID}
	recommend := []string{"students", "mentors", "recommend", "--student-id", boundaryID, "--page", "2", "--page-size", "1"}
	assign := []string{"students", "mentors", "assign", "--student-id", boundaryID, "--mentor-id", fixtureMentorID}
	assertResult(list, `"mentors":[]`)
	assertResult(recommend, `"page":2`, `"totalPages":2`, `"rating":4.5`, `"title":"Analyst"`, fixtureMentorID)
	assertResult(assign, `"alreadyAssigned":false`, `"submitted":false`, fixtureMentorID)
	if posts.Load() != 0 {
		t.Fatal("a read-only command submitted an assignment")
	}
	assertResult(append(assign, "--confirm"), `"alreadyAssigned":false`, `"submitted":true`, `"nameEn":"Example Mentor"`)
	assertResult(list, `"nameEn":"Example Mentor"`, fixtureMentorID)
	assertResult(append(assign, "--confirm"), `"alreadyAssigned":true`, `"submitted":false`)
	if posts.Load() != 1 {
		t.Fatalf("assignment POST count = %d, want 1", posts.Load())
	}
}

func TestStudentMentorAssignmentDoesNotRetryUnknownOutcome(t *testing.T) {
	server := new(fixture)
	h := startHarness(t, server.serve)
	var posts atomic.Int32
	server.set(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		posts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	h.login()
	h.expect(h.command("", "", "students", "mentors", "assign", "--student-id", boundaryID, "--mentor-id", fixtureMentorID, "--confirm"), 1, "MENTOR_ASSIGNMENT_OUTCOME_UNKNOWN")
	if posts.Load() != 1 {
		t.Fatalf("assignment POST count = %d, want 1", posts.Load())
	}
}

func TestStudentMentorsRejectInvalidArgumentsBeforeAuthentication(t *testing.T) {
	for _, args := range [][]string{
		{"students", "mentors", "list", "--student-id", "other/path"},
		{"students", "mentors", "recommend", "--student-id", boundaryID, "--page-size", "101"},
		{"students", "mentors", "assign", "--student-id", boundaryID, "--confirm"},
	} {
		var out bytes.Buffer
		runner := app.App{Registry: commands.Registry(), Out: &out}
		if code := runner.Run(t.Context(), args); code != 2 || !bytes.Contains(out.Bytes(), []byte(`"INVALID_ARGUMENT"`)) {
			t.Fatalf("%v: exit=%d output=%s", args, code, out.String())
		}
	}
}

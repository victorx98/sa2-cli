package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// A counselor previews a status change, then commits exactly the reviewed one.
// A duplicate review returned by SA2 reaches the agent with its matches.
func TestApplicationStatusPreviewThenCommit(t *testing.T) {
	const applicationID = "55555555-5555-4555-8555-555555555555"
	const studentID = "66666666-6666-4666-8666-666666666666"
	var mu sync.Mutex
	status, writes := "interested", 0
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/refresh" {
			writeJSON(w, 200, map[string]any{"accessToken": mockAccess, "refreshToken": mockRefresh,
				"user": map[string]any{"id": boundaryID, "email": "counselor@example.invalid", "roles": []map[string]string{{"enName": "Counselor"}}}})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+mockAccess {
			t.Error("placement request missing credential")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/query/placement/job-applications":
			if r.URL.Query().Get("studentId") != studentID {
				t.Errorf("lookup used %s", r.URL.RawQuery)
			}
			writeJSON(w, 200, map[string]any{"data": []map[string]any{{"id": applicationID, "studentId": studentID,
				"status": status, "applicationType": "proxy", "jobTitle": "Analyst"}}, "page": 1, "pageSize": 100, "totalPages": 1})
		case "PATCH /api/placement/job-applications/" + applicationID + "/status":
			writes++
			var body map[string]any
			raw, _ := io.ReadAll(r.Body)
			if json.Unmarshal(raw, &body) != nil || body["status"] != "submitted" {
				t.Errorf("sent %s", raw)
			}
			if body["duplicateReview"] == nil {
				writeJSON(w, 409, map[string]any{"statusCode": 409, "code": "JOB_ALREADY_APPLIED_WITHIN_5_DAYS",
					"message": "Review matching applications before continuing.",
					"details": map[string]any{"candidateCount": 1, "duplicates": []map[string]any{{"candidateKey": "k", "matchToken": "t"}}}})
				return
			}
			status = "submitted"
			writeJSON(w, 200, map[string]any{"data": map[string]any{"id": applicationID, "status": status, "applicationType": "proxy"}})
		default:
			t.Errorf("unexpected placement request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	})
	writeCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return writes
	}
	h.login()
	base := []string{"applications", "status", "--id", applicationID, "--student-id", studentID, "--status", "submitted", "--from-status", "interested"}

	var preview struct {
		Submitted             bool
		From, To              string
		MayConsumeEntitlement bool
	}
	if err := json.Unmarshal(h.expect(h.command("", "", base...), 0, ""), &preview); err != nil ||
		preview.Submitted || preview.From != "interested" || preview.To != "submitted" || !preview.MayConsumeEntitlement {
		t.Fatalf("preview %+v %v", preview, err)
	}
	if writeCount() != 0 {
		t.Fatal("the preview changed the application")
	}

	cmd := h.command("", "", append(base, "--confirm")...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err == nil {
		t.Fatal("a duplicate review must stop the commit")
	}
	var failure struct {
		Error struct {
			Code    string
			Details struct{ CandidateCount int }
		}
	}
	if err := json.Unmarshal(stdout.Bytes(), &failure); err != nil || failure.Error.Code != "JOB_ALREADY_APPLIED_WITHIN_5_DAYS" ||
		failure.Error.Details.CandidateCount != 1 {
		t.Fatalf("duplicate review %s", stdout.Bytes())
	}

	review := filepath.Join(t.TempDir(), "review.json")
	if err := os.WriteFile(review, []byte(`{"duplicateReview":{"confirmedCandidates":[{"candidateKey":"k","matchToken":"t"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Submitted, Verified bool
	}
	if err := json.Unmarshal(h.expect(h.command("", "", append(base, "--input", review, "--confirm")...), 0, ""), &result); err != nil ||
		!result.Submitted || !result.Verified || writeCount() != 2 {
		t.Fatalf("commit %+v %v writes=%d", result, err, writeCount())
	}
}

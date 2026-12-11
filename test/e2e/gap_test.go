package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
)

func TestGAPAssessmentSubmissionAndReportRecovery(t *testing.T) {
	var mu sync.Mutex
	var submitted, generated bool
	var submissions, generations int
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/refresh" {
			writeJSON(w, 200, map[string]any{"accessToken": mockAccess, "refreshToken": mockRefresh,
				"user": map[string]any{"id": boundaryID, "email": "243099926@qq.com", "roles": []map[string]string{{"enName": "Counselor"}}}})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+mockAccess {
			t.Error("GAP request missing credential")
		}
		record := map[string]any{"id": boundaryID, "status": "in_progress", "draftResetVersion": 2}
		if submitted {
			record["mentorSubmittedAt"] = "2026-12-11T00:00:00Z"
		}
		if generated {
			record["status"] = "done"
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/counselor/gap-records/" + boundaryID:
			writeJSON(w, 200, record)
		case "POST /api/mentor/gap-eval/" + boundaryID + "/submit-mentor":
			submissions++
			if r.Header.Get("X-Gap-Draft-Reset-Version") != "2" {
				t.Error("submission missing draft version")
			}
			submitted = true
			record["mentorSubmittedAt"] = "2026-12-11T00:00:00Z"
			writeJSON(w, 200, record)
		case "POST /api/gap-analysis/records/" + boundaryID + "/generate-report":
			generations++
			if !submitted {
				t.Error("generation ran before submission")
			}
			record["status"] = "done"
			generated = true
			result := map[string]any{"ok": generations > 1, "record": record}
			if generations == 1 {
				result["reason"] = "GAP_REPORT_EXPORT_FAILED:500"
			} else {
				result["reportUrl"] = "https://reports.invalid/gap.pdf"
			}
			writeJSON(w, 200, result)
		default:
			t.Errorf("unexpected GAP request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	})
	schema := h.expect(h.command("", "open", "gap", "schema", "--operation", "eval job-titles"), 0, "")
	if !bytes.Contains(schema, []byte(`"GapJobTitleGroupDto"`)) {
		t.Fatalf("offline schema missing components: %s", schema)
	}
	h.login()
	base := []string{"gap", "eval", "submit", "--record-id", boundaryID, "--draft-version", "2"}
	preview := h.expect(h.command("", "", base...), 0, "")
	if !bytes.Contains(preview, []byte(`"submitted":false`)) {
		t.Fatalf("invalid preview: %s", preview)
	}
	cmd := h.command("", "", append(base, "--confirm")...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err == nil {
		t.Fatal("report export should fail after assessment submission")
	}
	var result struct {
		Error struct {
			Code                string `json:"code"`
			RecordID            string `json:"recordId"`
			AssessmentSubmitted bool   `json:"assessmentSubmitted"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil ||
		result.Error.Code != "GAP_REPORT_GENERATION_FAILED" || result.Error.RecordID != boundaryID || !result.Error.AssessmentSubmitted {
		t.Fatalf("partial submission result: %s", stdout.Bytes())
	}
	h.expect(h.command("", "", "gap", "eval", "generate-report", "--record-id", boundaryID, "--confirm"), 0, "")
	mu.Lock()
	defer mu.Unlock()
	if submissions != 1 || generations != 2 {
		t.Fatalf("submissions=%d generations=%d", submissions, generations)
	}
}

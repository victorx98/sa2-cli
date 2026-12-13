package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// A Feishu message cannot be recalled, so the monthly report push previews the
// card for the requested month and posts only once, after --confirm.
func TestMonthlyReportPushPreviewsThenPostsOnce(t *testing.T) {
	const studentID = "66666666-6666-4666-8666-666666666666"
	chats := "/api/students/" + studentID + "/feishu-chats/monthly-report"
	var mu sync.Mutex
	posts := 0
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/refresh" {
			writeJSON(w, 200, map[string]any{"accessToken": mockAccess, "refreshToken": mockRefresh,
				"user": map[string]any{"id": boundaryID, "email": "counselor@example.invalid", "roles": []map[string]string{{"enName": "Counselor"}}}})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+mockAccess {
			t.Error("student record request missing credential")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + chats:
			if r.URL.Query().Get("period") != "2026-09" {
				t.Errorf("preview read %s", r.URL.RawQuery)
			}
			writeJSON(w, 200, map[string]any{"chatName": "Alex 求职群", "card": "September report"})
		case "POST " + chats:
			posts++
			var body map[string]any
			raw, _ := io.ReadAll(r.Body)
			if json.Unmarshal(raw, &body) != nil || body["period"] != "2026-09" || body["language"] != "zh" {
				t.Errorf("sent %s", raw)
			}
			writeJSON(w, 201, map[string]any{"messageId": "om_1", "replacedPrevious": false})
		default:
			t.Errorf("unexpected student record request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	})
	postCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return posts
	}
	h.login()
	input := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(input, []byte(`{"period":"2026-09","language":"zh","greeting":"Hi Alex","stageReminder":"","focus":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	base := []string{"students", "feishu", "send-monthly-report", "--student-id", studentID, "--input", input}

	var preview struct {
		Submitted bool
		Impact    string
		Current   struct{ Card string }
	}
	if err := json.Unmarshal(h.expect(h.command("", "", base...), 0, ""), &preview); err != nil ||
		preview.Submitted || preview.Current.Card != "September report" || preview.Impact == "" {
		t.Fatalf("preview %+v %v", preview, err)
	}
	if postCount() != 0 {
		t.Fatal("the preview posted to the group")
	}

	var result struct {
		Submitted bool
		Result    struct{ MessageID string }
	}
	if err := json.Unmarshal(h.expect(h.command("", "", append(base, "--confirm")...), 0, ""), &result); err != nil ||
		!result.Submitted || result.Result.MessageID != "om_1" || postCount() != 1 {
		t.Fatalf("commit %+v %v posts=%d", result, err, postCount())
	}
}

package reports

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestMilestoneCreatePreviewsThenVerifies(t *testing.T) {
	cmd, err := Parse([]string{"monthly", "milestone", "create", "--student-id", studentID, "--period", "2026-06", "--report-id", reportID, "--expected-updated-at", stamp, "--label", "新目标", "--status", "not_started"})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		items := []any{map[string]any{"key": "mock_interview", "status": "done"}}
		if r.Method == http.MethodPost {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["label"] != "新目标" || body["reportPeriod"] != "2026-06" || body["expectedUpdatedAt"] != stamp {
				t.Errorf("unexpected body: %#v", body)
			}
		}
		if calls >= 3 {
			items = append(items, map[string]any{"key": "custom_11111111-1111-4111-8111-111111111111", "label": "新目标", "status": "not_started"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": reportID, "studentId": studentID, "reportPeriod": "2026-06", "updatedAt": stamp, "monthlyMilestonesSnapshot": items})
	}))
	defer server.Close()
	client := Client{API: api.Client{HTTP: server.Client()}, Origin: server.URL, Token: []byte("token")}
	preview, err := client.create(context.Background(), cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || preview.(map[string]any)["submitted"] != false || preview.(map[string]any)["before"] != nil {
		t.Fatalf("bad preview: %#v, calls=%d", preview, calls)
	}
	result, err := client.create(context.Background(), cmd, app.Decision(true))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 4 || result.(map[string]any)["verified"] != true {
		t.Fatalf("bad submit: %#v, calls=%d", result, calls)
	}
}

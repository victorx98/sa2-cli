package mockinterviews

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestInterviewOperationCatalogAndInput(t *testing.T) {
	for name, route := range interviewRoutes {
		if route.method == "" || route.path == "" {
			t.Fatalf("incomplete route %s", name)
		}
	}
	_, err := parseInterviewOperation([]string{"op", "types-update", "--id", "11111111-1111-4111-8111-111111111111"})
	if err == nil {
		t.Fatal("update without body accepted")
	}
	_, err = parseInterviewOperation([]string{"recording-evaluate"})
	if err == nil {
		t.Fatal("recording upload without target accepted")
	}
	_, err = parseInterviewOperation([]string{"op", "mock-cancel", "--id", "11111111-1111-4111-8111-111111111111"})
	if err == nil || !strings.Contains(err.Error(), "--reason") {
		t.Fatalf("cancel without reason accepted: %v", err)
	}
}

func TestMockCancelSendsProvidedReason(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	reason := "学生要求取消"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/services/mock-interviews/"+id+"/cancel" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Reason string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Reason != reason {
			t.Fatalf("reason=%q err=%v", body.Reason, err)
		}
		_, _ = w.Write([]byte(`{"id":"` + id + `","status":"cancelled"}`))
	}))
	defer server.Close()
	o, err := parseInterviewOperation([]string{"op", "mock-cancel", "--id", id, "--reason", reason, "--confirm"})
	if err != nil {
		t.Fatal(err)
	}
	a := client{API: api.Client{HTTP: api.NewHTTPClient()}}
	if _, err := a.runInterviewOperation(context.Background(), server.URL, []byte("token"), "", nil, o, true); err != nil {
		t.Fatal(err)
	}
}

func TestInterviewGetHasNoBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/services/mock-interviews/exit-surveys/analytics" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
			t.Fatalf("GET carried a body: length=%d content-type=%q", r.ContentLength, r.Header.Get("Content-Type"))
		}
		_, _ = w.Write([]byte(`{"summary":{"totalResponses":0}}`))
	}))
	defer server.Close()
	o, err := parseInterviewOperation([]string{"op", "admin-exit-surveys", "--query", "page=1"})
	if err != nil {
		t.Fatal(err)
	}
	a := client{API: api.Client{HTTP: api.NewHTTPClient()}}
	if _, err := a.runInterviewOperation(context.Background(), server.URL, []byte("token"), "", nil, o, false); err != nil {
		t.Fatal(err)
	}
}

func TestRecordingEvaluationFollowsThreeStages(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	student := "22222222-2222-4222-8222-222222222222"
	path := filepath.Join(t.TempDir(), "recording.mp4")
	if err := os.WriteFile(path, []byte("recording"), 0600); err != nil {
		t.Fatal(err)
	}
	stage := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stage++
		switch stage {
		case 1:
			if r.URL.Path != "/api/services/mock-interviews/upload-intent" {
				t.Fatalf("stage 1 path=%s", r.URL.Path)
			}
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b["studentId"] != student {
				t.Fatalf("student=%v", b["studentId"])
			}
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"interviewId":"` + id + `","roomName":"room","recordingFileKey":"key"}`))
		case 2:
			if r.URL.Path != "/api/services/mock-interviews/upload-file" {
				t.Fatalf("stage 2 path=%s", r.URL.Path)
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			if r.FormValue("interviewId") != id || r.FormValue("recordingFileKey") != "key" {
				t.Fatal("reservation not carried into upload")
			}
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"recordingFileKey":"key"}`))
		case 3:
			if r.URL.Path != "/api/services/mock-interviews/upload-complete" {
				t.Fatalf("stage 3 path=%s", r.URL.Path)
			}
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b["recordingFileKey"] != "key" {
				t.Fatal("reserved key not used")
			}
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"id":"` + id + `","status":"completed"}`))
		default:
			t.Fatalf("unexpected extra request %d", stage)
		}
	}))
	defer server.Close()
	a := client{API: api.Client{HTTP: api.NewHTTPClient()}}
	result, err := a.evaluateRecording(context.Background(), server.URL, []byte("token"), []string{"Counselor"}, interviewOperationOptions{studentID: student, file: path, title: "Interview", confirm: true}, true)
	if err != nil {
		t.Fatal(err)
	}
	if stage != 3 || result.(map[string]any)["stage"] != "complete" {
		t.Fatalf("stages=%d result=%v", stage, result)
	}
}

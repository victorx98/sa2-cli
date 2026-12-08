package mockinterviews

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestInterviewQuestionsReadsThroughAPIWithoutResume(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/services/mock-interviews/"+id {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"` + id + `","status":"scheduled","updatedAt":"2026-12-07T14:00:00Z","resumeText":"private resume","interviewQuestions":[{"question_text":"First","assessment":{"coreEvidence":["keep"]}},{"question_text":"Second"}]}`))
	}))
	defer server.Close()

	o, err := parseInterviews([]string{"questions", "--id", id})
	if err != nil {
		t.Fatal(err)
	}
	a := client{API: api.Client{HTTP: api.NewHTTPClient()}}
	got, err := a.runInterviewFollowup(context.Background(), server.URL, []byte("token"), "", []string{"Counselor"}, o, false)
	if err != nil {
		t.Fatal(err)
	}
	result := got.(map[string]any)
	questions := result["interviewQuestions"].([]any)
	if len(questions) != 2 || result["updatedAt"] != "2026-12-07T14:00:00Z" {
		t.Fatalf("unexpected question result: %v", result)
	}
	if _, ok := result["resumeText"]; ok {
		t.Fatal("resume text must not be included in questions output")
	}
}

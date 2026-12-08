package mockinterviews

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestInterviewResumeSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resume.txt")
	if err := os.WriteFile(path, []byte("Engineer\nProjects"), 0600); err != nil {
		t.Fatal(err)
	}
	a := client{}
	text, err := a.resolveInterviewResume(context.Background(), "", nil, nil, interviewOptions{resumeTextFile: path})
	if err != nil || text != "Engineer\nProjects" {
		t.Fatalf("text=%q err=%v", text, err)
	}
	_, err = parseInterviews([]string{"create", "--start", "2099-01-01T21:00:00+08:00", "--timezone", "Asia/Shanghai", "--duration", "30", "--language", "en", "--resume", path, "--resume-text", "text"})
	if err == nil {
		t.Fatal("multiple resume sources accepted")
	}
}

func TestInterviewResumeFileAndExistingText(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	path := filepath.Join(t.TempDir(), "resume.txt")
	if err := os.WriteFile(path, []byte("Resume file"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/intelligence/resume-job-optimizations/parse-resume":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			if _, _, err := r.FormFile("resumeFile"); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{"text":"Parsed resume"}`))
		case "/api/services/resumes/" + id + "/text":
			_, _ = w.Write([]byte(`{"code":200,"data":{"resumeId":"` + id + `","text":"Stored resume"}}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	a := client{API: api.Client{HTTP: api.NewHTTPClient()}}
	text, err := a.resolveInterviewResume(context.Background(), server.URL, []byte("token"), []string{"student"}, interviewOptions{resume: path})
	if err != nil || text != "Parsed resume" {
		t.Fatalf("file text=%q err=%v", text, err)
	}
	text, err = a.resolveInterviewResume(context.Background(), server.URL, []byte("token"), []string{"student"}, interviewOptions{resumeID: id})
	if err != nil || text != "Stored resume" {
		t.Fatalf("stored text=%q err=%v", text, err)
	}
	doc := filepath.Join(t.TempDir(), "legacy.doc")
	_ = os.WriteFile(doc, []byte("legacy"), 0600)
	_, err = a.resolveInterviewResume(context.Background(), server.URL, []byte("token"), []string{"student"}, interviewOptions{resume: doc})
	if err == nil || !strings.Contains(err.Error(), "legacy DOC") {
		t.Fatalf("legacy DOC error=%v", err)
	}
}

package students

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

type mentorRoundTrip func(*http.Request) (*http.Response, error)

func (f mentorRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestMentorAdminRoutesAndPreview(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	calls := 0
	e := app.Env{Origin: "https://example.test", Token: []byte("token"), API: api.Client{HTTP: &http.Client{Transport: mentorRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/api/students/"+id+"/mentors/"+id || r.Method != http.MethodDelete {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}}}
	o, err := parseMentorAdmin([]string{"unassign", "--student-id", id, "--mentor-id", id})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := mentorAdmin(context.Background(), e, o, false)
	if err != nil {
		t.Fatal(err)
	}
	if preview.(map[string]any)["submitted"] != false || calls != 0 {
		t.Fatal("preview sent a request")
	}
	result, err := mentorAdmin(context.Background(), e, o, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.(map[string]any)["submitted"] != true || calls != 1 {
		t.Fatal("delete was not submitted once")
	}
}

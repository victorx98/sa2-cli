package booking

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/victorx98/sa2-cli/internal/api"
)

func TestParseCommValidation(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	for _, args := range []string{
		"create --student-id " + id + " --title T --start 2027-01-01T12:00:00Z --timezone Asia/Shanghai",
		"update --id " + id + " --start 2027-01-01T12:00:00+08:00",
		"update --id " + id, "cancel --id " + id + " --reason", "list --from 2027-01-01 --to 2026-01-01",
		"create --student-id " + id + " --title T --start 2027-01-01T12:00:00+08:00 --timezone Asia/Shanghai --mentor-id " + id + " --counselor-id " + id,
	} {
		if _, err := ParseComm(strings.Fields(args)); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
	if _, err := ParseComm([]string{"update", "--id", id, "--duration", "5"}); !errors.Is(err, ErrCommDuration) {
		t.Fatalf("duration: %v", err)
	}
	cmd, err := ParseComm([]string{"update", "--id", id, "--description", ""})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := cmd.Values["description"]; !ok || v != "" {
		t.Fatal("explicit clearing lost")
	}
	cmd, err = ParseComm([]string{"wait", "--id", id, "--timeout", "50ms"})
	if err != nil || cmd.Timeout != 50*time.Millisecond {
		t.Fatalf("timeout %v %v", cmd.Timeout, err)
	}
}

// A provider result is observed through the existing session ID even after a timeout.
func TestWaitCommMeetingResults(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	for _, status := range []string{"scheduled", "completed", "cancelled", "meeting_failed"} {
		t.Run(status, func(t *testing.T) {
			client := Client{API: api.Client{HTTP: &http.Client{Transport: commTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.URL.Path != commPath+"/"+id || r.URL.RawQuery != "" {
					t.Fatalf("unexpected request %s %s", r.Method, r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"` + id + `","status":"` + status + `"}`))}, nil
			})}}, Origin: "https://fixture.test", Token: []byte("test")}
			result, err := client.RunComm(context.Background(), Command{Name: "wait", Values: map[string]string{"id": id}, Timeout: time.Second})
			if status == "meeting_failed" {
				var failure *Failure
				if !errors.As(err, &failure) || failure.Code != "COMM_MEETING_FAILED" {
					t.Fatal(err)
				}
			} else if err != nil || result.(commRecord).Status != status {
				t.Fatalf("%v %v", result, err)
			}
		})
	}
}

type commTransport func(*http.Request) (*http.Response, error)

func (f commTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

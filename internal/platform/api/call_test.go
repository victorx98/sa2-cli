package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/testkit"
)

func TestCallPreflightRejectsBeforeTransport(t *testing.T) {
	want := errors.New("preflight blocked")
	client := Client{BeforeCall: func(method, path string) error {
		if method != "GET" || path != "/api/example" {
			t.Fatalf("unexpected request: %s %s", method, path)
		}
		return want
	}}
	err := client.Call(context.Background(), "https://fixture.invalid", []byte("test"), Call{Method: "GET", Path: "/api/example"}, nil)
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want preflight error", err)
	}
}

// The same verb can mean a read-only preview or an uncertain submission.
// The policy must follow the caller's operation even for previously unknown routes.
func TestCallFailurePolicy(t *testing.T) {
	cases := []struct {
		name, method string
		safety       Safety
		status       int
		body         string
		want         error
	}{
		{"default GET", "GET", ByMethod, 503, "{}", nil},
		{"default POST", "POST", ByMethod, 503, "{}", ErrOutcomeUnknown},
		{"timed out submission", "PATCH", ByMethod, 408, "{}", ErrOutcomeUnknown},
		{"malformed write receipt", "POST", ByMethod, 200, "{", ErrOutcomeUnknown},
		{"read-only POST", "POST", ReadOnly, 200, "{", ErrInvalidResponse},
		{"safe upload preparation", "POST", SafeWrite, 503, "{}", nil},
		{"explicit unsafe call", "GET", UnsafeWrite, 503, "{}", ErrOutcomeUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := Client{HTTP: &http.Client{Transport: testkit.Transport(func(req *http.Request) (*http.Response, error) {
				calls++
				if tc.want == ErrOutcomeUnknown && req.GetBody != nil {
					t.Fatal("transport can replay an uncertain submission")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}}
			var dst map[string]any
			err := client.Call(t.Context(), "https://fixture.invalid", []byte("test"), Call{Method: tc.method, Path: "/api/example", Safety: tc.safety, Body: map[string]bool{"ok": true}}, &dst)
			if calls != 1 {
				t.Fatalf("%d requests", calls)
			}
			if tc.want == nil {
				var rejected *BusinessError
				if !errors.As(err, &rejected) || rejected.Status != tc.status {
					t.Fatalf("unexpected server failure %v", err)
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCallKeepsServerStatusAndMessage(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"statusCode":400,"message":"nameZh or nameEn is required","error":"Bad Request"}`, "nameZh or nameEn is required"},
		{`{"statusCode":400,"message":["status must be active or inactive","id is invalid"]}`, "status must be active or inactive; id is invalid"},
	} {
		client := Client{HTTP: &http.Client{Transport: testkit.Transport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}}
		err := client.Call(t.Context(), "https://fixture.invalid", []byte("test"), Call{Method: "DELETE", Path: "/api/reference/colleges/test"}, nil)
		var server *BusinessError
		if !errors.As(err, &server) || server.Status != 400 || server.Code != "API_ERROR" || server.Message != tc.want {
			t.Fatalf("unexpected error: %#v", err)
		}
	}
}

func TestRejectionKeepsRestrictedFields(t *testing.T) {
	err := (Call{Method: "PUT", Path: "/api/report"}).rejection(403, "/api/report", []byte(`{"code":"FIELD_WRITE_FORBIDDEN","message":"Restricted fields in request","restrictedFields":["/sectionVisibility"]}`))
	var server *BusinessError
	if !errors.As(err, &server) || server.Code != "FIELD_WRITE_FORBIDDEN" || len(server.RestrictedFields) != 1 || server.RestrictedFields[0] != "/sectionVisibility" {
		t.Fatalf("restricted fields lost: %#v", err)
	}
}

func TestRejectionKeepsObjectDetails(t *testing.T) {
	raw := []byte(`{"statusCode":409,"code":"DUPLICATE_JOB_APPLICATION_REVIEW_REQUIRED","message":"Review","details":{"candidateCount":1}}`)
	err := Call{Method: "PATCH", Path: "/api/x"}.rejection(409, "/api/x", raw)
	business, ok := err.(*BusinessError)
	if !ok || business.Code != "DUPLICATE_JOB_APPLICATION_REVIEW_REQUIRED" || string(business.Details) != `{"candidateCount":1}` {
		t.Fatalf("got %#v", err)
	}
	list := Call{Method: "POST", Path: "/api/x"}.rejection(400, "/api/x", []byte(`{"message":"bad","details":["name"]}`))
	if business := list.(*BusinessError); business.Details != nil || len(business.ValidationFields) != 1 {
		t.Fatalf("got %#v", list)
	}
}

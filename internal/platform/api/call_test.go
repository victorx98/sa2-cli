package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/testkit"
)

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

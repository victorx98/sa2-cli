package email

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

func requireCode(t *testing.T, err error, code string) *clierr.Error {
	t.Helper()
	e, ok := clierr.Public(err)
	if !ok || e.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
	return e
}

func TestDraftBodySafety(t *testing.T) {
	for _, tc := range []struct {
		name, body, html string
		reject           bool
	}{
		{"html", `{"bodyText":"new"}`, `"<p>old</p>"`, true},
		{"clear", `{"bodyText":""}`, `"<p>old</p>"`, true},
		{"plain", `{"bodyText":"new"}`, "null", false},
		{"subject", `{"subject":"new"}`, `"<p>old</p>"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "input")
			path := filepath.Join(dir, "plan")
			if err := os.WriteFile(input, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := execute(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/api/email/operations/preview" {
					t.Fatal(r.URL)
				}
				var m object
				if e := json.NewDecoder(r.Body).Decode(&m); e != nil {
					t.Fatal(e)
				}
				return response(fmt.Sprintf(`{"requestId":%q,"before":{"bodyHtml":%s}}`, m["requestId"], tc.html)), nil
			}, "drafts", "update", "--id", id, "--input", input, "--out", path)
			requireCode(t, err, "MAILBOX_REQUIRED")
			if _, e := os.Stat(path); !os.IsNotExist(e) {
				t.Fatal("unsafe plan written")
			}
		})
	}
}
func TestMailboxFilters(t *testing.T) {
	for _, group := range []string{"sent", "drafts"} {
		_, err := parse([]string{group, "list", "--student-id", id, "--account-id", id})
		requireCode(t, err, "INVALID_ARGUMENT")
		for _, flag := range []string{"--student-id", "--account-id"} {
			if _, err := parse([]string{group, "list", flag, id}); err != nil {
				t.Fatal(err)
			}
		}
	}
}
func composePlan(t *testing.T, ttl time.Duration) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plan")
	input := path + ".input"
	if err := os.WriteFile(input, []byte(`{"bodyText":"test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := app.PreviewPlan(path, "email compose remote-v1", "https://api.example.org", id, ttl, plan{InputPath: input, BodyHash: fmt.Sprintf("%x", sha256.Sum256([]byte("test"))), Body: object{"action": "compose", "requestId": id}})
	if err != nil {
		t.Fatal(err)
	}
	return path
}
func TestMalformedCommitRecovery(t *testing.T) {
	for _, body := range []string{"null", "[]", "true", "{}", `{"requestId":"` + id + `","result":{"id":4,"status":"sending"}}`} {
		calls := 0
		_, err := execute(t, func(r *http.Request) (*http.Response, error) {
			calls++
			return response(body), nil
		}, "compose", "--plan", composePlan(t, time.Minute), "--confirm")
		e := requireCode(t, err, "EMAIL_SEND_OUTCOME_UNKNOWN")
		if calls != 1 || e.RequestID != id || !strings.Contains(e.Message, "operations get --request-id "+id) {
			t.Fatal(body, e)
		}
	}
}
func TestExpiredEmailPlan(t *testing.T) {
	_, err := execute(t, func(*http.Request) (*http.Response, error) { t.Fatal("expired plan submitted"); return nil, nil }, "compose", "--plan", composePlan(t, -time.Minute), "--confirm")
	requireCode(t, err, "EMAIL_PLAN_STALE")
}

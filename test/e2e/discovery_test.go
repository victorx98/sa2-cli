package e2e

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// Agents read the command schema and bundled skills before signing in, so both
// must work without configuration, credentials or network access.
func TestDiscoveryCommandsRunOffline(t *testing.T) {
	var requests atomic.Int32
	h := startHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})

	var schema struct {
		Groups []struct {
			Group    string
			Commands []struct {
				Command, Confirmation string
				Usage                 []string
			}
		}
	}
	raw := h.expect(h.command("", "open", "schema", "sessions", "create"), 0, "")
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if len(schema.Groups) != 1 || len(schema.Groups[0].Commands) != 1 {
		t.Fatalf("schema %s", raw)
	}
	if c := schema.Groups[0].Commands[0]; c.Command != "sessions create" || c.Confirmation != "plan" ||
		len(c.Usage) != 1 || !strings.Contains(c.Usage[0], "--plan FILE --confirm") {
		t.Fatalf("schema %s", raw)
	}

	var doc struct{ Name, File, Content string }
	raw = h.expect(h.command("", "open", "skills", "read", "sa2-sessions", "references/errors.md"), 0, "")
	if err := json.Unmarshal(raw, &doc); err != nil || doc.File != "references/errors.md" || !strings.Contains(doc.Content, "PLAN_BLOCKED") {
		t.Fatalf("skills read %s", raw)
	}
	var list struct {
		ReadFirst string
		Skills    []struct{ Name string }
	}
	raw = h.expect(h.command("", "open", "skills", "list"), 0, "")
	if err := json.Unmarshal(raw, &list); err != nil || list.ReadFirst != "sa2-shared" || len(list.Skills) == 0 || list.Skills[0].Name != "sa2-shared" {
		t.Fatalf("skills list %s", raw)
	}

	h.expect(h.command("", "open", "skills", "read", "sa2-sessions", "../sa2-shared/SKILL.md"), 2, "INVALID_ARGUMENT")
	h.expect(h.command("", "open", "schema", "no-such-command"), 2, "INVALID_ARGUMENT")
	if requests.Load() != 0 {
		t.Fatalf("discovery sent %d API requests", requests.Load())
	}
}

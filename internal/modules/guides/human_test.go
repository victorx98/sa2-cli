package guides

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
)

func TestSkillsOutputModes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var out strings.Builder
	cli := app.App{Registry: app.NewRegistry(New(fixture)), Out: &out, Version: "v1"}
	execute := func(exit int, args ...string) string {
		t.Helper()
		out.Reset()
		if got := cli.Run(t.Context(), append([]string{"skills"}, args...)); got != exit {
			t.Fatalf("%v exit %d: %s", args, got, out.String())
		}
		return out.String()
	}
	for _, args := range [][]string{{"list"}, {"read", Base}, {"status"}, {"read", "unknown"}} {
		exit := 0
		if args[0] == "read" && args[1] == "unknown" {
			exit = 2
		}
		got := execute(exit, args...)
		if !json.Valid([]byte(got)) || strings.Count(got, "\n") != 1 || got != execute(exit, append(args, "--json")...) {
			t.Fatalf("expected single-line JSON for %v: %q", args, got)
		}
	}
	if got := execute(0, "read", "sa2-records", "references/write.md", "--human"); got != "# Write\n" {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		args, want string
		exit       int
	}{
		{"list --human", "sa2-records\n  维护服务记录。", 0},
		{"read unknown --human", "Error [INVALID_ARGUMENT]", 2},
		{"install --human --json", "INVALID_ARGUMENT", 2},
		{"status --human", "2 missing", 0},
		{"install --human", "2 installed", 0},
		{"update --human", "All 2 skills are up to date.", 0},
		{"status --human", "2 current", 0},
		{"uninstall --human", "2 removed", 0},
		{"uninstall --human", "No managed skills to remove.", 0},
	} {
		if got := execute(tc.exit, strings.Fields(tc.args)...); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", tc.args, got)
		}
	}
}

func TestHumanReportHighlightsSkippedSkills(t *testing.T) {
	r := report{operation: "update", Version: "v2", Skills: []skillState{
		{Name: "sa2-a", State: "current"},
		{Name: "sa2-b", State: "updated"},
		{Name: "sa2-c", State: "modified"},
		{Name: "sa2-d\x1b", State: "unmanaged"},
	}}
	got := humanReport(r)
	if strings.Contains(got, "sa2-a") || strings.Contains(got, "\x1b") || !strings.Contains(got, "skipped (locally modified)") || !strings.Contains(got, "skipped (unmanaged)") || !strings.Contains(got, "1 updated") {
		t.Fatal(got)
	}
}

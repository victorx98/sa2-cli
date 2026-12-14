package auth

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/victorx98/sa2-cli/skills"
)

func TestInstallSkillsPreservesExistingDirectories(t *testing.T) {
	target := filepath.Join(t.TempDir(), ".agents", "skills")
	existing := filepath.Join(target, "sa2-shared")
	if err := os.MkdirAll(existing, 0755); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(existing, "SKILL.md")
	if err := os.WriteFile(original, []byte("custom"), 0644); err != nil {
		t.Fatal(err)
	}
	installed, kept, err := installSkills(skills.Installable, target)
	if err != nil {
		t.Fatal(err)
	}
	if installed == 0 || kept == 0 {
		t.Fatalf("installed=%d kept=%d", installed, kept)
	}
	data, err := os.ReadFile(original)
	if err != nil || string(data) != "custom" {
		t.Fatalf("existing skill changed: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(target, "sa2-student-records", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	more, keptAgain, err := installSkills(skills.Installable, target)
	if err != nil || more != 0 || keptAgain != installed+kept {
		t.Fatalf("repeat: installed=%d kept=%d err=%v", more, keptAgain, err)
	}
}

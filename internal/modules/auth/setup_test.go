package auth

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/victorx98/sa2-cli/skills"
)

func TestSetupAcceptsLocalOriginAndPromptsForEmail(t *testing.T) {
	inv, err := parseSetup([]string{"--save", "--auth", "email"})
	if err != nil || inv.ValidateOrigin != nil {
		t.Fatalf("local setup rejected: %v", err)
	}
	in, err := os.CreateTemp(t.TempDir(), "email")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if _, err := in.WriteString("person@example.com\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	prompt, err := os.CreateTemp(t.TempDir(), "prompt")
	if err != nil {
		t.Fatal(err)
	}
	defer prompt.Close()
	email, err := setupEmail(in, prompt)
	if err != nil || email != "person@example.com" {
		t.Fatalf("email=%q err=%v", email, err)
	}
}

func TestSetupAuthOptions(t *testing.T) {
	in, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	prompt, err := os.CreateTemp(t.TempDir(), "prompt")
	if err != nil {
		t.Fatal(err)
	}
	defer prompt.Close()
	if method, err := setupAuth(in, prompt, "http://localhost:8080", ""); err != nil || method != "email" {
		t.Fatalf("local default: %q, %v", method, err)
	}
	if _, err := setupAuth(in, prompt, "http://localhost:8080", "feishu"); err == nil {
		t.Fatal("local HTTP accepted Feishu login")
	}
	if method, err := setupAuth(in, prompt, "https://sa2.mentorx.org", "email"); err != nil || method != "email" {
		t.Fatalf("HTTPS email: %q, %v", method, err)
	}
	if method, err := setupAuth(in, prompt, "https://sa2.mentorx.org", "feishu"); err != nil || method != "feishu" {
		t.Fatalf("HTTPS Feishu: %q, %v", method, err)
	}
	if _, err := parseSetup([]string{"--save", "--auth", "other"}); err == nil {
		t.Fatal("unknown authentication method accepted")
	}
}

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

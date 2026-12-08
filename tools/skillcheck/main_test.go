package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/cmd/sa2/commands"
	"github.com/victorx98/sa2-cli/skills"
)

func TestGuideCommandsUseCLIArguments(t *testing.T) {
	notes := filepath.Join(t.TempDir(), "notes.html")
	if err := os.WriteFile(notes, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	g := guideExamples{commands.Registry(), notes}
	cases := []struct {
		line          string
		inline, valid bool
	}{
		{"reference companies get --id example", true, true},
		{"reference companies update --id example --body-file 'directory with spaces/company.json'", false, true},
		{"reference companies list --search \"two words\"", true, true},
		{"--api-url=ORIGIN reference companies get --id=example", false, true},
		{"--api-url ORIGIN students list --page 1", true, true},
		{"students list --page-\\\r\nsize 12", false, true},
		{"reports monthly milestone update --student-id STUDENT_ID --period 2026-06 --report-id REPORT_ID --key milestone --expected-updated-at UPDATED_AT --notes-file=NOTES_FILE", false, true},
		{"sessions find --kind student|mentor --text …", true, true},
		{"interviews resumes [--student-id ID]", true, true},
		{"students list --bogus", true, false},
		{"sessions list --bogus", false, false},
		{"students list --page 0", true, false},
		{"reference RESOURCE missing", true, false},
		{"interviews op missing", true, false},
		{"students list --page", true, false},
		{"--api-url=ORIGIN missing-command", true, false},
		{"--api-url ORIGIN missing-command", true, false},
		{"--dev missing-command", true, false},
		{"--dev --api-url=ORIGIN students list", true, false},
		{"students mentors list", true, true},   // prose may refer to a command by name
		{"students mentors list", false, false}, // a shell example needs its student ID
		{"--api-url=ORIGIN students mentors list", true, false},
		{"students mentors list --student-id ID --bogus", true, false},
		{"reference companies list --search 'unfinished", true, false},
	}
	for _, tc := range cases {
		line := "sa2 " + tc.line
		if tc.inline {
			line = "Use `" + line + "` for this task."
		}
		if err := g.check(line); (err == nil) != tc.valid {
			t.Errorf("%q: err=%v, want valid=%t", line, err, tc.valid)
		}
	}
}

func TestSkillFrontmatter(t *testing.T) {
	const header = "name: demo\ndescription: documents the command"
	for _, s := range []string{"---\n" + header + "\n---\n\nbody", "---\r\nname: demo\r\ndescription: text\r\n---\r\n", "---\n" + header + "\n---"} {
		if _, _, err := frontmatter(s, "demo"); err != nil {
			t.Errorf("valid block: %v", err)
		}
	}
	for _, s := range []string{
		header + "\n---\nbody",
		"\n---\n" + header + "\n---\n",
		"---\n" + header + "\nbody",
		"---\nname: other\ndescription: text\n---\n",
		"---\nname: demo\ndescription:  \n---\n",
	} {
		if _, _, err := frontmatter(s, "demo"); err == nil {
			t.Errorf("accepted invalid frontmatter %q", s)
		}
	}
}

func checkoutGuides(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.CopyFS("skills", skills.Guides); err != nil {
		t.Fatal(err)
	}
}

func TestStandaloneLegacyInstallations(t *testing.T) {
	checkoutGuides(t)
	if err := check(true); err != nil {
		t.Fatal(err)
	}
	if err := check(false); err != nil {
		t.Fatal(err)
	}
	canonical := map[string]bool{}
	for _, alias := range skills.Aliases {
		canonical[alias.Source] = true
		sub, err := fs.Sub(os.DirFS("skills"), alias.Name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(filepath.Join("installed", alias.Name), sub); err != nil {
			t.Fatal(err)
		}
	}
	installed := os.DirFS("installed")
	const notes = "fixture-notes.html"
	if err := os.WriteFile(notes, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	examples := guideExamples{commands.Registry(), notes}
	for _, alias := range skills.Aliases {
		err := fs.WalkDir(installed, alias.Name, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".md") {
				return err
			}
			b, err := fs.ReadFile(installed, file)
			if err != nil {
				return err
			}
			doc := string(b)
			if file == alias.Name+"/SKILL.md" {
				if _, _, err := frontmatter(doc, alias.Name); err != nil {
					return err
				}
			}
			for _, line := range strings.Split(doc, "\n") {
				if strings.HasPrefix(line, "<!-- Generated from ") {
					continue
				}
				for _, id := range identifier.FindAllString(line, -1) {
					if canonical[id] {
						t.Errorf("%s requires missing installation %s", file, id)
					}
				}
			}
			return checkGuide(installed, examples, file, doc)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := fs.ReadFile(installed, "sa2-manage-student-mentors/SKILL.md")
	if err != nil || !strings.Contains(string(b), "sa2-book-session") || !strings.Contains(string(b), "sa2-manage-comm-session") {
		t.Fatalf("student mentor workflows must link to their original installation names: %v", err)
	}
}

func TestSkillcheckRejectsIncompleteFrontmatter(t *testing.T) {
	checkoutGuides(t)
	mainGuide := filepath.Join("skills", "sa2-shared", "SKILL.md")
	original, err := os.ReadFile(mainGuide)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainGuide, []byte(strings.TrimPrefix(string(original), "---\n")), 0644); err != nil {
		t.Fatal(err)
	}
	for _, regenerate := range []bool{false, true} {
		if err := check(regenerate); err == nil || !strings.Contains(err.Error(), "frontmatter") {
			t.Errorf("missing opening delimiter passed skillcheck (sync=%v): %v", regenerate, err)
		}
	}
}

func TestSkillcheckRejectsUnregisteredReleaseGuide(t *testing.T) {
	checkoutGuides(t)
	extra := filepath.Join("skills", "new-workflow")
	if err := os.Mkdir(extra, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extra, "SKILL.md"), []byte("---\nname: new-workflow\ndescription: new\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, sync := range []bool{false, true} {
		if err := check(sync); err == nil || !strings.Contains(err.Error(), "new-workflow") {
			t.Errorf("unregistered release directory passed skillcheck (sync=%v): %v", sync, err)
		}
	}
}

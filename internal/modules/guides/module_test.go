package guides

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/skills"
)

var fixture = fstest.MapFS{
	"sa2-records/SKILL.md":            {Data: []byte("---\r\nname: sa2-records\r\ndescription: 维护服务记录。\r\n---\r\n\r\n# Records\r\n")},
	"sa2-records/references/write.md": {Data: []byte("# Write\n")},
	"sa2-shared/SKILL.md":             {Data: []byte("---\nname: sa2-shared\ndescription: 先读这里。\n---\n# Shared\n")},
	"notes/README.md":                 {Data: []byte("not a skill")},
	"secret.txt":                      {Data: []byte("outside every skill")},
}

func run(t *testing.T, argv ...string) (any, error) {
	t.Helper()
	r := app.NewRegistry(New(fixture))
	cmd, rest, ok := r.Lookup(append([]string{"skills"}, argv...))
	if !ok {
		t.Fatal("skills is not registered")
	}
	inv, err := cmd.Parse(rest)
	if err != nil {
		return nil, err
	}
	if inv.Access != app.Local {
		t.Fatal("skills must run without credentials")
	}
	return inv.Run(t.Context(), app.Env{})
}

func TestListStartsWithTheSharedSkill(t *testing.T) {
	out, err := run(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	list := out.(map[string]any)["skills"].([]Skill)
	if len(list) != 2 || list[0].Name != Base || list[0].Description != "先读这里。" {
		t.Fatalf("listed %+v", list)
	}
	if list[1].Description != "维护服务记录。" || !slices.Equal(list[1].Files, []string{"SKILL.md", "references/write.md"}) {
		t.Fatalf("listed %+v", list[1])
	}
}

func TestReadReturnsOneFileOfASkill(t *testing.T) {
	out, err := run(t, "read", "sa2-records")
	if err != nil {
		t.Fatal(err)
	}
	if doc := out.(Document); doc.File != "SKILL.md" || !strings.Contains(doc.Content, "# Records") || len(doc.Files) != 2 {
		t.Fatalf("read %+v", doc)
	}
	out, err = run(t, "read", "sa2-records", "references/write.md")
	if err != nil || out.(Document).Content != "# Write\n" {
		t.Fatalf("read %+v %v", out, err)
	}
}

func TestReadStaysInsideTheNamedSkill(t *testing.T) {
	for _, argv := range [][]string{
		{"read", "notes"},
		{"read", "missing"},
		{"read", "../secret.txt"},
		{"read", "sa2-records/references"},
		{"read", "sa2-records", "../sa2-shared/SKILL.md"},
		{"read", "sa2-records", "/etc/passwd"},
		{"read", "sa2-records", "references"},
		{"read", "sa2-records", `references\write.md`},
		{"read", "sa2-records", "SKILL.md", "extra"},
		{"read"},
		{"list", "extra"},
		{"list", "--all"},
		{"remove"},
	} {
		_, err := run(t, argv...)
		if public, ok := clierr.Public(err); !ok || public.Exit != 2 {
			t.Errorf("%q: %v", argv, err)
		}
	}
}

func TestEverySkillShipsWithTheExecutable(t *testing.T) {
	list, err := List(skills.Guides)
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := fs.ReadDir(skills.Guides, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != len(dirs) || list[0].Name != Base {
		t.Fatalf("bundled %d skills for %d directories", len(list), len(dirs))
	}
	for _, s := range list {
		if s.Description == "" || !slices.Contains(s.Files, "SKILL.md") {
			t.Errorf("%s is missing its description or SKILL.md", s.Name)
		}
	}
}

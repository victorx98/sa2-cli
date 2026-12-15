// Package guides prints the agent skills bundled with the executable, so an
// agent can read the guide that matches the installed command set.
package guides

import (
	"context"
	"flag"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/skills"
)

// Base is the shared guide an agent reads before any business guide.
const Base = "sa2-shared"

const Help = `sa2 skills list
sa2 skills read NAME [FILE]
sa2 skills install
sa2 skills update
sa2 skills status
sa2 skills uninstall
Output defaults to text in a terminal and JSON in pipes and files.
Append --json for scripts or --human for text (raw Markdown for read).

Manage bundled skills offline in ~/.agents/skills. Install and update sync the
bundled version. Uninstall removes managed skills. Local edits and unmanaged
directories are preserved. Status is read-only. List and read use embedded files.
Read sa2-shared first, then the skill for the business. FILE is a path inside the
skill, such as references/booking.md; it defaults to SKILL.md.
`

var Module = New(skills.Guides)

// New serves the skills in guides, one directory per skill with a SKILL.md.
func New(guides fs.FS) app.Module {
	return app.Module{Commands: []app.Command{{
		Path:     "skills",
		Overview: "  skills list | read | install | update | status | uninstall    Manage agent skills offline",
		Help:     Help,
		Human:    human,
		Operations: map[string]app.Confirmation{"list": app.Direct, "read": app.Direct,
			"install": app.Direct, "update": app.Direct, "status": app.Direct, "uninstall": app.Direct},
		Parser: app.Parser{Parse: func(argv []string) (app.Invocation, error) { return parse(guides, argv) }},
	}}}
}

type catalog struct {
	ReadFirst string  `json:"readFirst"`
	Skills    []Skill `json:"skills"`
}

type Skill struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Files       []string `json:"files"`
}

type Document struct {
	Name    string   `json:"name"`
	File    string   `json:"file"`
	Content string   `json:"content"`
	Files   []string `json:"files"`
}

func parse(guides fs.FS, argv []string) (app.Invocation, error) {
	if len(argv) == 0 || slices.Contains(argv, "--help") || slices.Contains(argv, "-h") {
		return app.Invocation{}, flag.ErrHelp
	}
	for _, arg := range argv {
		if strings.HasPrefix(arg, "-") {
			return app.Invocation{}, clierr.Argument
		}
	}
	local := func(result any) app.Invocation {
		return app.Invocation{Access: app.Local, Run: func(context.Context, app.Env) (any, error) { return result, nil }}
	}
	if len(argv) == 1 {
		switch argv[0] {
		case "install", "update", "status", "uninstall":
			return app.Invocation{Access: app.Local, Run: func(_ context.Context, env app.Env) (any, error) {
				return manage(guides, argv[0], env.Version)
			}}, nil
		}
	}
	switch {
	case argv[0] == "list" && len(argv) == 1:
		list, err := List(guides)
		if err != nil {
			return app.Invocation{}, err
		}
		return local(catalog{Base, list}), nil
	case argv[0] == "read" && (len(argv) == 2 || len(argv) == 3):
		file := "SKILL.md"
		if len(argv) == 3 {
			file = argv[2]
		}
		doc, err := Read(guides, argv[1], file)
		if err != nil {
			return app.Invocation{}, err
		}
		return local(doc), nil
	}
	return app.Invocation{}, clierr.Argument
}

// List returns every skill with its description, starting with Base.
func List(guides fs.FS) ([]Skill, error) {
	entries, err := fs.ReadDir(guides, ".")
	if err != nil {
		return nil, internal()
	}
	var list []Skill
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, err := fs.ReadFile(guides, entry.Name()+"/SKILL.md")
		if err != nil {
			continue
		}
		files, err := filesOf(guides, entry.Name())
		if err != nil {
			return nil, internal()
		}
		list = append(list, Skill{Name: entry.Name(), Description: description(string(raw)), Files: files})
	}
	slices.SortStableFunc(list, func(a, b Skill) int {
		if (a.Name == Base) != (b.Name == Base) {
			if a.Name == Base {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return list, nil
}

// Read returns one file of a skill. Paths are relative to the skill directory.
func Read(guides fs.FS, name, file string) (Document, error) {
	if !fs.ValidPath(name) || strings.Contains(name, "/") {
		return Document{}, unknownSkill()
	}
	if _, err := fs.Stat(guides, name+"/SKILL.md"); err != nil {
		return Document{}, unknownSkill()
	}
	full := path.Join(name, file)
	info, err := fs.Stat(guides, full)
	if !fs.ValidPath(file) || strings.Contains(file, `\`) || err != nil || !info.Mode().IsRegular() {
		return Document{}, clierr.New("INVALID_ARGUMENT", "This skill has no such file. Run sa2 skills read NAME --json to see its files.", 2)
	}
	raw, err := fs.ReadFile(guides, full)
	if err != nil {
		return Document{}, internal()
	}
	files, err := filesOf(guides, name)
	if err != nil {
		return Document{}, internal()
	}
	return Document{Name: name, File: file, Content: string(raw), Files: files}, nil
}

func filesOf(guides fs.FS, name string) ([]string, error) {
	var files []string
	err := fs.WalkDir(guides, name, func(file string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, strings.TrimPrefix(file, name+"/"))
		}
		return err
	})
	return files, err
}

// description reads the single-line description from the SKILL.md front matter.
func description(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	head, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return ""
	}
	head, _, _ = strings.Cut(head, "\n---")
	for _, line := range strings.Split(head, "\n") {
		if value, ok := strings.CutPrefix(line, "description:"); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func unknownSkill() error {
	return clierr.New("INVALID_ARGUMENT", "Unknown skill. Run sa2 skills list to see the bundled skills.", 2)
}

func internal() error {
	return clierr.New("INTERNAL_ERROR", "The bundled skills could not be read.", 1)
}

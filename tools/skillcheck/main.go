// Command skillcheck validates the maintained guides and their standalone compatibility copies.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/victorx98/sa2-cli/cmd/sa2/commands"
	"github.com/victorx98/sa2-cli/skills"
)

var link = regexp.MustCompile(`\]\(([^()\s]+)\)`)
var identifier = regexp.MustCompile(`[a-zA-Z0-9_-]+`)

func main() {
	syncLegacy := flag.Bool("sync-legacy", false, "regenerate standalone guides for existing skill installations")
	flag.Parse()
	if err := check(*syncLegacy); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func check(syncLegacy bool) error {
	release := os.DirFS("skills")
	dirs, err := skills.BusinessDirectories(release)
	if err != nil {
		return err
	}
	// The reports parser validates a regular UTF-8 notes file before authentication.
	notes, err := os.CreateTemp("", "sa2-skillcheck-notes-*")
	if err != nil {
		return err
	}
	defer os.Remove(notes.Name())
	if err := notes.Close(); err != nil {
		return err
	}
	examples := guideExamples{commands.Registry(), notes.Name()}
	for _, name := range dirs {
		err := fs.WalkDir(release, name, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(file, ".md") {
				return err
			}
			raw, err := fs.ReadFile(release, file)
			if err != nil {
				return err
			}
			if file == name+"/SKILL.md" {
				if _, _, err := frontmatter(string(raw), name); err != nil {
					return fmt.Errorf("%s: %w", file, err)
				}
			}
			return checkGuide(release, examples, file, string(raw))
		})
		if err != nil {
			return err
		}
	}
	for _, a := range skills.Aliases {
		if err := compatibilityCopy(release, a, syncLegacy); err != nil {
			return err
		}
	}
	fmt.Printf("Verified %d business guides and %d compatibility entries.\n", len(dirs), len(skills.Aliases))
	return nil
}

func frontmatter(text, name string) (string, string, error) {
	content, opened := strings.CutPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "---\n")
	head, body, closed := strings.Cut(content, "\n---\n")
	if !closed {
		head, closed = strings.CutSuffix(content, "\n---")
	}
	if !opened || !closed {
		return "", "", fmt.Errorf("expected a frontmatter block starting on the first line")
	}
	var actual, description string
	for _, line := range strings.Split(head, "\n") {
		key, value, _ := strings.Cut(line, ":")
		switch key {
		case "name":
			actual = strings.TrimSpace(value)
		case "description":
			description = strings.TrimSpace(value)
		}
	}
	if actual != name || description == "" {
		return "", "", fmt.Errorf("expected skill name %q and a description", name)
	}
	return head, body, nil
}

func checkGuide(release fs.FS, examples guideExamples, file, text string) error {
	for _, match := range link.FindAllStringSubmatch(text, -1) {
		target, _, _ := strings.Cut(match[1], "#")
		if target == "" || strings.Contains(target, "://") {
			continue
		}
		if _, err := fs.Stat(release, path.Join(path.Dir(file), target)); err != nil {
			return fmt.Errorf("%s: broken link %s", file, target)
		}
	}
	if err := examples.check(text); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

// Use the installation's own name for self-references. Other guides use the
// original public entry point, including sa2-book-session for a new booking.
func legacyMarkdown(a skills.Alias, rel string, raw []byte) ([]byte, error) {
	names := map[string]string{a.Source: a.Name}
	for _, entry := range skills.Aliases {
		if _, exists := names[entry.Source]; !exists {
			names[entry.Source] = entry.Name
		}
	}
	rewrite := func(s string) string {
		return identifier.ReplaceAllStringFunc(s, func(id string) string {
			if replacement, ok := names[id]; ok {
				return replacement
			}
			return id
		})
	}
	if rel != "SKILL.md" {
		return []byte(rewrite(string(raw))), nil
	}
	head, body, err := frontmatter(string(raw), a.Source)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(rewrite(head), "\n")
	for i, line := range lines {
		if a.Description != "" && strings.HasPrefix(line, "description:") {
			lines[i] = "description: " + a.Description
		}
	}
	marker := fmt.Sprintf("<!-- Generated from %s. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->", a.Source)
	return []byte("---\n" + strings.Join(lines, "\n") + "\n---\n\n" + marker + "\n" + rewrite(body)), nil
}

// Compatibility entries are regular files so copying one skill directory works on every supported OS.
func compatibilityCopy(release fs.FS, a skills.Alias, write bool) error {
	root := filepath.Join("skills", a.Name)
	expected := map[string]bool{}
	err := fs.WalkDir(release, a.Source, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(release, file)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(file, a.Source+"/")
		dest := filepath.Join(root, filepath.FromSlash(rel))
		expected[dest] = true
		if strings.HasSuffix(rel, ".md") {
			raw, err = legacyMarkdown(a, rel, raw)
			if err != nil {
				return err
			}
		}
		saved, err := os.ReadFile(dest)
		if err == nil && bytes.Equal(raw, saved) {
			return nil
		}
		if !write {
			return fmt.Errorf("%s differs from %s; run go run ./tools/skillcheck -sync-legacy", dest, file)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		return os.WriteFile(dest, raw, 0644)
	})
	if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !expected[file] {
			return fmt.Errorf("%s is obsolete; remove it from the compatibility copy", file)
		}
		return err
	})
}

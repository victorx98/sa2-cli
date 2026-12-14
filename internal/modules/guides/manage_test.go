package guides

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	check := func(bundle fs.FS, op, version, first, second string) {
		t.Helper()
		r, err := syncSkills(bundle, root, op, version)
		if err != nil || len(r.Skills) != 2 || r.Skills[0].State != first || r.Skills[1].State != second {
			t.Fatalf("%s: %+v %v", op, r, err)
		}
	}
	check(fixture, "status", "1", "missing", "missing")
	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("status created directory")
	}
	check(fixture, "install", "1", "installed", "installed")
	check(fixture, "install", "1", "current", "current")
	check(fixture, "status", "2", "outdated", "outdated")
	check(fixture, "update", "2", "updated", "updated")
	changed := fstest.MapFS{"sa2-shared/SKILL.md": {Data: []byte("replacement")}}
	check(changed, "status", "2", "outdated", "retired")
	check(changed, "update", "2", "updated", "removed")
	check(fixture, "uninstall", "2", "removed", "missing")
	check(fixture, "uninstall", "2", "missing", "missing")
}

func TestPreserveUserFiles(t *testing.T) {
	for _, file := range []string{"SKILL.md", "references/write.md", "extra.txt", marker} {
		t.Run(file, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			root := filepath.Join(home, ".agents", "skills")
			if err := os.MkdirAll(filepath.Join(root, Base), 0755); err != nil {
				t.Fatal(err)
			}
			if _, err := run(t, "install"); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "sa2-records", file)
			if err := os.WriteFile(path, []byte("mine"), 0600); err != nil {
				t.Fatal(err)
			}
			for _, op := range []string{"status", "install", "update", "uninstall"} {
				out, err := run(t, op)
				if err != nil {
					t.Fatal(err)
				}
				states := out.(report).Skills
				want := "modified"
				if file == marker {
					want = "unmanaged"
				}
				if states[0].State != "unmanaged" || states[1].State != want {
					t.Fatal(states)
				}
				if data, err := os.ReadFile(path); err != nil || string(data) != "mine" {
					t.Fatal("lost user file", err)
				}
			}
		})
	}
}

func TestPreserveLinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, Base)); err != nil {
		t.Skip(err)
	}
	if _, err := syncSkills(fixture, root, "install", "1"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(root, "sa2-records", "link")); err != nil {
		t.Fatal(err)
	}
	out, err := syncSkills(fixture, root, "uninstall", "1")
	if err != nil || out.Skills[0].State != "unmanaged" || out.Skills[1].State != "modified" {
		t.Fatal(out, err)
	}
}

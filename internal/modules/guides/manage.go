package guides

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const marker = ".sa2-cli.json"

type receipt struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Digest  string `json:"sha256"`
}

type skillState struct {
	Name             string `json:"name"`
	State            string `json:"state"`
	InstalledVersion string `json:"installedVersion,omitempty"`
}

type report struct {
	operation string
	Directory string       `json:"directory"`
	Version   string       `json:"version"`
	Skills    []skillState `json:"skills"`
}

func manage(bundle fs.FS, op, version string) (report, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return report{}, clierr.New("SKILLS_HOME", "An absolute home directory is required.", 1)
	}
	root := filepath.Join(home, ".agents", "skills")
	result, err := syncSkills(bundle, root, op, version)
	if err != nil {
		return report{}, clierr.New("SKILLS_IO", fmt.Sprintf("Could not %s skills: %v. Check sa2 skills status before retrying.", op, err), 1)
	}
	return result, nil
}

func syncSkills(bundle fs.FS, root, op, version string) (report, error) {
	result := report{operation: op, Directory: root, Version: version}
	list, err := List(bundle)
	if err != nil {
		return result, err
	}
	bundled := map[string]bool{}
	for _, s := range list {
		bundled[s.Name] = true
	}
	// Include previously managed skills retired from this release.
	dirs, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return result, err
	}
	for _, d := range dirs {
		if d.IsDir() && strings.HasPrefix(d.Name(), "sa2-") && !bundled[d.Name()] {
			list = append(list, Skill{Name: d.Name()})
		}
	}
	for _, s := range list {
		dest := filepath.Join(root, s.Name)
		old, state, err := inspect(dest, s.Name)
		if err != nil {
			return result, err
		}
		var source fs.FS
		next := receipt{Name: s.Name, Version: version}
		if bundled[s.Name] {
			source, err = fs.Sub(bundle, s.Name)
			if err != nil {
				return result, err
			}
			next.Digest, err = digest(source)
			if err != nil {
				return result, err
			}
		} else if old.Name == "" {
			continue
		}

		if state == "managed" {
			switch {
			case source == nil:
				state = "retired"
			case old == next:
				state = "current"
			default:
				state = "outdated"
			}
		}
		change := skillState{s.Name, state, old.Version}
		switch {
		case state == "modified" || state == "unmanaged" || op == "status":
		case op == "uninstall" || state == "retired":
			if state != "missing" {
				if err := replace(dest, old, nil, next); err != nil {
					return result, err
				}
				change.State = "removed"
				change.InstalledVersion = ""
			}
		case state == "missing" || state == "outdated":
			if err := replace(dest, old, source, next); err != nil {
				return result, err
			}
			change.State = "installed"
			if state == "outdated" {
				change.State = "updated"
			}
			change.InstalledVersion = version
		}
		result.Skills = append(result.Skills, change)
	}
	return result, nil
}

func inspect(dir, name string) (receipt, string, error) {
	var old receipt
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return old, "missing", nil
	}
	if err != nil {
		return old, "", err
	}
	if !info.IsDir() {
		return old, "unmanaged", nil
	}
	file := filepath.Join(dir, marker)
	info, err = os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return old, "unmanaged", nil
	}
	if err != nil {
		return old, "", err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return old, "", err
	}
	if json.Unmarshal(raw, &old) != nil || old.Name != name || old.Digest == "" {
		return receipt{}, "unmanaged", nil
	}
	sum, err := digest(os.DirFS(dir))
	if err != nil {
		return old, "", err
	}
	if sum != old.Digest {
		return old, "modified", nil
	}
	return old, "managed", nil
}

// Hash paths and file contents in lexical order. Never follow links.
func digest(tree fs.FS) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == marker {
			return err
		}
		fmt.Fprintf(h, "%q %s\n", path, d.Type())
		if !d.Type().IsRegular() {
			return nil
		}
		f, err := tree.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		content := sha256.New()
		if _, err = io.Copy(content, f); err != nil {
			return err
		}
		h.Write(content.Sum(nil))
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

// Stage a complete directory on the same filesystem. Recheck the displaced
// copy before deleting it, in case it changed since the initial inspection.
func replace(dest string, old receipt, source fs.FS, next receipt) error {
	root := filepath.Dir(dest)
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, ".sa2-stage-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	fresh := filepath.Join(tmp, "new")
	if source != nil {
		defer os.RemoveAll(fresh)
		if err := os.CopyFS(fresh, source); err != nil {
			return err
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(fresh, marker), raw, 0600); err != nil {
			return err
		}
		if old.Name == "" {
			return os.Rename(fresh, dest)
		}
	}
	backup := filepath.Join(tmp, "old")
	if err = os.Rename(dest, backup); err != nil {
		return err
	}
	check, state, err := inspect(backup, next.Name)
	if err == nil && (state != "managed" || check != old) {
		err = fmt.Errorf("%s changed during installation", dest)
	}
	if err == nil && source != nil {
		err = os.Rename(fresh, dest)
	}
	if err != nil {
		return errors.Join(err, os.Rename(backup, dest))
	}
	return os.RemoveAll(backup)
}

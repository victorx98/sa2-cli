package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Keep the dependency rules true as new commands are added.
func TestLayerDependencies(t *testing.T) {
	const root = "../internal"
	const prefix = "github.com/victorx98/sa2-cli/"
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		src, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range src.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			within, local := strings.CutPrefix(name, prefix)
			if !local {
				continue
			}
			section, _, _ := strings.Cut(strings.TrimPrefix(within, "internal/"), "/")
			invalid := strings.HasPrefix(within, "cmd/") || section == "testkit"
			switch parts[0] {
			case "app":
				invalid = invalid || section == "modules"
			case "platform":
				invalid = invalid || section == "modules" || section == "app"
			case "modules":
				invalid = invalid || (section == "modules" && !strings.HasPrefix(within+"/", "internal/modules/"+parts[1]+"/"))
			}
			if invalid {
				t.Errorf("%s imports %s", file, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

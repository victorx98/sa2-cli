package auth

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/skills"
)

var setupCommand = app.Command{
	Path:       "config create-app",
	Overview:   "  config create-app --save              Sign in with Feishu and install skills in this project",
	Help:       "sa2 config create-app --save\nSigns in with Feishu, saves the SA2 session in the OS credential store, and installs missing skills into .agents/skills in the current directory. Existing skills are preserved.\n",
	Operations: map[string]app.Confirmation{"": app.Direct},
	Parser:     app.Parser{Parse: parseSetup},
}

func parseSetup(argv []string) (app.Invocation, error) {
	inv := app.Invocation{Access: app.CredentialStore, InteractiveLogin: true}
	if len(argv) == 1 && (argv[0] == "--help" || argv[0] == "-h") {
		return inv, flag.ErrHelp
	}
	if len(argv) != 1 || argv[0] != "--save" {
		return inv, clierr.Argument
	}
	inv.ValidateOrigin = func(origin string) error {
		if !strings.HasPrefix(origin, "https://") {
			return clierr.New("INVALID_ARGUMENT", "Use an HTTPS API origin for Feishu login.", 2)
		}
		return nil
	}
	inv.Run = func(ctx context.Context, e app.Env) (any, error) {
		identity, err := e.Credentials.SignIn(ctx, e.Origin, func() (api.Result, error) {
			code, err := waitForFeishuCode(ctx, e.Origin, e.Err)
			if err != nil {
				return api.Result{}, err
			}
			return feishuLogin(ctx, e.API, e.Origin, code, e.Origin+"/auth")
		})
		if err != nil {
			return nil, err
		}
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("locate current project: %w", err)
		}
		target := filepath.Join(cwd, ".agents", "skills")
		installed, kept, err := installSkills(skills.Installable, target)
		if err != nil {
			return nil, fmt.Errorf("SA2 login succeeded, but skill installation failed: %w", err)
		}
		return map[string]any{"identity": identity, "skillsDirectory": target, "installed": installed, "kept": kept}, nil
	}
	return inv, nil
}

func installSkills(source fs.FS, target string) (installed, kept int, err error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return 0, 0, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		destination := filepath.Join(target, name)
		if _, err := os.Lstat(destination); err == nil {
			kept++
			continue
		} else if !os.IsNotExist(err) {
			return installed, kept, err
		}
		if err := os.MkdirAll(target, 0755); err != nil {
			return installed, kept, err
		}
		staging, err := os.MkdirTemp(target, ".sa2-skill-")
		if err != nil {
			return installed, kept, err
		}
		copyErr := fs.WalkDir(source, name, func(path string, item fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if path == name {
				return nil
			}
			relative := strings.TrimPrefix(path, name+"/")
			output := filepath.Join(staging, relative)
			if item.IsDir() {
				return os.MkdirAll(output, 0755)
			}
			data, err := fs.ReadFile(source, path)
			if err != nil {
				return err
			}
			return os.WriteFile(output, data, 0644)
		})
		if copyErr == nil {
			copyErr = os.Rename(staging, destination)
		}
		if copyErr != nil {
			_ = os.RemoveAll(staging)
			return installed, kept, copyErr
		}
		installed++
	}
	return installed, kept, nil
}

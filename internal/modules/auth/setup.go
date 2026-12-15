package auth

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"net/mail"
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
	Overview:   "  config create-app --save              Sign in and install skills in this project",
	Help:       "sa2 config create-app --save [--auth feishu|email]\nChoose Feishu or email login on HTTPS. Loopback HTTP supports email login only. Saves the SA2 session in the OS credential store and installs missing skills into .agents/skills in the current directory. Existing skills are preserved.\n",
	Operations: map[string]app.Confirmation{"": app.Direct},
	Parser:     app.Parser{Parse: parseSetup},
}

func parseSetup(argv []string) (app.Invocation, error) {
	inv := app.Invocation{Access: app.CredentialStore, InteractiveLogin: true}
	if len(argv) == 1 && (argv[0] == "--help" || argv[0] == "-h") {
		return inv, flag.ErrHelp
	}
	f := flag.NewFlagSet("config create-app", flag.ContinueOnError)
	f.SetOutput(os.Stderr)
	save := f.Bool("save", false, "")
	auth := f.String("auth", "", "")
	if err := f.Parse(argv); err != nil || f.NArg() != 0 || !*save || (*auth != "" && *auth != "feishu" && *auth != "email") {
		return inv, clierr.Argument
	}
	inv.Run = func(ctx context.Context, e app.Env) (any, error) {
		identity, err := e.Credentials.SignIn(ctx, e.Origin, func() (api.Result, error) {
			method, err := setupAuth(e.In, e.Err, e.Origin, *auth)
			if err != nil {
				return api.Result{}, err
			}
			if method == "feishu" {
				code, err := waitForFeishuCode(ctx, e.Origin, e.Err, false)
				if err != nil {
					return api.Result{}, err
				}
				return feishuLogin(ctx, e.API, e.Origin, code, e.Origin+"/auth")
			}
			email, err := setupEmail(e.In, e.Err)
			if err != nil {
				return api.Result{}, err
			}
			secret, err := (terminal{In: e.In, Err: e.Err}).password(ctx, false)
			defer clear(secret)
			if err != nil {
				return api.Result{}, err
			}
			return login(ctx, e.API, e.Origin, email, secret)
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

func setupAuth(in, prompt *os.File, origin, requested string) (string, error) {
	secure := strings.HasPrefix(origin, "https://")
	if requested == "feishu" && !secure {
		return "", clierr.New("INVALID_ARGUMENT", "Feishu login requires an HTTPS API origin. Use --auth email for this local HTTP API.", 2)
	}
	if requested != "" {
		return requested, nil
	}
	if !secure {
		fmt.Fprintln(prompt, "Local HTTP API: using SA2 email login.")
		return "email", nil
	}
	if _, err := fmt.Fprint(prompt, "Login method [1 Feishu, 2 email]: "); err != nil {
		return "", err
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 32), 64)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", clierr.Argument
	}
	switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
	case "1", "feishu":
		return "feishu", nil
	case "2", "email":
		return "email", nil
	default:
		return "", clierr.New("INVALID_ARGUMENT", "Choose 1 for Feishu or 2 for email login.", 2)
	}
}

func setupEmail(in, prompt *os.File) (string, error) {
	if _, err := fmt.Fprint(prompt, "SA2 email: "); err != nil {
		return "", err
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 256), 320)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", clierr.Argument
	}
	email := strings.TrimSpace(scanner.Text())
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", clierr.New("INVALID_ARGUMENT", "Enter a valid SA2 email address.", 2)
	}
	return email, nil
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

package auth

import (
	"context"
	"flag"
	"io"
	"net/mail"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

var Module = app.Module{Commands: []app.Command{
	setupCommand,
	{
		Path:     "login",
		Overview: "  login --email EMAIL [--password-stdin]  Sign in using an email and password\n  login --feishu [--open-browser]        Scan with Feishu on this computer",
		Help: `sa2 login --email EMAIL [--password-stdin]
sa2 login --feishu [--open-browser]

Enter the password at the hidden prompt or supply it via non-terminal stdin.
Feishu requires HTTPS. Use --open-browser to launch the local browser even
without a terminal and keep the temporary URL out of command output.
`,
		Operations: map[string]app.Confirmation{"": app.Direct},
		Parser:     app.Parser{Parse: parseLogin},
	},
	{
		Path:       "whoami",
		Overview:   "  whoami                                Refresh the session and show the identity",
		Operations: map[string]app.Confirmation{"": app.Direct},
		Parser: app.Parser{Parse: accountCommand("whoami", func(ctx context.Context, e app.Env) (any, error) {
			return e.Credentials.Whoami(ctx, e.Origin)
		})},
	},
	{
		Path:       "logout",
		Overview:   "  logout                                Clear the local session for this origin",
		Operations: map[string]app.Confirmation{"": app.Direct},
		Parser: app.Parser{Parse: accountCommand("logout", func(ctx context.Context, e app.Env) (any, error) {
			err := e.Credentials.Logout(ctx, e.Origin)
			return map[string]bool{"loggedOut": true}, err
		})},
	},
}}

func accountFlags(name string, inv *app.Invocation) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.Func("api-url", "", func(value string) error { inv.APIURL = &value; return nil })
	return f
}

func accountCommand(name string, run func(context.Context, app.Env) (any, error)) func([]string) (app.Invocation, error) {
	return func(argv []string) (app.Invocation, error) {
		inv := app.Invocation{Access: app.CredentialStore, Run: run}
		f := accountFlags(name, &inv)
		if err := f.Parse(argv); err != nil {
			return inv, err
		}
		if f.NArg() != 0 {
			return inv, clierr.Argument
		}
		return inv, nil
	}
}

func parseLogin(argv []string) (app.Invocation, error) {
	inv := app.Invocation{Access: app.CredentialStore}
	f := accountFlags("login", &inv)
	email := f.String("email", "", "")
	stdin := f.Bool("password-stdin", false, "")
	feishu := f.Bool("feishu", false, "")
	openBrowser := f.Bool("open-browser", false, "")
	if err := f.Parse(argv); err != nil {
		return inv, err
	}
	if f.NArg() != 0 || (*openBrowser && !*feishu) {
		return inv, clierr.Argument
	}
	if *feishu {
		if *email != "" || *stdin {
			return inv, clierr.Argument
		}
		inv.ValidateOrigin = func(origin string) error {
			if !strings.HasPrefix(origin, "https://") {
				return clierr.New("INVALID_ARGUMENT", "Use an HTTPS API origin for Feishu login.", 2)
			}
			return nil
		}
	} else {
		*email = strings.TrimSpace(*email)
		address, err := mail.ParseAddress(*email)
		if err != nil || address.Address != *email {
			return inv, clierr.Argument
		}
	}
	inv.InteractiveLogin = !*stdin
	inv.DesktopLogin = *openBrowser
	inv.Run = func(ctx context.Context, e app.Env) (any, error) {
		return e.Credentials.SignIn(ctx, e.Origin, func() (api.Result, error) {
			if *feishu {
				code, err := waitForFeishuCode(ctx, e.Origin, e.Err, *openBrowser)
				if err != nil {
					return api.Result{}, err
				}
				return feishuLogin(ctx, e.API, e.Origin, code, e.Origin+"/auth")
			}
			secret, err := (terminal{In: e.In, Err: e.Err}).password(ctx, *stdin)
			defer clear(secret)
			if err != nil {
				return api.Result{}, err
			}
			return login(ctx, e.API, e.Origin, *email, secret)
		})
	}
	return inv, nil
}

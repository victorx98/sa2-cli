package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/platform/config"
	"github.com/victorx98/sa2-cli/internal/platform/credential"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

type App struct {
	Registry    Registry
	In          *os.File
	Out         io.Writer
	human       func(any) string
	Err         *os.File
	Version     string
	LoadConfig  func() (config.Settings, error)
	API         api.Client
	OpenSession func(context.Context) (session.Vault, *session.Locker, error)
}

type options struct {
	apiURL             *string
	dev, version, help bool
	skipPreflight      bool
	command            Command
	invocation         Invocation
	format             string
}

func (a App) Run(ctx context.Context, argv []string) int {
	opts, err := a.Registry.parse(argv)
	if opts.command.Human != nil && (opts.format == "--human" || (opts.format == "" && isTerminal(a.Out))) {
		a.human = opts.command.Human
	}
	if err != nil {
		return a.failure(err)
	}

	if opts.help {
		a.Registry.help(a.Out, opts.command)
		return 0
	}
	if opts.version {
		fmt.Fprintln(a.Out, a.Version)
		return 0
	}
	execution := opts.invocation
	env := Env{Version: a.Version, In: a.In, Err: a.Err, API: a.API}
	if execution.Access == Local {
		return a.result(execution.Run(ctx, env))
	}
	origin := config.DevelopmentOrigin
	if opts.apiURL != nil {
		origin = *opts.apiURL
	} else if !opts.dev {
		settings, err := a.LoadConfig()
		if err != nil {
			return a.failure(clierr.New("CONFIG_ERROR", err.Error(), 1))
		}
		origin = settings.Origin
	}
	env.Origin, err = api.Origin(origin)
	if err != nil {
		return a.failure(err)
	}
	if execution.ValidateOrigin != nil {
		if err := execution.ValidateOrigin(env.Origin); err != nil {
			return a.failure(err)
		}
	}
	if execution.DesktopLogin || (execution.InteractiveLogin && a.Err != nil && term.IsTerminal(int(a.Err.Fd()))) {
		ctx = session.WithUserInteraction(ctx)
	}
	vault, locks, err := a.OpenSession(ctx)
	if err != nil {
		return a.failure(err)
	}
	defer vault.Close()
	env.Credentials = credential.Service{API: a.API, Vault: vault, Locks: locks}
	if execution.Access == Authenticated {
		result, err := env.Credentials.Renew(ctx, env.Origin)
		if err != nil {
			return a.failure(err)
		}
		defer clear(result.AccessToken)
		env.Identity, env.Token = result.Identity, result.AccessToken
		if !opts.skipPreflight {
			preflight, err := newPreflight(result.Identity.Roles)
			if err != nil {
				return a.failure(err)
			}
			env.API.BeforeCall = preflight
		}
	}
	return a.result(execution.Run(ctx, env))
}

func parseGlobal(argv []string) (options, []string, error) {
	var opts options
	root := flag.NewFlagSet("sa2", flag.ContinueOnError)
	root.SetOutput(io.Discard)
	root.BoolVar(&opts.dev, "dev", false, "")
	root.BoolVar(&opts.skipPreflight, "skip-preflight", false, "")
	root.Func("api-url", "", func(value string) error { opts.apiURL = &value; return nil })
	root.BoolVar(&opts.version, "version", false, "")
	root.BoolVar(&opts.version, "v", false, "")
	if err := root.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			opts.help = true
			return opts, nil, nil
		}
		return opts, nil, clierr.Argument
	}
	return opts, root.Args(), nil
}

// Validate parses the exact CLI argument vector without opening credentials or executing a command.
func (r Registry) Validate(argv []string) error {
	_, err := r.parse(argv)
	return err
}

func (r Registry) parse(argv []string) (options, error) {
	opts, args, err := parseGlobal(argv)
	if err == nil {
		err = r.parseCommand(&opts, args)
	}
	if err == nil && opts.dev && opts.apiURL != nil {
		err = clierr.New("INVALID_ARGUMENT", "Choose either --dev or --api-url.", 2)
	}
	return opts, err
}

func (r Registry) parseCommand(opts *options, args []string) error {
	if len(args) == 0 {
		opts.help = opts.help || !opts.version
		return nil
	}
	if opts.version {
		return clierr.Argument
	}
	cmd, rest, ok := r.Lookup(args)
	if !ok {
		return clierr.Argument
	}
	opts.command = cmd
	if cmd.Human != nil {
		args := make([]string, 0, len(rest))
		for _, arg := range rest {
			if arg != "--human" && arg != "--json" {
				args = append(args, arg)
				continue
			}
			if opts.format != "" {
				opts.format = "--json"
				return clierr.New("INVALID_ARGUMENT", "Choose only one output flag: --human or --json.", 2)
			}
			opts.format = arg
		}
		rest = args
	}
	invocation, err := cmd.Parse(rest)
	opts.invocation = invocation
	if invocation.APIURL != nil {
		opts.apiURL = invocation.APIURL
	}
	if errors.Is(err, flag.ErrHelp) {
		opts.help = true
		return nil
	}
	if err != nil {
		if _, ok := clierr.Public(err); ok {
			return err
		}
		return clierr.Argument
	}
	return nil
}

// HasPath recognizes a bare command or group name in prose. Examples with
// arguments, including global options, must go through Validate.
func (r Registry) HasPath(words []string) bool {
	name := strings.Join(words, " ")
	if len(words) == 0 || len(strings.Fields(name)) != len(words) {
		return false
	}
	for path := range r.commands {
		if name == path || strings.HasPrefix(path, name+" ") {
			return true
		}
	}
	return false
}

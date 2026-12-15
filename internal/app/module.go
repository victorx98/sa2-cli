// Package app parses global options, prepares a command's environment, and writes its result.
package app

import (
	"context"
	"os"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/credential"
)

type Module struct{ Commands []Command }
type Command struct {
	Path       string
	Operations map[string]Confirmation
	// Overview is the entry in the public root help, including alignment and line breaks.
	Overview string
	Help     string
	// Descriptions explains each operation suffix in schema output.
	Descriptions map[string]string
	// Human enables terminal output and --human/--json for this command.
	Human func(any) string
	Parser
}

type Parser struct {
	Parse      func([]string) (Invocation, error)
	canConfirm bool
}

// ConfirmationParser accepts a custom binder for groups mixing local and authenticated commands.
func ConfirmationParser(parse func([]string) (Invocation, error)) Parser {
	return Parser{Parse: parse, canConfirm: true}
}

type Access uint8

const (
	Authenticated Access = iota
	Local
	CredentialStore
)

type Env struct {
	Version     string
	API         api.Client
	Origin      string
	Identity    api.Identity
	Token       []byte
	Credentials credential.Service
	In, Err     *os.File
}

// Invocation captures the validated arguments. Local commands run before loading configuration.
type Invocation struct {
	Access           Access
	InteractiveLogin bool
	DesktopLogin     bool
	APIURL           *string
	ValidateOrigin   func(string) error
	Run              Handler
	write            *writeRequest
}

// SignedIn binds an existing command parser to execution with a renewed credential.
func SignedIn[T any](parse func([]string) (T, error), run func(context.Context, Env, T) (any, error)) Parser {
	return Parser{Parse: func(argv []string) (Invocation, error) {
		options, err := parse(argv)
		if err != nil {
			return Invocation{}, err
		}
		return Invocation{Run: func(ctx context.Context, env Env) (any, error) { return run(ctx, env, options) }}, nil
	}}
}

type Handler func(context.Context, Env) (any, error)

// WithConfirmation binds preview and submission separately so the registry selects
// the handler only after checking the policy of the exact operation.
func WithConfirmation[T any](parse func([]string) (T, error), intent func(T) (bool, string), run func(context.Context, Env, T, Decision) (any, error)) Parser {
	return ConfirmationParser(func(argv []string) (Invocation, error) {
		options, err := parse(argv)
		if err != nil {
			return Invocation{}, err
		}
		confirmed, plan := intent(options)
		return BindWrite(confirmed, plan, func(ctx context.Context, env Env, d Decision) (any, error) {
			return run(ctx, env, options, d)
		}), nil
	})
}

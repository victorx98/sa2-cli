package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"golang.org/x/term"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/platform/credential"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func (a App) result(data any, err error) int {
	if err != nil {
		return a.failure(err)
	}
	if a.human != nil {
		if _, err := io.WriteString(a.Out, a.human(data)); err != nil {
			return 1
		}
		return 0
	}
	if err := json.NewEncoder(a.Out).Encode(struct {
		Data any `json:"data"`
	}{Data: data}); err != nil {
		return 1
	}
	return 0
}

func (a App) failure(err error) int {
	problem := publicError(err)
	if a.human != nil {
		fmt.Fprintf(a.Out, "Error [%s] %s\n", problem.Code, strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, problem.Message))
		return problem.Exit
	}
	_ = json.NewEncoder(a.Out).Encode(struct {
		Error *clierr.Error `json:"error"`
	}{problem})
	return problem.Exit
}

func publicError(err error) *clierr.Error {
	if public, ok := clierr.Public(err); ok {
		return public
	}
	var server *api.BusinessError
	if errors.As(err, &server) {
		message := server.Message
		if message == "" {
			message = "SA2 rejected the request."
		}
		problem := clierr.New(server.Code, message, 1)
		problem.HTTPStatus = server.Status
		if len(server.Details) > 0 {
			problem.Details = map[string]any{"details": server.Details}
		}
		if len(server.RestrictedFields) > 0 {
			if problem.Details == nil {
				problem.Details = make(map[string]any)
			}
			problem.Details["restrictedFields"] = server.RestrictedFields
		}
		return problem
	}
	switch {
	case errors.Is(err, api.ErrInvalidOrigin):
		return clierr.New("INVALID_ARGUMENT", "Use an HTTPS origin or a loopback HTTP origin in --api-url, SA2_API_URL, or config.json.", 2)
	case errors.Is(err, api.ErrInvalidRequest):
		return clierr.New("INVALID_ARGUMENT", "SA2 rejected the supplied parameters.", 2)
	case errors.Is(err, credential.ErrLoginRequired):
		return clierr.New("LOGIN_REQUIRED", "Run sa2 login --feishu in a local terminal, or use sa2 login --email EMAIL to start a new session.", 3)
	case errors.Is(err, api.ErrRejected):
		return clierr.New("AUTH_REJECTED", "SA2 rejected authentication.", 3)
	case errors.Is(err, context.DeadlineExceeded):
		return clierr.New("AUTH_TIMEOUT", "Feishu authorization timed out. Run sa2 login --feishu to try again.", 1)
	case errors.Is(err, session.ErrUnavailable):
		var keychain *session.KeychainError
		if errors.As(err, &keychain) {
			return clierr.New("CREDENTIAL_STORE_UNAVAILABLE", keychain.Error()+". Unlock the login keychain and run sa2 login --feishu in a local terminal to authorize access.", 1)
		}
		return clierr.New("CREDENTIAL_STORE_UNAVAILABLE", "The operating system credential store could not complete the operation.", 1)
	case errors.Is(err, session.ErrUnsafeLock):
		return clierr.New("SESSION_STORAGE_ERROR", "Could not access the protected session lock.", 1)
	case errors.Is(err, session.ErrBusy):
		return clierr.New("SESSION_BUSY", "Another command is using the session. Wait for it to finish.", 1)
	case errors.Is(err, api.ErrInvalidResponse):
		return clierr.New("INVALID_API_RESPONSE", "SA2 returned an invalid response.", 1)
	case errors.Is(err, api.ErrUnavailable):
		return clierr.New("API_UNAVAILABLE", "The SA2 API could not complete the request.", 1)
	case errors.Is(err, context.Canceled):
		return clierr.New("CANCELLED", "The command was cancelled.", 130)
	case errors.Is(err, session.ErrPlanExists):
		return clierr.New("PLAN_FILE_EXISTS", "Choose a new --out path for this preview.", 2)
	case errors.Is(err, session.ErrPlanFile):
		return clierr.New("INVALID_PLAN_FILE", "Use a private plan for this account, origin and action.", 2)
	default:
		return clierr.New("INTERNAL_ERROR", "The command could not be completed.", 1)
	}
}

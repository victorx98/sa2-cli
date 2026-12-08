package files

import (
	"context"
	"errors"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

var Module = app.Module{Commands: []app.Command{
	{
		Path:     "files",
		Overview: "  files                                 Preview, upload and download files",
		Help:     filesHelp,
		Operations: map[string]app.Confirmation{
			"download":      app.Direct,
			"upload":        app.PlanConfirmation,
			"direct-upload": app.PlanConfirmation,
		},
		Parser: app.WithConfirmation(parseFiles, func(o fileOptions) (bool, string) {
			return o.confirm, o.plan
		}, run),
	},
}}

type client struct{ API api.Client }

func run(ctx context.Context, e app.Env, o fileOptions, decision app.Decision) (any, error) {
	data, err := (client{e.API}).runFiles(ctx, e.Origin, e.Identity.ID, e.Token, o, decision)
	if errors.Is(err, app.ErrStalePlan) {
		return nil, clierr.New("STALE_FILE_PLAN", "Preview the unchanged file again for this origin and account.", 2)
	}
	if errors.Is(err, api.ErrOutcomeUnknown) {
		return nil, clierr.New("UPLOAD_OUTCOME_UNKNOWN", "Check the destination before submitting again.", 1)
	}
	return data, err
}

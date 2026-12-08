package sessions

import (
	"context"

	"github.com/victorx98/sa2-cli/internal/app"
)

var Module = app.Module{Commands: []app.Command{
	{
		Path:     "sessions",
		Overview: "  sessions                              Find, preview, commit and track session bookings",
		Help:     Help,
		Operations: map[string]app.Confirmation{
			"find":            app.Direct,
			"options":         app.Direct,
			"slots":           app.Direct,
			"list":            app.Direct,
			"get":             app.Direct,
			"plan create":     app.Direct,
			"plan reschedule": app.Direct,
			"plan cancel":     app.Direct,
			"operation":       app.Direct,
			"wait":            app.Direct,
			"create":          app.PlanConfirmation,
			"reschedule":      app.PlanConfirmation,
			"cancel":          app.PlanConfirmation,
		},
		Parser: app.WithConfirmation(Parse, func(o Command) (bool, string) {
			return o.Confirmed, o.Values["plan"]
		}, run),
	},
}}

func run(ctx context.Context, e app.Env, o Command, decision app.Decision) (any, error) {
	c := Client{API: e.API, Origin: e.Origin, Actor: e.Identity.ID, Token: e.Token}
	if o.Name == o.Action {
		return decision.Apply(nil, func() (any, error) { return c.commit(ctx, o) })
	}
	return c.Run(ctx, o)
}

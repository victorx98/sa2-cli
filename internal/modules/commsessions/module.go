package commsessions

import (
	"context"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

var Module = app.Module{Commands: []app.Command{
	{
		Path:     "comm-sessions",
		Overview: "  comm-sessions                         Manage counselor communication sessions",
		Help:     CommHelp,
		Operations: map[string]app.Confirmation{
			"categories": app.Direct,
			"list":       app.Direct,
			"get":        app.Direct,
			"wait":       app.Direct,
			"create":     app.FlagConfirmation,
			"update":     app.FlagConfirmation,
			"cancel":     app.FlagConfirmation,
		},
		Parser: app.WithConfirmation(ParseComm, func(o Command) (bool, string) {
			return o.Action == "confirm", ""
		}, run),
	},
}}

func run(ctx context.Context, e app.Env, o Command, decision app.Decision) (any, error) {
	return (Client{API: e.API, Origin: e.Origin, Actor: e.Identity.ID, Token: e.Token}).RunComm(ctx, o, decision)
}

type Client struct {
	API           api.Client
	Origin, Actor string
	Token         []byte
}

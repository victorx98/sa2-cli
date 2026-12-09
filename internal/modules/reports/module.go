package reports

import (
	"context"

	"github.com/victorx98/sa2-cli/internal/app"
)

var Module = app.Module{Commands: []app.Command{
	{
		Path:     "reports",
		Overview: "  reports                               Read monthly reports and extract milestones",
		Help:     Help,
		Operations: map[string]app.Confirmation{
			"monthly get":              app.Direct,
			"monthly latest":           app.Direct,
			"monthly generate":         app.FlagConfirmation,
			"monthly edit":             app.FlagConfirmation,
			"monthly milestone schema": app.Direct,
			"monthly update":           app.FlagConfirmation,
			"monthly milestone update": app.FlagConfirmation,
			"monthly milestone create": app.FlagConfirmation,
		},
		Parser: app.ConfirmationParser(parseCommand),
	},
}}

func parseCommand(argv []string) (app.Invocation, error) {
	cmd, err := Parse(argv)
	if err != nil {
		return app.Invocation{}, err
	}
	if cmd.Action == "schema" {
		return app.Invocation{Access: app.Local, Run: func(context.Context, app.Env) (any, error) { return MilestoneSchema() }}, nil
	}
	if cmd.Action == "generate" || cmd.Action == "edit" {
		return app.BindWrite(cmd.Confirm, "", func(ctx context.Context, e app.Env, decision app.Decision) (any, error) {
			client := Client{API: e.API, Origin: e.Origin, Token: e.Token}
			if cmd.Action == "generate" {
				return client.generate(ctx, cmd, decision)
			}
			return client.edit(ctx, cmd, decision)
		}), nil
	}
	if cmd.Action == "update" || cmd.Action == "create" {
		return app.BindWrite(cmd.Confirm, "", func(ctx context.Context, e app.Env, decision app.Decision) (any, error) {
			client := Client{API: e.API, Origin: e.Origin, Token: e.Token}
			if cmd.Action == "create" {
				return client.create(ctx, cmd, decision)
			}
			return client.update(ctx, cmd, decision)
		}), nil
	}
	return app.Invocation{Run: func(ctx context.Context, e app.Env) (any, error) {
		return (Client{API: e.API, Origin: e.Origin, Token: e.Token}).Run(ctx, cmd)
	}}, nil
}

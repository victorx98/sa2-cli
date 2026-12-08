package mockinterviews

import (
	"context"
	"errors"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

var Module = app.Module{Commands: []app.Command{
	{
		Path:       "interviews",
		Overview:   "  interviews                            Create a mock interview",
		Help:       interviewsHelp,
		Operations: operations(),
		Parser: app.WithConfirmation(parseInterviews, func(o interviewOptions) (bool, string) {
			return o.confirm || o.op.confirm, ""
		}, run),
	},
}}

func operations() map[string]app.Confirmation {
	ops := map[string]app.Confirmation{
		"resumes":              app.Direct,
		"types":                app.Direct,
		"get":                  app.Direct,
		"questions":            app.Direct,
		"wait":                 app.Direct,
		"create":               app.FlagConfirmation,
		"ai-create":            app.FlagConfirmation,
		"regenerate-questions": app.FlagConfirmation,
		"reevaluate":           app.FlagConfirmation,
		"recording-evaluate":   app.FlagConfirmation,
	}
	for name, route := range interviewRoutes {
		ops["op "+name] = route.confirmation(name)
	}
	return ops
}

func (r interviewRoute) confirmation(name string) app.Confirmation {
	if r.method == "GET" || name == "types-preview-questions" || name == "types-preview-evaluation" {
		return app.Direct
	}
	return app.FlagConfirmation
}

type client struct{ API api.Client }

func run(ctx context.Context, e app.Env, o interviewOptions, decision app.Decision) (any, error) {
	a := client{e.API}
	var err error
	var data any
	switch o.action {
	case "resumes":
		data, err = a.listInterviewResumes(ctx, e.Origin, e.Token, e.Identity.ID, e.Identity.Roles, o)
	case "types":
		if !hasCounselorRole(e.Identity.Roles) && !hasRole(e.Identity.Roles, "admin") {
			err = errInterviewRole
		} else {
			data, err = a.listAIInterviewTypes(ctx, e.Origin, e.Token)
		}
	case "ai-create":
		if !hasCounselorRole(e.Identity.Roles) {
			err = errInterviewRole
		} else {
			data, err = a.createAIInterview(ctx, e.Origin, e.Token, o, decision)
		}
	case "get", "questions", "wait", "regenerate-questions", "reevaluate":
		data, err = a.runInterviewFollowup(ctx, e.Origin, e.Token, e.Identity.ID, e.Identity.Roles, o, decision)
	case "op", "recording-evaluate":
		data, err = a.runInterviewOperation(ctx, e.Origin, e.Token, e.Identity.ID, e.Identity.Roles, o, decision)
	default:
		data, err = a.createInterview(ctx, e.Origin, e.Token, e.Identity.ID, e.Identity.Roles, o, decision)
	}

	if errors.Is(err, api.ErrOutcomeUnknown) {
		return nil, clierr.New("UPLOAD_OUTCOME_UNKNOWN", "Check the destination before submitting again.", 1)
	}
	return data, err
}

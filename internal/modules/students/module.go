package students

import (
	"context"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/modules/students/records"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

var Module = app.Module{Commands: append([]app.Command{
	mentorAdminCommand,
	{
		Path:     "students",
		Overview: "  students                              Students: lists, profiles, service records, offers, Feishu groups",
		Help:     studentsHelp,
		Operations: map[string]app.Confirmation{
			"list": app.Direct,
		},
		Parser: app.SignedIn(parseStudentList, list),
	},
	{
		Path: "students mentors",
		Help: studentMentorsHelp,
		Operations: map[string]app.Confirmation{
			"list":      app.Direct,
			"recommend": app.Direct,
			"assign":    app.FlagConfirmation,
		},
		Parser: app.WithConfirmation(parseStudentMentors, func(o studentMentorOptions) (bool, string) {
			return o.confirm, ""
		}, mentors),
	},
}, records.Commands()...)}

type client struct{ API api.Client }

func list(ctx context.Context, e app.Env, o studentListOptions) (any, error) {
	return (client{e.API}).listStudents(ctx, e.Origin, e.Token, o)
}

func mentors(ctx context.Context, e app.Env, o studentMentorOptions, decision app.Decision) (any, error) {
	return (client{e.API}).studentMentors(ctx, e.Origin, e.Token, e.Credentials.Locks, o, decision)
}

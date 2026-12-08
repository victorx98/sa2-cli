package settings

import (
	"context"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

var Module = app.Module{Commands: []app.Command{
	{
		Path:     "service-types",
		Overview: "  service-types list [--all]           List service types using the signed-in session",
		Help:     serviceTypesHelp,
		Operations: map[string]app.Confirmation{
			"list": app.Direct,
		},
		Parser: app.SignedIn(parseServiceTypes, serviceTypes),
	},
	{
		Path:       "reference",
		Overview:   "  reference RESOURCE ACTION            Query or manage reference data",
		Help:       referenceHelp,
		Operations: referenceOperations(),
		Parser: app.WithConfirmation(parseReference, func(o referenceOptions) (bool, string) {
			return o.confirm, ""
		}, reference),
	},
}}

type client struct{ API api.Client }

func serviceTypes(ctx context.Context, e app.Env, all bool) (any, error) {
	return (client{e.API}).listServiceTypes(ctx, e.Origin, e.Token, all)
}

func reference(ctx context.Context, e app.Env, o referenceOptions, decision app.Decision) (any, error) {
	return (client{e.API}).runReference(ctx, e.Origin, e.Token, e.Identity.Roles, o, decision)
}

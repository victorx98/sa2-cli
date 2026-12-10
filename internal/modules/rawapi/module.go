package rawapi

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const help = `sa2 api METHOD /api/PATH [--params JSON] [--body-file PATH] [--confirm]

METHOD: GET, POST, PUT, PATCH or DELETE. --params is a JSON object of query
parameters. --body-file contains a JSON request body. GET requests run directly.
Other methods preview the request; --confirm sends it. The current SA2 session
and API origin are used. Only paths under /api/ on that origin are accepted.
`

type options struct {
	method, path string
	params       url.Values
	body         any
	confirm      bool
}

var Module = app.Module{Commands: []app.Command{{
	Path:       "api",
	Overview:   "  api METHOD /api/PATH                  Call an SA2 API using the signed-in session",
	Help:       help,
	Operations: map[string]app.Confirmation{"GET": app.Direct, "POST": app.FlagConfirmation, "PUT": app.FlagConfirmation, "PATCH": app.FlagConfirmation, "DELETE": app.FlagConfirmation},
	Parser:     app.WithConfirmation(parse, func(o options) (bool, string) { return o.confirm, "" }, run),
}}}

func parse(args []string) (options, error) {
	var o options
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return o, flag.ErrHelp
	}
	if len(args) < 2 {
		return o, clierr.Argument
	}
	o.method, o.path = args[0], args[1]
	switch o.method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return o, clierr.Argument
	}
	if !validPath(o.path) {
		return o, clierr.Argument
	}
	fs := flag.NewFlagSet("api", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var params, bodyFile string
	fs.StringVar(&params, "params", "", "")
	fs.StringVar(&bodyFile, "body-file", "", "")
	fs.BoolVar(&o.confirm, "confirm", false, "")
	if err := fs.Parse(args[2:]); err != nil || fs.NArg() != 0 {
		return o, clierr.Argument
	}
	if o.method == http.MethodGet && (o.confirm || bodyFile != "") {
		return o, clierr.Argument
	}
	if params != "" {
		var values map[string]json.RawMessage
		if json.Unmarshal([]byte(params), &values) != nil || values == nil {
			return o, clierr.Argument
		}
		o.params = url.Values{}
		for key, raw := range values {
			if key == "" {
				return o, clierr.Argument
			}
			var value any
			if json.Unmarshal(raw, &value) != nil {
				return o, clierr.Argument
			}
			switch v := value.(type) {
			case string, float64, bool:
				o.params.Set(key, scalar(v))
			case []any:
				if len(v) == 0 {
					return o, clierr.Argument
				}
				for _, item := range v {
					switch item.(type) {
					case string, float64, bool:
						o.params.Add(key, scalar(item))
					default:
						return o, clierr.Argument
					}
				}
			default:
				return o, clierr.Argument
			}
		}
	}
	if bodyFile != "" {
		raw, err := os.ReadFile(bodyFile)
		if err != nil {
			return o, clierr.New("INVALID_BODY_FILE", "Could not read the JSON body file.", 2)
		}
		if !json.Valid(raw) {
			return o, clierr.New("INVALID_BODY_FILE", "The body file must contain valid JSON.", 2)
		}
		o.body = json.RawMessage(raw)
	}
	return o, nil
}

func scalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

func validPath(path string) bool {
	if !strings.HasPrefix(path, "/api/") || strings.ContainsAny(path, "?#\\") || strings.Contains(path, "//") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "." || part == ".." || strings.Contains(strings.ToLower(part), "%2f") || strings.Contains(strings.ToLower(part), "%2e") {
			return false
		}
	}
	return true
}

func run(ctx context.Context, e app.Env, o options, d app.Decision) (any, error) {
	if o.method != http.MethodGet && !bool(d) {
		return map[string]any{"method": o.method, "path": o.path, "params": o.params, "body": o.body, "submitted": false}, nil
	}
	var result json.RawMessage
	err := e.API.Call(ctx, e.Origin, e.Token, api.Call{Method: o.method, Path: o.path, Query: o.params, Body: o.body}, &result)
	if err != nil {
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, clierr.New("OUTCOME_UNKNOWN", "The request may have been applied. Inspect server state before retrying.", 1)
		}
		return nil, err
	}
	return result, nil
}

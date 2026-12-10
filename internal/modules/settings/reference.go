package settings

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const referenceHelp = `sa2 [--api-url ORIGIN] reference RESOURCE list [--all] [--dict-type TYPE] [--search TEXT] [--page N] [--page-size N]
sa2 [--api-url ORIGIN] reference RESOURCE get --id ID
sa2 [--api-url ORIGIN] reference RESOURCE create --body-file PATH [--dict-type TYPE] [--confirm]
sa2 [--api-url ORIGIN] reference RESOURCE update --id ID --body-file PATH [--dict-type TYPE] [--confirm]
sa2 [--api-url ORIGIN] reference RESOURCE delete --id ID [--dict-type TYPE] [--confirm]

RESOURCE: colleges, majors, major-categories, schools, companies, industries,
          job-categories, job-titles, dictionaries, service-types.
Writes require Admin or SysSettingMgr; major-categories, dictionaries, and service-types require Admin.
Without --confirm, writes return a field change table and do not submit the request.
For the local API configured on port 8080, use --api-url http://localhost:8080.
`

var referenceSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var referenceDictType = regexp.MustCompile(`^[a-z0-9_]+$`)
var errReferenceOutcomeUnknown = clierr.New("REFERENCE_WRITE_OUTCOME_UNKNOWN", "Check the record before retrying; the write may have succeeded.", 1)

type referenceOptions struct {
	resource, action, id, dictType, bodyFile string
	search                                   string
	page, pageSize                           int
	all, confirm                             bool
}

func parseReference(args []string) (referenceOptions, error) {
	var o referenceOptions
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return o, flag.ErrHelp
	}
	if len(args) < 2 {
		return o, clierr.Argument
	}
	o.resource, o.action = args[0], args[1]
	if !slices.Contains(referenceResources, o.resource) {
		return o, clierr.Argument
	}
	f := flag.NewFlagSet("reference "+o.resource+" "+o.action, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.id, "id", "", "")
	f.StringVar(&o.dictType, "dict-type", "", "")
	f.StringVar(&o.bodyFile, "body-file", "", "")
	f.StringVar(&o.search, "search", "", "")
	f.IntVar(&o.page, "page", 0, "")
	f.IntVar(&o.pageSize, "page-size", 0, "")
	f.BoolVar(&o.all, "all", false, "")
	f.BoolVar(&o.confirm, "confirm", false, "")
	if err := f.Parse(args[2:]); err != nil || f.NArg() != 0 {
		return o, clierr.Argument
	}
	if o.id != "" && !referenceSegment.MatchString(o.id) {
		return o, clierr.Argument
	}
	if o.resource == "dictionaries" {
		if !referenceDictType.MatchString(o.dictType) || o.dictType == "service-types" {
			return o, clierr.Argument
		}
	} else if o.dictType != "" {
		return o, clierr.Argument
	}
	if o.all && (o.action != "list" || (o.resource != "dictionaries" && o.resource != "service-types")) {
		return o, clierr.Argument
	}
	if o.page < 0 || o.pageSize < 0 || o.pageSize > 100 || len(o.search) > 100 ||
		(o.action != "list" && (o.search != "" || o.page != 0 || o.pageSize != 0)) {
		return o, clierr.Argument
	}
	if (o.resource == "dictionaries" || o.resource == "service-types" || o.resource == "major-categories") &&
		(o.search != "" || o.page != 0 || o.pageSize != 0) {
		return o, clierr.Argument
	}
	if o.resource == "schools" && (o.page != 0 || o.pageSize != 0) {
		return o, clierr.Argument
	}
	if o.confirm && (o.action == "list" || o.action == "get") {
		return o, clierr.Argument
	}
	switch o.action {
	case "list":
		if o.id != "" || o.bodyFile != "" {
			return o, clierr.Argument
		}
	case "get":
		if o.id == "" || o.bodyFile != "" || !supportsGet(o.resource) {
			return o, clierr.Argument
		}
	case "create":
		if o.id != "" || o.bodyFile == "" {
			return o, clierr.Argument
		}
	case "update":
		if o.id == "" || o.bodyFile == "" {
			return o, clierr.Argument
		}
	case "delete":
		if o.id == "" || o.bodyFile != "" {
			return o, clierr.Argument
		}
	default:
		return o, clierr.Argument
	}
	return o, nil
}

var referenceResources = []string{"colleges", "majors", "major-categories", "schools", "companies", "industries", "job-categories", "job-titles", "dictionaries", "service-types"}

func supportsGet(resource string) bool { return resource != "industries" }

func referenceOperations() map[string]app.Confirmation {
	ops := make(map[string]app.Confirmation)
	for _, resource := range referenceResources {
		ops[resource+" list"] = app.Direct
		if supportsGet(resource) {
			ops[resource+" get"] = app.Direct
		}
		for _, action := range []string{"create", "update", "delete"} {
			ops[resource+" "+action] = app.FlagConfirmation
		}
	}
	return ops
}

func (o referenceOptions) route() (string, string) {
	base := "/api/reference/" + o.resource
	if o.resource == "dictionaries" {
		base = "/api/dictionaries/" + o.dictType
		if o.action != "list" || o.all {
			base += "/items"
		}
	}
	if o.resource == "service-types" {
		base = "/api/dictionaries/service-types"
		if o.action == "list" && o.all {
			base += "/all"
		}
	}
	if o.id != "" {
		base += "/" + o.id
	}
	switch o.action {
	case "list", "get":
		return http.MethodGet, base
	case "create":
		return http.MethodPost, base
	case "update":
		if o.resource == "companies" {
			return http.MethodPut, base
		}
		return http.MethodPatch, base
	default:
		return http.MethodDelete, base
	}
}

func readReferenceBody(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, clierr.Argument
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 64*1024+1))
	if err != nil || len(raw) > 64*1024 {
		return nil, clierr.Argument
	}
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil || len(body) == 0 {
		return nil, clierr.Argument
	}
	return body, nil
}

func (a client) runReference(ctx context.Context, origin string, token []byte, roles []string, o referenceOptions, decision app.Decision) (any, error) {
	method, path := o.route()
	var query url.Values
	if o.action == "list" {
		query = url.Values{}
		if o.search != "" {
			key := "search"
			if o.resource == "schools" || o.resource == "majors" {
				key = "text"
			}
			query.Set(key, strings.TrimSpace(o.search))
		}
		if o.page > 0 {
			query.Set("page", strconv.Itoa(o.page))
		}
		if o.pageSize > 0 {
			query.Set("pageSize", strconv.Itoa(o.pageSize))
		}
	}
	var body map[string]any
	if o.bodyFile != "" {
		var err error
		body, err = readReferenceBody(o.bodyFile)
		if err != nil {
			return nil, err
		}
	}
	if method != http.MethodGet {
		allowed := false
		adminOnly := o.resource == "major-categories" || o.resource == "dictionaries" || o.resource == "service-types"
		for _, role := range roles {
			if strings.EqualFold(role, "Admin") || (!adminOnly && strings.EqualFold(role, "SysSettingMgr")) {
				allowed = true
			}
		}
		if !allowed {
			return nil, &api.BusinessError{Status: http.StatusForbidden, Code: "FORBIDDEN"}
		}
		if !decision {
			return a.referencePreview(ctx, origin, token, o, method, path, body)
		}
		return decision.Apply(nil, func() (any, error) {
			var input any
			if body != nil {
				input = body
			}
			return a.callReference(ctx, origin, token, method, path, query, input)
		})
	}
	return a.callReference(ctx, origin, token, method, path, query, nil)
}

func (a client) callReference(ctx context.Context, origin string, token []byte, method, path string, query url.Values, input any) (any, error) {
	var data json.RawMessage
	if err := a.API.Call(ctx, origin, token, api.Call{Method: method, Path: path, Query: query, Body: input}, &data); err != nil {
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, errReferenceOutcomeUnknown
		}
		return nil, err
	}
	if len(data) == 0 || string(data) == "null" {
		return nil, api.ErrInvalidResponse
	}
	return data, nil
}

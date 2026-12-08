package cli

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
	"strconv"
	"strings"

	"github.com/victorx98/sa2-cli/internal/api"
)

const referenceHelp = `sa2 [--api-url ORIGIN] reference RESOURCE list [--all] [--dict-type TYPE] [--search TEXT] [--page N] [--page-size N]
sa2 [--api-url ORIGIN] reference RESOURCE get --id ID
sa2 [--api-url ORIGIN] reference RESOURCE create --body-file PATH [--dict-type TYPE] [--confirm]
sa2 [--api-url ORIGIN] reference RESOURCE update --id ID --body-file PATH [--dict-type TYPE] [--confirm]
sa2 [--api-url ORIGIN] reference RESOURCE delete --id ID [--dict-type TYPE] [--confirm]

RESOURCE: colleges, majors, major-categories, schools, companies, industries,
          job-categories, job-titles, dictionaries, service-types.
Writes require Admin or SysSettingMgr. Without --confirm, writes only preview the request.
For the local API configured on port 8080, use --api-url http://localhost:8080.
`

var referenceSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var referenceDictType = regexp.MustCompile(`^[a-z0-9_]+$`)
var errReferenceOutcomeUnknown = errors.New("reference write outcome unknown")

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
		return o, errArgument
	}
	o.resource, o.action = args[0], args[1]
	if !referenceResource(o.resource) {
		return o, errArgument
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
		return o, errArgument
	}
	if o.id != "" && !referenceSegment.MatchString(o.id) {
		return o, errArgument
	}
	if o.resource == "dictionaries" {
		if !referenceDictType.MatchString(o.dictType) || o.dictType == "service-types" {
			return o, errArgument
		}
	} else if o.dictType != "" {
		return o, errArgument
	}
	if o.all && (o.action != "list" || (o.resource != "dictionaries" && o.resource != "service-types")) {
		return o, errArgument
	}
	if o.page < 0 || o.pageSize < 0 || o.pageSize > 100 || len(o.search) > 100 ||
		(o.action != "list" && (o.search != "" || o.page != 0 || o.pageSize != 0)) {
		return o, errArgument
	}
	if (o.resource == "dictionaries" || o.resource == "service-types" || o.resource == "major-categories") &&
		(o.search != "" || o.page != 0 || o.pageSize != 0) {
		return o, errArgument
	}
	if o.resource == "schools" && (o.page != 0 || o.pageSize != 0) {
		return o, errArgument
	}
	if o.confirm && (o.action == "list" || o.action == "get") {
		return o, errArgument
	}
	switch o.action {
	case "list":
		if o.id != "" || o.bodyFile != "" {
			return o, errArgument
		}
	case "get":
		if o.id == "" || o.bodyFile != "" || o.resource == "industries" || o.resource == "dictionaries" {
			return o, errArgument
		}
	case "create":
		if o.id != "" || o.bodyFile == "" {
			return o, errArgument
		}
	case "update":
		if o.id == "" || o.bodyFile == "" {
			return o, errArgument
		}
	case "delete":
		if o.id == "" || o.bodyFile != "" {
			return o, errArgument
		}
	default:
		return o, errArgument
	}
	return o, nil
}

func referenceResource(name string) bool {
	switch name {
	case "colleges", "majors", "major-categories", "schools", "companies", "industries", "job-categories", "job-titles", "dictionaries", "service-types":
		return true
	}
	return false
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
		return nil, errArgument
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 64*1024+1))
	if err != nil || len(raw) > 64*1024 {
		return nil, errArgument
	}
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil || len(body) == 0 {
		return nil, errArgument
	}
	return body, nil
}

func (a App) runReference(ctx context.Context, origin string, token []byte, roles []string, o referenceOptions) (any, error) {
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
		for _, role := range roles {
			if strings.EqualFold(role, "Admin") || strings.EqualFold(role, "SysSettingMgr") {
				allowed = true
			}
		}
		if !allowed {
			return nil, &api.BusinessError{Status: http.StatusForbidden, Code: "FORBIDDEN"}
		}
		if !o.confirm {
			return map[string]any{"preview": true, "method": method, "path": path, "body": body}, nil
		}
	}
	var data json.RawMessage
	var input any
	if method != http.MethodGet {
		input = body
	}
	if err := a.API.Business(ctx, origin, token, method, path, query, input, nil, &data); err != nil {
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

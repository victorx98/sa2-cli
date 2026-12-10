package talents

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const Help = `sa2 talents list [--keyword TEXT] [--status STATUS] [--page N] [--page-size N]
sa2 talents get --id ID
sa2 talents create --data FILE (--out FILE | --plan FILE --confirm)
sa2 talents basic|assessment|cooperation|status|contacts --id ID --data FILE (--out FILE | --plan FILE --confirm)
sa2 talents education-add|work-add|highlight-add|relative-add|preference-add --id ID --data FILE (--out FILE | --plan FILE --confirm)
sa2 talents education-update|work-update|highlight-update|relative-update|preference-update --id ID --item-id ID --data FILE (--out FILE | --plan FILE --confirm)
sa2 talents education-delete|work-delete|highlight-delete|relative-delete|preference-delete --id ID --item-id ID (--out FILE | --plan FILE --confirm)
sa2 talents work-delete-by-id --id ID --item-id ID --out FILE | --plan FILE --confirm
sa2 talents linkedin-preview --id ID --data FILE
sa2 talents linkedin-draft-preview --data FILE
sa2 talents colleges|majors [--text TEXT] [--lookup-id ID]
sa2 talents industries|job-categories|job-titles [--text TEXT] [--lookup-id ID] [--page N] [--page-size N]
sa2 talents major-create|industry-create --data FILE (--out FILE | --plan FILE --confirm)
sa2 talents industry-update --id ID --data FILE (--out FILE | --plan FILE --confirm)
sa2 talents industry-delete --id ID (--out FILE | --plan FILE --confirm)

Mutations require --out FILE to create a private preview plan. Submit with the same action and IDs, --plan FILE, and --confirm. JSON files follow the API request DTOs.
`

type options struct {
	action, id, itemID, lookupID, data, keyword, status, text, out, plan string
	page, pageSize                                                       int
	confirm                                                              bool
}
type spec struct {
	method, path                  string
	mainID, itemID, body, preview bool
}

var specs = map[string]spec{
	"list": {"GET", "", false, false, false, false}, "get": {"GET", "/:id", true, false, false, false}, "create": {"POST", "", false, false, true, false},
	"basic": {"PATCH", "/:id/basic", true, false, true, false}, "assessment": {"PATCH", "/:id/assessment", true, false, true, false}, "cooperation": {"PATCH", "/:id/cooperation", true, false, true, false}, "status": {"PATCH", "/:id/status", true, false, true, false}, "contacts": {"PATCH", "/:id/contact-records", true, false, true, false},
	"education-add": {"POST", "/:id/educations", true, false, true, false}, "education-update": {"PATCH", "/:id/educations/:item", true, true, true, false}, "education-delete": {"DELETE", "/:id/educations/:item", true, true, false, false},
	"work-add": {"POST", "/:id/work-experiences", true, false, true, false}, "work-update": {"PATCH", "/:id/work-experiences/:item", true, true, true, false}, "work-delete": {"DELETE", "/:id/work-experiences/:item", true, true, false, false},
	"work-delete-by-id": {"DELETE", "/work-experiences/:item", true, true, false, false},
	"highlight-add":     {"POST", "/:id/highlights", true, false, true, false}, "highlight-update": {"PATCH", "/:id/highlights/:item", true, true, true, false}, "highlight-delete": {"DELETE", "/:id/highlights/:item", true, true, false, false},
	"relative-add": {"POST", "/:id/relatives", true, false, true, false}, "relative-update": {"PATCH", "/:id/relatives/:item", true, true, true, false}, "relative-delete": {"DELETE", "/:id/relatives/:item", true, true, false, false},
	"preference-add": {"POST", "/:id/collaboration-preferences", true, false, true, false}, "preference-update": {"PATCH", "/:id/collaboration-preferences/:item", true, true, true, false}, "preference-delete": {"DELETE", "/:id/collaboration-preferences/:item", true, true, false, false},
	"linkedin-preview": {"POST", "/:id/linkedin-enrichment/preview", true, false, true, true}, "linkedin-draft-preview": {"POST", "/linkedin-enrichment/preview", false, false, true, true},
	"colleges": {"GET", "/colleges", false, false, false, false}, "majors": {"GET", "/majors", false, false, false, false}, "major-create": {"POST", "/majors", false, false, true, false},
	"industries": {"GET", "/work/industries", false, false, false, false}, "industry-create": {"POST", "/work/industries", false, false, true, false}, "industry-update": {"PATCH", "/work/industries/:id", true, false, true, false}, "industry-delete": {"DELETE", "/work/industries/:id", true, false, false, false},
	"job-categories": {"GET", "/work/job-categories", false, false, false, false}, "job-titles": {"GET", "/work/job-titles", false, false, false, false},
}

func parse(argv []string) (options, error) {
	var o options
	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		return o, flag.ErrHelp
	}
	o.action = argv[0]
	s, ok := specs[o.action]
	if !ok {
		return o, clierr.Argument
	}
	f := flag.NewFlagSet("talents "+o.action, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.id, "id", "", "")
	f.StringVar(&o.itemID, "item-id", "", "")
	f.StringVar(&o.lookupID, "lookup-id", "", "")
	f.StringVar(&o.data, "data", "", "")
	f.StringVar(&o.out, "out", "", "")
	f.StringVar(&o.plan, "plan", "", "")
	f.StringVar(&o.keyword, "keyword", "", "")
	f.StringVar(&o.status, "status", "", "")
	f.StringVar(&o.text, "text", "", "")
	f.IntVar(&o.page, "page", 1, "")
	f.IntVar(&o.pageSize, "page-size", 20, "")
	f.BoolVar(&o.confirm, "confirm", false, "")
	if err := f.Parse(argv[1:]); err != nil {
		return o, err
	}
	if f.NArg() != 0 || s.mainID && !cliargs.UUID(o.id) || s.itemID && !cliargs.UUID(o.itemID) || o.lookupID != "" && !cliargs.UUID(o.lookupID) || o.page < 1 || o.pageSize < 1 || o.pageSize > 999 {
		return o, clierr.Argument
	}
	if (s.method == "GET" || s.preview) && (o.confirm || o.plan != "" || o.out != "") {
		return o, clierr.Argument
	}
	if s.method != "GET" && !s.preview {
		if o.confirm != (o.plan != "") || (!o.confirm && o.out == "") || (o.confirm && (o.out != "" || o.data != "")) {
			return o, clierr.Argument
		}
	}
	if s.body && !o.confirm {
		if o.data == "" {
			return o, clierr.Argument
		}
		b, err := os.ReadFile(o.data)
		if err != nil {
			return o, err
		}
		var v map[string]any
		if json.Unmarshal(b, &v) != nil || len(v) == 0 {
			return o, clierr.Argument
		}
	}
	return o, nil
}
func run(ctx context.Context, e app.Env, o options, d app.Decision) (any, error) {
	if o.action == "get" || specs[o.action].preview || (specs[o.action].method != "GET" && !specs[o.action].preview) {
		client := *e.API.HTTP
		client.Timeout = 45 * time.Second
		e.API.HTTP = &client
	}
	s := specs[o.action]
	path := "/api/talents" + s.path
	if s.mainID {
		path = replace(path, ":id", o.id)
	}
	if s.itemID {
		path = replace(path, ":item", o.itemID)
	}
	q := url.Values{}
	if o.action == "list" {
		q.Set("page", strconv.Itoa(o.page))
		q.Set("pageSize", strconv.Itoa(o.pageSize))
		if o.keyword != "" {
			q.Set("keyword", o.keyword)
		}
		if o.status != "" {
			q.Set("status", o.status)
		}
	}
	switch o.action {
	case "colleges", "majors":
		if o.text != "" {
			q.Set("text", o.text)
		}
		if o.lookupID != "" {
			q.Set("id", o.lookupID)
		}
	case "industries", "job-categories", "job-titles":
		if o.text != "" {
			q.Set("text", o.text)
		}
		if o.lookupID != "" {
			q.Set("id", o.lookupID)
		}
		q.Set("page", strconv.Itoa(o.page))
		q.Set("pageSize", strconv.Itoa(o.pageSize))
	}
	var body any
	if s.body && !o.confirm {
		b, err := os.ReadFile(o.data)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &body); err != nil {
			return nil, clierr.Argument
		}
	}
	if s.method != "GET" && !s.preview {
		return runWrite(ctx, e, o, s, path, body, bool(d))
	}
	var result any
	var output any = &result

	err := e.API.Call(ctx, e.Origin, e.Token, api.Call{Method: s.method, Path: path, Query: q, Body: body, Safety: previewSafety(s)}, output)
	if err != nil {
		return nil, err
	}
	if s.method == "GET" || s.preview {
		return result, nil
	}
	return map[string]any{"submitted": true, "result": result}, nil
}
func previewSafety(s spec) api.Safety {
	if s.preview {
		return api.ReadOnly
	}
	return api.ByMethod
}
func replace(s, old, new string) string {
	for i := 0; i < len(s); i++ {
		if len(s)-i >= len(old) && s[i:i+len(old)] == old {
			return s[:i] + new + s[i+len(old):]
		}
	}
	return s
}
func operations() map[string]app.Confirmation {
	m := map[string]app.Confirmation{}
	for k, v := range specs {
		if v.method == "GET" || v.preview {
			m[k] = app.Direct
		} else {
			m[k] = app.PlanConfirmation
		}
	}
	return m
}

var Module = app.Module{Commands: []app.Command{{Path: "talents", Overview: "  talents                               Manage external talent records", Help: Help, Operations: operations(), Parser: app.WithConfirmation(parse, func(o options) (bool, string) { return o.confirm, o.plan }, run)}}}

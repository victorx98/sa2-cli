// Package email exposes the counselor mailbox using the authenticated SA2 API.
package email

import (
	"context"
	"flag"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"io"
	"slices"
	"strconv"
	"strings"
)

type route struct{ method, path, flags string }

const view = " view-mode"
const dates = " date-from date-to"
const page = " page page-size sort-by sort-order"
const sent = " student-id account-id" + view + dates + page

var routes = map[string]route{
	"students":             {"GET", "accounts/student-filter-options", "search tab" + view + dates},
	"accounts":             {"GET", "accounts/from-options", "search limit" + view},
	"accounts get":         {"GET", "accounts/by-id/:id", "!id" + view},
	"counts":               {"GET", "emails/tab-counts", "account-id" + view + dates},
	"inbox list":           {"GET", "emails", "student-id account-id company-name position-title email-type is-read analysis-status keyword sender category-id tab" + view + dates + page},
	"inbox get":            {"GET", "emails/:id", "!id include-html" + view},
	"inbox thread":         {"GET", "emails/:id/thread", "!id" + view},
	"attachments list":     {"GET", "emails/:id/attachments", "!id" + view},
	"attachments download": {"GET", "emails/:id/attachments/:attachment-id/download", "!id !attachment-id !out" + view},
	"categories list":      {"GET", "categories", "!student-id" + dates},
	"inbox set-read":       {"PUT", "operations/emails/:id/read", "!id !value"},
	"inbox set-flag":       {"PUT", "operations/emails/:id/flag", "!id !value"},
	"inbox categorize":     {"POST", "categories/emails/batch/category", "id ids !category-id"},
	"inbox delete":         {"PLAN", "", "id ids"},
	"inbox link":           {"POST", "emails/:id/application-link", "!id !application-id"},
	"inbox unlink":         {"DELETE", "emails/:id/application-link", "!id"},
	"sync start":           {"POST", "sync/:student-id", "!student-id scope"},
	"sync get":             {"GET", "sync/jobs/:id", "!id"},
	"sync latest":          {"GET", "sync/students/:student-id/latest", "!student-id"},
	"sync wait":            {"GET", "sync/jobs/:id", "!id"},
	"analysis run":         {"POST", "emails/:id/analyze", "!id" + view},
	"analysis get":         {"GET", "emails/:id", "!id" + view},
	"analysis wait":        {"GET", "emails/:id", "!id" + view},
	"drafts list":          {"GET", "sent-records", sent},
	"drafts get":           {"GET", "sent-records/:id", "!id include-html"},
	"drafts save":          {"PLAN", "", "!input"},
	"drafts update":        {"PLAN", "", "!id !input"},
	"drafts send":          {"PLAN", "", "!id"},
	"reply-context":        {"GET", "emails/:id/reply-context", "!id include-html"},
	"compose":              {"PLAN", "", "!input"},
	"reply":                {"PLAN", "", "!id !input"},
	"sent list":            {"GET", "sent-records", "status" + sent},
	"sent get":             {"GET", "sent-records/:id", "!id include-html"},
	"sent thread":          {"GET", "sent-records/:id/thread", "!id" + view},
	"schedule update":      {"PLAN", "", "!id !scheduled-send-at"},
	"schedule cancel":      {"PLAN", "", "!id"},
	"schedule send-now":    {"PLAN", "", "!id"},
	"delivery reconcile":   {"POST", "sent-records/:id/delivery/reconcile", "!id"},
	"delivery retry":       {"PLAN", "", "!id !acknowledge-duplicate-risk"},
	"operations get":       {"GET", "operations/:request-id", "!request-id"},
	"schema":               {"LOCAL", "", "!operation"},
}
var Module = build()

func build() app.Module {
	c := app.Command{Path: "email", Overview: "  email                                 Manage proxy mail, drafts and delivery", Operations: map[string]app.Confirmation{}, Parser: app.ConfirmationParser(parse)}
	var lines []string
	for name, r := range routes {
		line := "sa2 email " + name
		for _, f := range strings.Fields(r.flags) {
			v := "--" + strings.TrimPrefix(f, "!") + " VALUE"
			if f == "include-html" {
				v = "--include-html"
			}
			if !strings.HasPrefix(f, "!") {
				v = "[" + v + "]"
			}
			line += " " + v
		}
		switch r.method {
		case "PLAN":
			c.Operations[name] = app.PlanConfirmation
			line += " --out FILE | --plan FILE --confirm"
		case "GET", "LOCAL":
			c.Operations[name] = app.Direct
		default:
			c.Operations[name] = app.FlagConfirmation
			line += " [--confirm]"
		}
		lines = append(lines, line)
	}
	slices.Sort(lines)
	c.Help = strings.Join(lines, "\n") + "\nFor sent list and drafts list, use either --student-id or --account-id. Use --id or --ids (comma separated) for batch actions. Use category-id null to clear. Input is JSON from FILE or -.\n"
	return app.Module{Commands: []app.Command{c}}
}

type options struct {
	name string
	r    route
	v    map[string]string
	ids  []string
}

func parse(argv []string) (app.Invocation, error) {
	bad := app.Invocation{}
	i := 0
	for i < len(argv) && !strings.HasPrefix(argv[i], "-") {
		i++
	}
	name := strings.Join(argv[:i], " ")
	r, ok := routes[name]
	if !ok {
		return bad, clierr.Argument
	}
	o := options{name, r, map[string]string{}, nil}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fields := strings.Fields(r.flags)
	if r.method == "PLAN" {
		fields = append(fields, "plan", "out")
	}
	if r.method != "GET" && r.method != "LOCAL" {
		fs.Bool("confirm", false, "")
	}
	for _, k := range fields {
		if k == "include-html" {
			fs.Bool(k, false, "")
		} else {
			fs.String(strings.TrimPrefix(k, "!"), "", "")
		}
	}
	if fs.Parse(argv[i:]) != nil || fs.NArg() != 0 {
		return bad, clierr.Argument
	}
	v := o.v
	fs.Visit(func(f *flag.Flag) { v[f.Name] = f.Value.String() })
	if (name == "sent list" || name == "drafts list") && v["student-id"] != "" && v["account-id"] != "" {
		return bad, clierr.New("INVALID_ARGUMENT", "Choose either --student-id or --account-id for sent records and drafts.", 2)
	}
	if v["plan"] != "" {
		if len(v) != 2 || v["confirm"] != "true" {
			return bad, clierr.Argument
		}
	} else {
		if r.method == "PLAN" && (v["out"] == "" || v["confirm"] != "") {
			return bad, clierr.Argument
		}
		for _, k := range fields {
			if strings.HasPrefix(k, "!") && v[k[1:]] == "" {
				return bad, clierr.Argument
			}
		}
		if strings.Contains(r.flags, "ids") {
			if (v["ids"] == "") == (v["id"] == "") {
				return bad, clierr.Argument
			}
			o.ids = strings.Split(v["ids"]+v["id"], ",")
			if len(o.ids) > 100 {
				return bad, clierr.Argument
			}
			seen := map[string]bool{}
			for _, id := range o.ids {
				if !args.UUID(id) || seen[id] {
					return bad, clierr.Argument
				}
				seen[id] = true
			}
		}
		for k, x := range v {
			if x == "" {
				return bad, clierr.Argument
			}
			if (k == "id" || strings.HasSuffix(k, "-id")) && !(k == "category-id" && x == "null") && !args.UUID(x) {
				return bad, clierr.Argument
			}
			switch k {
			case "value", "is-read":
				if x != "true" && x != "false" {
					return bad, clierr.Argument
				}
			case "page", "limit", "page-size":
				if n, e := strconv.Atoi(x); e != nil || n < 1 {
					return bad, clierr.Argument
				}
			case "view-mode":
				if x != "my_students" && x != "all_students" {
					return bad, clierr.Argument
				}
			case "scope":
				if !slices.Contains([]string{"all", "sent", "inbox"}, x) {
					return bad, clierr.Argument
				}
			case "acknowledge-duplicate-risk":
				if x != "true" {
					return bad, clierr.Argument
				}
			}
		}
	}
	if name == "schema" {
		return app.Invocation{Access: app.Local, Run: func(context.Context, app.Env) (any, error) {
			r, ok := routes[v["operation"]]
			if !ok {
				return nil, clierr.Argument
			}
			return object{"operation": v["operation"], "flags": r.flags, "input": inputFields(v["operation"]), "required": requiredInput(v["operation"])}, nil
		}}, nil
	}
	return app.BindWrite(v["confirm"] == "true", v["plan"], o.run), nil
}

// Package contracts provides staff commands for contracts, entitlements, and products.
package contracts

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

var Module = app.Module{Commands: []app.Command{
	{
		Path: "contracts", Overview: "  contracts                             Read and maintain student contracts",
		Help: `sa2 contracts list --student-id ID
sa2 contracts get --student-id ID --contract-id ID
sa2 contracts schema
sa2 contracts update --student-id ID --contract-id ID --input FILE --out FILE
sa2 contracts team replace --student-id ID --contract-id ID --role ROLE (--user-ids ID[,ID...] | --clear) --out FILE

Confirm a write by using the same command with --confirm --plan FILE.
`,
		Operations: map[string]app.Confirmation{
			"list": app.Direct, "get": app.Direct, "schema": app.Direct,
			"update": app.PlanConfirmation, "team replace": app.PlanConfirmation,
		},
		Parser: app.ConfirmationParser(parse("contracts")),
	},
	{
		Path: "entitlements", Overview: "  entitlements                          Read balances and ledgers or set contract totals",
		Help: `sa2 entitlements balance --student-id ID [--contract-id ID] [--service-type CODE] [--category session|document|placement]
sa2 entitlements ledger --student-id ID [--service-type CODE] [--type TYPE] [--start-date RFC3339] [--end-date RFC3339] [--page N] [--page-size N]
sa2 entitlements set-total --student-id ID --contract-id ID --service-type CODE --total QUANTITY --out FILE

Ledger types: initial, consumption, refund, adjustment.
Confirm with sa2 entitlements set-total --confirm --plan FILE.
`,
		Operations: map[string]app.Confirmation{
			"balance": app.Direct, "ledger": app.Direct, "set-total": app.PlanConfirmation,
		},
		Parser: app.ConfirmationParser(parse("entitlements")),
	},
	{
		Path: "products", Overview: "  products                              Browse products and administer SOPs",
		Help: `sa2 products list [--keyword TEXT] [--status STATUS] [--page N] [--page-size N]
sa2 products get --product-id ID
sa2 products sop-mappings list [--keyword TEXT] [--status STATUS] [--sop-template-id ID] [--sop-pending=true|false] [--page N] [--page-size N]
sa2 products sop-mappings set --product-id ID --sop-template-id ID --out FILE
sa2 products sop-templates list
sa2 products sop-templates create --code CODE --name NAME [--monthly-report-required=true|false] --out FILE
sa2 products sop-templates update --sop-template-id ID [--name NAME] [--monthly-report-required=true|false] --out FILE
sa2 products sop-templates set-active --sop-template-id ID --active=true|false --out FILE

SOP commands require an administrator. Confirm a write by using the same command with --confirm --plan FILE.
`,
		Operations: map[string]app.Confirmation{
			"list": app.Direct, "get": app.Direct, "sop-mappings list": app.Direct,
			"sop-mappings set": app.PlanConfirmation, "sop-templates list": app.Direct,
			"sop-templates create": app.PlanConfirmation, "sop-templates update": app.PlanConfirmation,
			"sop-templates set-active": app.PlanConfirmation,
		},
		Parser: app.ConfirmationParser(parse("products")),
	},
}}

type options struct {
	action, input, out, plan string
	confirm, clear           bool
	target                   target
	quantity, users          string
	name, code, active       string
	monthly                  string
	query                    url.Values
}

func parse(group string) func([]string) (app.Invocation, error) {
	return func(argv []string) (app.Invocation, error) {
		o, err := parseOptions(group, argv)
		if err != nil {
			return app.Invocation{}, err
		}
		if o.action == "contracts schema" {
			return app.Invocation{Access: app.Local, Run: readSchema}, nil
		}
		if o.out != "" || o.confirm {
			return app.BindWrite(o.confirm, o.plan, func(ctx context.Context, e app.Env, decision app.Decision) (any, error) {
				c, err := authorized(e, o.action)
				if err != nil {
					return nil, err
				}
				return c.write(ctx, o, decision)
			}), nil
		}
		return app.Invocation{Run: func(ctx context.Context, e app.Env) (any, error) {
			c, err := authorized(e, o.action)
			if err != nil {
				return nil, err
			}
			return c.read(ctx, o)
		}}, nil
	}
}

func parseOptions(group string, argv []string) (options, error) {
	var o options
	if len(argv) == 0 {
		return o, clierr.Argument
	}
	action := argv[0]
	argv = argv[1:]
	switch action {
	case "team", "sop-mappings", "sop-templates":
		if len(argv) == 0 {
			return o, clierr.Argument
		}
		action += " " + argv[0]
		argv = argv[1:]
	}
	o.action = group + " " + action
	o.query = make(url.Values)
	flags := flag.NewFlagSet(o.action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	var category, ledgerType, start, end, keyword, status, pending string
	var page, size int
	var student, contract, product, template, service, role, paginate, write bool
	switch o.action {
	case "contracts list":
		student = true
	case "contracts get":
		student, contract = true, true
	case "contracts schema", "products sop-templates list":
	case "contracts update":
		student, contract, write = true, true, true
		flags.StringVar(&o.input, "input", "", "")
	case "contracts team replace":
		student, contract, role, write = true, true, true, true
		flags.StringVar(&o.users, "user-ids", "", "")
		flags.BoolVar(&o.clear, "clear", false, "")
	case "entitlements balance":
		student, service = true, true
		flags.StringVar(&o.target.ContractID, "contract-id", "", "")
		flags.StringVar(&category, "category", "", "")
	case "entitlements ledger":
		student, service, paginate = true, true, true
		flags.StringVar(&ledgerType, "type", "", "")
		flags.StringVar(&start, "start-date", "", "")
		flags.StringVar(&end, "end-date", "", "")
	case "entitlements set-total":
		student, contract, service, write = true, true, true, true
		flags.StringVar(&o.quantity, "total", "", "")
	case "products list", "products sop-mappings list":
		paginate = true
		flags.StringVar(&keyword, "keyword", "", "")
		flags.StringVar(&status, "status", "", "")
		if o.action == "products sop-mappings list" {
			flags.StringVar(&o.target.TemplateID, "sop-template-id", "", "")
			flags.StringVar(&pending, "sop-pending", "", "")
		}
	case "products get":
		product = true
	case "products sop-mappings set":
		product, template, write = true, true, true
	case "products sop-templates create", "products sop-templates update":
		template, write = action == "sop-templates update", true
		flags.StringVar(&o.name, "name", "", "")
		flags.StringVar(&o.monthly, "monthly-report-required", "", "")
		if !template {
			flags.StringVar(&o.code, "code", "", "")
		}
	case "products sop-templates set-active":
		template, write = true, true
		flags.StringVar(&o.active, "active", "", "")
	default:
		return o, clierr.Argument
	}
	for _, identifier := range []struct {
		enabled bool
		flag    string
		value   *string
	}{
		{student, "student-id", &o.target.StudentID}, {contract, "contract-id", &o.target.ContractID},
		{product, "product-id", &o.target.ProductID}, {template, "sop-template-id", &o.target.TemplateID},
		{service, "service-type", &o.target.ServiceType}, {role, "role", &o.target.Role},
	} {
		if identifier.enabled {
			flags.StringVar(identifier.value, identifier.flag, "", "")
		}
	}
	if paginate {
		flags.IntVar(&page, "page", 1, "")
		flags.IntVar(&size, "page-size", 20, "")
	}
	if write {
		flags.StringVar(&o.out, "out", "", "")
		flags.StringVar(&o.plan, "plan", "", "")
		flags.BoolVar(&o.confirm, "confirm", false, "")
	}
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 {
		return o, clierr.Argument
	}
	if o.confirm {
		if o.plan == "" || flags.NFlag() != 2 {
			return o, clierr.Argument
		}
		return o, nil
	}
	if (write && o.out == "") || o.plan != "" ||
		(student && !args.UUID(o.target.StudentID)) || (contract && !args.UUID(o.target.ContractID)) ||
		(product && !args.UUID(o.target.ProductID)) || (template && !args.UUID(o.target.TemplateID)) ||
		!o.target.valid() {
		return o, clierr.Argument
	}
	if paginate {
		if page < 1 || size < 1 || size > 100 {
			return o, clierr.Argument
		}
		o.query.Set("page", fmt.Sprint(page))
		o.query.Set("pageSize", fmt.Sprint(size))
	}
	if !optionalChoice(category, "session", "document", "placement") ||
		!optionalChoice(ledgerType, "initial", "consumption", "refund", "adjustment") ||
		!optionalChoice(status, "DRAFT", "ACTIVE", "INACTIVE", "DELETED") ||
		!optionalChoice(pending, "true", "false") || !validDateRange(start, end) {
		return o, clierr.Argument
	}
	for key, value := range map[string]string{
		"contractId": o.target.ContractID, "serviceType": o.target.ServiceType, "category": category,
		"type": ledgerType, "startDate": start, "endDate": end, "keyword": strings.TrimSpace(keyword),
		"status": status, "sopTemplateId": o.target.TemplateID, "sopPending": pending,
	} {
		if value != "" {
			o.query.Set(key, value)
		}
	}
	return o, o.validateWriteOptions()
}

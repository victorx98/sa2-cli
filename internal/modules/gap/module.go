// Package gap provides staff commands for the GAP analysis workflow.
package gap

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const records = "/api/counselor/gap-records"
const eval = "/api/mentor/gap-eval/{id}"
const reports = "/api/counselor/gap-reports/{id}"
const templates = "/api/counselor/gap-templates"
const generation = "/api/admin/gap-template-generation"

type role uint8

const (
	staff role = iota
	counselor
	admin
)

type operation struct {
	method, path string
	role         role
	write        bool
	draft        bool
	input        bool
}

var operations = map[string]operation{
	"records list":                  {method: http.MethodGet, path: records},
	"records get":                   {method: http.MethodGet, path: records + "/{id}"},
	"records delete":                {method: http.MethodDelete, path: records + "/{id}", write: true},
	"eval job-titles":               {method: http.MethodPatch, path: records + "/{id}/job-titles", role: counselor, write: true, draft: true, input: true},
	"eval translate":                {method: http.MethodPost, path: "/api/gap-analysis/translate", role: counselor, input: true},
	"eval patch-section":            {method: http.MethodPatch, path: eval, role: counselor, write: true, draft: true, input: true},
	"eval set-step":                 {method: http.MethodPatch, path: eval + "/current-step", role: counselor, write: true, draft: true},
	"eval seed-fixed-sections":      {method: http.MethodPost, path: records + "/{id}/seed-fixed-sections", role: counselor, write: true, draft: true},
	"eval reset":                    {method: http.MethodPost, path: eval + "/reset", role: counselor, write: true, draft: true},
	"eval submit":                   {method: http.MethodPost, path: eval + "/submit-mentor", role: counselor, write: true, draft: true},
	"eval generate-report":          {method: http.MethodPost, path: "/api/gap-analysis/records/{id}/generate-report", role: counselor, write: true},
	"source-report get":             {method: http.MethodGet, path: records + "/{id}/source-report"},
	"source-report download":        {method: http.MethodGet, path: records + "/{id}/source-report/download"},
	"source-report upload":          {method: http.MethodPut, path: eval + "/source-report", role: counselor, write: true, draft: true},
	"source-report prefill-preview": {method: http.MethodPost, path: eval + "/prefill/preview", role: counselor, draft: true},
	"source-report prefill-apply":   {method: http.MethodPost, path: eval + "/prefill/apply", role: counselor, write: true, draft: true, input: true},
	"reports get":                   {method: http.MethodGet, path: reports, write: true},
	"reports draft":                 {method: http.MethodGet, path: reports + "/draft", write: true},
	"reports save":                  {method: http.MethodPut, path: reports + "/draft", write: true, input: true},
	"reports refresh-basic-info":    {method: http.MethodPost, path: reports + "/draft/basic-info/refresh", write: true},
	"reports submit":                {method: http.MethodPost, path: reports + "/submit", write: true},
	"reports publish":               {method: http.MethodPost, path: "/api/admin/gap-reports/{id}/publish", role: admin, write: true},
	"reports download":              {method: http.MethodGet, path: reports + "/pdf"},
	"reports remove-resume-gap":     {method: http.MethodDelete, path: reports + "/draft/resume-gap", write: true},
	"reports resume-ai-upload":      {method: http.MethodPost, path: reports + "/resume-gap/upload", write: true},
	"reports resume-ai-regenerate":  {method: http.MethodPost, path: reports + "/resume-gap/ai-regenerate", write: true},
	"reports job-hunting-ai":        {method: http.MethodPost, path: records + "/{id}/job-hunting-ai-generate", write: true},
	"reports ai-status":             {method: http.MethodGet, path: records + "/{id}"},
	"templates list":                {method: http.MethodGet, path: templates},
	"templates get":                 {method: http.MethodGet, path: templates + "/{id}"},
	"templates create":              {method: http.MethodPost, path: templates, write: true, input: true},
	"templates update":              {method: http.MethodPatch, path: templates + "/{id}", write: true, input: true},
	"templates delete":              {method: http.MethodDelete, path: templates + "/{id}", write: true},
	"templates import":              {method: http.MethodPost, path: templates + "/import-job-titles", write: true, input: true},
	"templates generate categories": {method: http.MethodGet, path: generation + "/job-categories", role: admin},
	"templates generate start":      {method: http.MethodPost, path: generation, role: admin, write: true},
	"templates generate status":     {method: http.MethodGet, path: generation + "/batches/{batchId}/status", role: admin},
}

func (o operation) hasJSONSchema() bool {
	return o.input || o.path == eval+"/current-step" || o.path == eval+"/prefill/preview" ||
		o.path == reports+"/resume-gap/upload" || o.path == reports+"/resume-gap/ai-regenerate" || o.path == generation
}

var Module = app.Module{Commands: []app.Command{{
	Path: "gap", Overview: "  gap                                   Work with GAP assessments, reports and templates",
	Help: help, Operations: confirmations(), Parser: app.ConfirmationParser(parse),
}}}

func confirmations() map[string]app.Confirmation {
	policies := map[string]app.Confirmation{"schema": app.Direct}
	for name, op := range operations {
		policies[name] = app.Direct
		if op.write {
			policies[name] = app.FlagConfirmation
		}
	}
	return policies
}

func parse(argv []string) (app.Invocation, error) {
	if len(argv) == 0 {
		return app.Invocation{}, flag.ErrHelp
	}
	for end := 1; end <= len(argv) && end <= 3; end++ {
		name := strings.Join(argv[:end], " ")
		if name == "schema" {
			return parseSchema(argv[end:])
		}
		if op, ok := operations[name]; ok {
			o, err := parseOptions(name, op, argv[end:])
			if err != nil {
				return app.Invocation{}, err
			}
			return app.BindWrite(o.confirm, "", func(ctx context.Context, env app.Env, decision app.Decision) (any, error) {
				return run(ctx, env, o, decision)
			}), nil
		}
		if argv[end-1] == "--help" || argv[end-1] == "-h" {
			return app.Invocation{}, flag.ErrHelp
		}
	}
	return app.Invocation{}, clierr.Argument
}

func parseSchema(argv []string) (app.Invocation, error) {
	flags := newFlags("schema")
	name := flags.String("operation", "", "")
	if err := flags.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return app.Invocation{}, flag.ErrHelp
		}
		return app.Invocation{}, clierr.Argument
	}
	op, ok := operations[*name]
	if !ok || !op.hasJSONSchema() || flags.NArg() != 0 {
		return app.Invocation{}, clierr.Argument
	}
	return app.Invocation{Access: app.Local, Run: func(context.Context, app.Env) (any, error) {
		return requestSchema(*name, op)
	}}, nil
}

const help = `sa2 gap records list [--student-id ID] [--mentor-id ID] [--status STATUS] [--page N] [--page-size N]
sa2 gap records get|delete --record-id ID

sa2 gap eval job-titles|patch-section --record-id ID --draft-version N --input FILE
sa2 gap eval translate --input FILE
sa2 gap eval set-step --record-id ID --draft-version N --step 1|2|3
sa2 gap eval seed-fixed-sections|reset|submit --record-id ID --draft-version N
sa2 gap eval generate-report --record-id ID

sa2 gap source-report get --record-id ID
sa2 gap source-report download --record-id ID --out FILE
sa2 gap source-report upload --record-id ID --draft-version N --file FILE
sa2 gap source-report prefill-preview --record-id ID --draft-version N [--locale zh|en]
sa2 gap source-report prefill-apply --record-id ID --draft-version N --input FILE

sa2 gap reports get|draft|refresh-basic-info|submit|publish --record-id ID
sa2 gap reports save --record-id ID --input FILE
sa2 gap reports download --record-id ID --out FILE
sa2 gap reports remove-resume-gap|job-hunting-ai|ai-status --record-id ID
sa2 gap reports resume-ai-upload --record-id ID --s3-key KEY --file-name NAME
sa2 gap reports resume-ai-regenerate --record-id ID --resume-id ID

sa2 gap templates list [--types TYPE[,TYPE...]] [--keyword TEXT] [--status STATUS]
                       [--sort-by jobTitle|type|modifiedAt] [--sort-order asc|desc] [--page N] [--page-size N]
sa2 gap templates get|delete --template-id ID
sa2 gap templates create|import --input FILE
sa2 gap templates update --template-id ID --input FILE
sa2 gap templates generate categories
sa2 gap templates generate start (--job-category-ids ID[,ID...] | --all) --idempotency-key KEY
sa2 gap templates generate status --batch-id ID

sa2 gap schema --operation "eval patch-section"

Writes preview by default. Repeat the command with --confirm to commit.
Report get and draft also require confirmation because opening a report may create a snapshot or draft.
Assessment changes require a counselor. Report publishing via publish and template generation require an administrator.
`

// Package resumes exposes a student's resume library: markets, job tabs,
// purposes, finals, ATS scores, mentor billing and proxy resume migration.
package resumes

import (
	"context"
	"errors"
	"flag"
	"io"
	"slices"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const resumesHelp = `sa2 resumes list --student-id ID [--market domestic|overseas|history]
sa2 resumes text --resume-id ID
sa2 resumes jobs hidden --student-id ID --market domestic|overseas
sa2 resumes ats get --resume-id ID
sa2 resumes ats check --resume-id ID
sa2 resumes proxy list --student-id ID
sa2 resumes upload --student-id ID --contract-id ID --market domestic|overseas --job-title-id ID --purposes LIST --file PATH --out FILE
sa2 resumes set-final --student-id ID --resume-id ID --purposes LIST --out FILE
sa2 resumes cancel-final --student-id ID --resume-id ID --purposes LIST --out FILE
sa2 resumes purposes --student-id ID --resume-id ID [--add LIST] [--remove LIST] --out FILE
sa2 resumes move --student-id ID --resume-id ID --market domestic|overseas --out FILE
sa2 resumes delete --student-id ID --resume-id ID --out FILE
sa2 resumes bill --student-id ID --resume-id ID --contract-id ID --mentor-id ID [--description TEXT] --out FILE
sa2 resumes cancel-bill --student-id ID --resume-id ID [--description TEXT] --out FILE
sa2 resumes ats save --student-id ID --resume-id ID --out FILE
sa2 resumes jobs add --student-id ID --market domestic|overseas --job-title-id ID --out FILE
sa2 resumes jobs replace --student-id ID --market domestic|overseas --job-title-id ID --new-job-title-id ID --out FILE
sa2 resumes jobs remove --student-id ID --market domestic|overseas --job-title-id ID --out FILE
sa2 resumes proxy migrate --student-id ID --file-id ID --market domestic|overseas --job-title-id ID --purposes LIST --out FILE
sa2 resumes proxy discard-duplicate --student-id ID --file-id ID --out FILE

LIST is a comma-separated subset of mass, proxy, referral, bd.
Writes preview first and save a private plan. Submit with the same command and --plan FILE --confirm.
Job titles come from the reference library; find IDs with sa2 reference job-titles list.
Upload creates the market tab when it is missing. Files must be .pdf, .doc or .docx up to 10 MiB.
jobs hidden lists removed or hidden tabs; jobs add restores one.
`

var reads = []string{"list", "text", "jobs hidden", "ats get", "ats check", "proxy list"}

var writes = []string{
	"upload", "set-final", "cancel-final", "purposes", "move", "delete", "bill", "cancel-bill",
	"ats save", "jobs add", "jobs replace", "jobs remove", "proxy migrate", "proxy discard-duplicate",
}

var Module = app.Module{Commands: []app.Command{{
	Path:       "resumes",
	Overview:   "  resumes                               Manage a student's resume library",
	Help:       resumesHelp,
	Operations: operations(),
	Parser:     app.ConfirmationParser(parse),
}}}

func operations() map[string]app.Confirmation {
	policies := make(map[string]app.Confirmation, len(reads)+len(writes))
	for _, action := range reads {
		policies[action] = app.Direct
	}
	for _, action := range writes {
		policies[action] = app.PlanConfirmation
	}
	return policies
}

var purposeCodes = []string{"mass", "proxy", "referral", "bd"}

// request carries every validated input a preview needs; plans store it so
// confirmation can inspect the same target again.
type request struct {
	Action        string    `json:"action"`
	StudentID     string    `json:"studentId,omitempty"`
	ResumeID      string    `json:"resumeId,omitempty"`
	FileID        string    `json:"fileId,omitempty"`
	ContractID    string    `json:"contractId,omitempty"`
	MentorID      string    `json:"mentorId,omitempty"`
	Market        string    `json:"market,omitempty"`
	JobTitleID    string    `json:"jobTitleId,omitempty"`
	NewJobTitleID string    `json:"newJobTitleId,omitempty"`
	Purposes      []string  `json:"purposes,omitempty"`
	Add           []string  `json:"add,omitempty"`
	Remove        []string  `json:"remove,omitempty"`
	Description   string    `json:"description,omitempty"`
	AddsTab       bool      `json:"addsTab,omitempty"`
	File          *document `json:"file,omitempty"`
}

type options struct {
	request
	path, out, plan string
	confirm         bool
}

func parse(argv []string) (app.Invocation, error) {
	o, err := parseOptions(argv)
	if err != nil {
		return app.Invocation{}, err
	}
	if slices.Contains(reads, o.Action) {
		return app.Invocation{Run: func(ctx context.Context, e app.Env) (any, error) {
			return client{e}.read(ctx, o.request)
		}}, nil
	}
	return app.BindWrite(o.confirm, o.plan, func(ctx context.Context, e app.Env, decision app.Decision) (any, error) {
		c := client{e}
		if decision {
			return c.confirm(ctx, o.Action, o.plan)
		}
		return c.preview(ctx, o)
	}), nil
}

func parseOptions(argv []string) (options, error) {
	var o options
	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		return o, flag.ErrHelp
	}
	action := argv[0]
	argv = argv[1:]
	if action == "jobs" || action == "ats" || action == "proxy" {
		if len(argv) == 0 {
			return o, clierr.Argument
		}
		action += " " + argv[0]
		argv = argv[1:]
	}
	if !slices.Contains(reads, action) && !slices.Contains(writes, action) {
		return o, clierr.Argument
	}
	o.Action = action
	flags := flag.NewFlagSet("resumes "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var purposes, add, remove string
	text := map[string]*string{
		"student-id": &o.StudentID, "resume-id": &o.ResumeID, "file-id": &o.FileID,
		"contract-id": &o.ContractID, "mentor-id": &o.MentorID, "market": &o.Market,
		"job-title-id": &o.JobTitleID, "new-job-title-id": &o.NewJobTitleID,
		"purposes": &purposes, "add": &add, "remove": &remove,
		"description": &o.Description, "file": &o.path,
	}
	needed := fields(action)
	for name, value := range text {
		if slices.Contains(needed.required, name) || slices.Contains(needed.optional, name) {
			flags.StringVar(value, name, "", "")
		}
	}
	write := slices.Contains(writes, action)
	if write {
		flags.StringVar(&o.out, "out", "", "")
		flags.StringVar(&o.plan, "plan", "", "")
		flags.BoolVar(&o.confirm, "confirm", false, "")
	}
	if err := flags.Parse(argv); errors.Is(err, flag.ErrHelp) {
		return o, err
	} else if err != nil || flags.NArg() != 0 {
		return o, clierr.Argument
	}
	if o.confirm {
		if o.plan == "" || flags.NFlag() != 2 {
			return o, clierr.Argument
		}
		return o, nil
	}
	if o.plan != "" || write && o.out == "" {
		return o, clierr.Argument
	}
	for _, name := range needed.required {
		if strings.TrimSpace(*text[name]) == "" {
			return o, clierr.Argument
		}
	}
	for _, id := range []string{o.StudentID, o.ResumeID, o.FileID, o.ContractID, o.MentorID, o.JobTitleID, o.NewJobTitleID} {
		if id != "" && !args.UUID(id) {
			return o, clierr.Argument
		}
	}
	if !validMarket(action, o.Market) {
		return o, clierr.Argument
	}
	var ok bool
	if o.Purposes, ok = purposeList(purposes); !ok {
		return o, clierr.Argument
	}
	if o.Add, ok = purposeList(add); !ok {
		return o, clierr.Argument
	}
	if o.Remove, ok = purposeList(remove); !ok {
		return o, clierr.Argument
	}
	if action == "purposes" && (len(o.Add)+len(o.Remove) == 0 || overlaps(o.Add, o.Remove)) {
		return o, clierr.Argument
	}
	o.Description = strings.TrimSpace(o.Description)
	if len([]rune(o.Description)) > 1000 {
		return o, clierr.Argument
	}
	return o, nil
}

type fieldSet struct{ required, optional []string }

func fields(action string) fieldSet {
	switch action {
	case "list":
		return fieldSet{[]string{"student-id"}, []string{"market"}}
	case "text", "ats get", "ats check":
		return fieldSet{required: []string{"resume-id"}}
	case "jobs hidden":
		return fieldSet{required: []string{"student-id", "market"}}
	case "proxy list":
		return fieldSet{required: []string{"student-id"}}
	case "upload":
		return fieldSet{required: []string{"student-id", "contract-id", "market", "job-title-id", "purposes", "file"}}
	case "set-final", "cancel-final":
		return fieldSet{required: []string{"student-id", "resume-id", "purposes"}}
	case "purposes":
		return fieldSet{[]string{"student-id", "resume-id"}, []string{"add", "remove"}}
	case "move":
		return fieldSet{required: []string{"student-id", "resume-id", "market"}}
	case "delete", "ats save":
		return fieldSet{required: []string{"student-id", "resume-id"}}
	case "bill":
		return fieldSet{[]string{"student-id", "resume-id", "contract-id", "mentor-id"}, []string{"description"}}
	case "cancel-bill":
		return fieldSet{[]string{"student-id", "resume-id"}, []string{"description"}}
	case "jobs add", "jobs remove":
		return fieldSet{required: []string{"student-id", "market", "job-title-id"}}
	case "jobs replace":
		return fieldSet{required: []string{"student-id", "market", "job-title-id", "new-job-title-id"}}
	case "proxy migrate":
		return fieldSet{required: []string{"student-id", "file-id", "market", "job-title-id", "purposes"}}
	case "proxy discard-duplicate":
		return fieldSet{required: []string{"student-id", "file-id"}}
	}
	return fieldSet{}
}

func validMarket(action, market string) bool {
	if market == "" {
		return true
	}
	if action == "list" && market == "history" {
		return true
	}
	return market == "domestic" || market == "overseas"
}

func purposeList(raw string) ([]string, bool) {
	if strings.TrimSpace(raw) == "" {
		return nil, true
	}
	var list []string
	for _, item := range strings.Split(raw, ",") {
		code := strings.ToLower(strings.TrimSpace(item))
		if !slices.Contains(purposeCodes, code) {
			return nil, false
		}
		if !slices.Contains(list, code) {
			list = append(list, code)
		}
	}
	return list, true
}

func overlaps(first, second []string) bool {
	return slices.ContainsFunc(first, func(code string) bool { return slices.Contains(second, code) })
}

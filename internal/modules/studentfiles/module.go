// Package studentfiles exposes a student's files and per-contract service
// documents: listing, the file types, uploads and deletion.
package studentfiles

import (
	"context"
	"errors"
	"flag"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const filesHelp = `sa2 student-files list --student-id ID [--contract-id ID] [--type CODE]
sa2 student-files types
sa2 student-files upload --student-id ID --type CODE [--contract-id ID] [--description TEXT] --file PATH --out FILE
sa2 student-files delete --student-id ID --file-id ID --out FILE

list --contract-id keeps that contract's files and the student-level ones, as the contract page shows them.
Upload needs --contract-id for per-contract types when the student has contracts, and refuses it otherwise.
Final resumes and recommendation letters are archives here: use sa2 resumes and sa2 recomm-letters for new ones.
Writes preview first and save a private plan. Submit with the same command and --plan FILE --confirm.
Files must be .pdf, .doc, .docx, .txt, .png, .jpg or .jpeg within the type's size limit.
`

var reads = []string{"list", "types"}

var writes = []string{"upload", "delete"}

var Module = app.Module{Commands: []app.Command{{
	Path:       "student-files",
	Overview:   "  student-files                         Manage a student's files and service documents",
	Help:       filesHelp,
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

var typeCode = regexp.MustCompile(`^[a-z][a-z0-9_]{0,49}$`)

// request carries every validated input a preview needs; plans store it so
// confirmation can inspect the same target again.
type request struct {
	Action      string    `json:"action"`
	StudentID   string    `json:"studentId,omitempty"`
	FileID      string    `json:"fileId,omitempty"`
	ContractID  string    `json:"contractId,omitempty"`
	Type        string    `json:"type,omitempty"`
	Description string    `json:"description,omitempty"`
	File        *document `json:"file,omitempty"`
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
	if !slices.Contains(reads, action) && !slices.Contains(writes, action) {
		return o, clierr.Argument
	}
	o.Action = action
	flags := flag.NewFlagSet("student-files "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	text := map[string]*string{
		"student-id": &o.StudentID, "file-id": &o.FileID, "contract-id": &o.ContractID,
		"type": &o.Type, "description": &o.Description, "file": &o.path,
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
	if err := flags.Parse(argv[1:]); errors.Is(err, flag.ErrHelp) {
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
	for _, id := range []string{o.StudentID, o.FileID, o.ContractID} {
		if id != "" && !args.UUID(id) {
			return o, clierr.Argument
		}
	}
	if o.Type != "" && !typeCode.MatchString(o.Type) {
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
		return fieldSet{[]string{"student-id"}, []string{"contract-id", "type"}}
	case "types":
		return fieldSet{}
	case "upload":
		return fieldSet{[]string{"student-id", "type", "file"}, []string{"contract-id", "description"}}
	case "delete":
		return fieldSet{required: []string{"student-id", "file-id"}}
	}
	return fieldSet{}
}

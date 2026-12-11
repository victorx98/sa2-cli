// Package recommletters exposes a student's recommendation letters: the
// letter types the contracts still cover, uploads, mentor billing and deletion.
package recommletters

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

const lettersHelp = `sa2 recomm-letters list --student-id ID
sa2 recomm-letters types [--student-id ID]
sa2 recomm-letters upload --student-id ID --letter-type-id ID [--package-type-id ID] --file PATH --out FILE
sa2 recomm-letters bill --student-id ID --letter-id ID --contract-id ID --mentor-id ID [--description TEXT] --out FILE
sa2 recomm-letters cancel-bill --student-id ID --letter-id ID [--description TEXT] --out FILE
sa2 recomm-letters delete --student-id ID --letter-id ID --out FILE

types with --student-id lists only the letter types the student's contracts still cover.
Upload needs a package type when the letter type has package options.
Writes preview first and save a private plan. Submit with the same command and --plan FILE --confirm.
Files must be .pdf, .doc or .docx up to 10 MiB.
`

var reads = []string{"list", "types"}

var writes = []string{"upload", "bill", "cancel-bill", "delete"}

var Module = app.Module{Commands: []app.Command{{
	Path:       "recomm-letters",
	Overview:   "  recomm-letters                        Manage a student's recommendation letters",
	Help:       lettersHelp,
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

// request carries every validated input a preview needs; plans store it so
// confirmation can inspect the same target again.
type request struct {
	Action        string    `json:"action"`
	StudentID     string    `json:"studentId,omitempty"`
	LetterID      string    `json:"letterId,omitempty"`
	LetterTypeID  string    `json:"letterTypeId,omitempty"`
	PackageTypeID string    `json:"packageTypeId,omitempty"`
	ContractID    string    `json:"contractId,omitempty"`
	MentorID      string    `json:"mentorId,omitempty"`
	Description   string    `json:"description,omitempty"`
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
	if !slices.Contains(reads, action) && !slices.Contains(writes, action) {
		return o, clierr.Argument
	}
	o.Action = action
	flags := flag.NewFlagSet("recomm-letters "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	text := map[string]*string{
		"student-id": &o.StudentID, "letter-id": &o.LetterID, "letter-type-id": &o.LetterTypeID,
		"package-type-id": &o.PackageTypeID, "contract-id": &o.ContractID, "mentor-id": &o.MentorID,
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
	for _, id := range []string{o.StudentID, o.LetterID, o.LetterTypeID, o.PackageTypeID, o.ContractID, o.MentorID} {
		if id != "" && !args.UUID(id) {
			return o, clierr.Argument
		}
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
		return fieldSet{required: []string{"student-id"}}
	case "types":
		return fieldSet{optional: []string{"student-id"}}
	case "upload":
		return fieldSet{[]string{"student-id", "letter-type-id", "file"}, []string{"package-type-id"}}
	case "bill":
		return fieldSet{[]string{"student-id", "letter-id", "contract-id", "mentor-id"}, []string{"description"}}
	case "cancel-bill":
		return fieldSet{[]string{"student-id", "letter-id"}, []string{"description"}}
	case "delete":
		return fieldSet{required: []string{"student-id", "letter-id"}}
	}
	return fieldSet{}
}

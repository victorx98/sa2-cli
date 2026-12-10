package classes

import (
	"context"
	"errors"
	"flag"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/victorx98/sa2-cli/internal/app"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const classHelp = `sa2 classes list [--name TEXT] [--type TYPE] [--status Active|Inactive] [--counselor-id ID] [--created-by-me] [--page N] [--page-size N]
sa2 classes get --id ID
sa2 classes create --name TEXT --type TYPE --start-date YYYY-MM-DD [--end-date YYYY-MM-DD] [--description TEXT] [--total-sessions N] [--confirm]
sa2 classes update --id ID [--name TEXT] [--start-date YYYY-MM-DD] [--end-date YYYY-MM-DD] [--description TEXT] [--total-sessions N] [--confirm]
sa2 classes set-status --id ID --status Active|Inactive [--confirm]
sa2 classes mentors|counselors|students|sessions --help
New class types: session (requires --total-sessions), internal_hours, external_hours, no_entitlement.
Use --confirm to submit after checking the preview.
`

const enrollmentFilters = " [--text TEXT] [--product-id ID] [--job-title-id ID] [--status STATUS] [--scope mine|all] [--page N]"

const studentHelp = `sa2 classes students list --class-id ID
sa2 classes students products --class-id ID [--text TEXT]
sa2 classes students candidates --class-id ID` + enrollmentFilters + `
sa2 classes students add --class-id ID --student-id ID --contract-id ID` + enrollmentFilters + ` [--confirm]
sa2 classes students remove --class-id ID --student-id ID [--confirm]
Reuse the candidate filters and page when adding a student. The default scope is mine.
`

const mentorHelp = `sa2 classes mentors list --class-id ID
sa2 classes mentors add --class-id ID --mentor-id ID --price USD_INTEGER [--confirm]
sa2 classes mentors remove --class-id ID --mentor-id ID [--confirm]
Use sa2 mentors search to find mentor IDs. Price is per class session.
`

const counselorHelp = `sa2 classes counselors find --text TEXT
sa2 classes counselors list --class-id ID
sa2 classes counselors add --class-id ID --counselor-id ID [--confirm]
sa2 classes counselors remove --class-id ID --counselor-id ID [--confirm]
Class creation and counselor assignment are separate actions.
`

const sessionHelp = `sa2 classes sessions list (--class-id ID | --mentor-id ID) [--status STATUS] [--page N] [--page-size N]
sa2 classes sessions get --id ID
sa2 classes sessions create --class-id ID --mentor-id ID --title TEXT --start RFC3339 [--duration MIN] [--description TEXT] [--confirm]
sa2 classes sessions update --id ID --out PLAN [--title TEXT] [--start RFC3339] [--duration MIN] [--description TEXT]
sa2 classes sessions update --plan PLAN --confirm
sa2 classes sessions cancel --id ID --out PLAN [--reason TEXT]
sa2 classes sessions cancel --plan PLAN --confirm
sa2 classes sessions wait --id ID [--timeout 60s]
sa2 classes sessions wait --id ID --for update --revision RFC3339 [--start RFC3339] [--duration MIN] [--title TEXT] [--description TEXT] [--timeout 60s]
sa2 classes sessions wait --id ID --for cancel --revision RFC3339 [--timeout 60s]
List statuses: pending_meeting, scheduled, meeting_failed, cancelled, completed.
Creation uses Feishu. The default duration is 60 minutes and the minimum is 15.
`

type operation struct {
	required, optional string
	write              bool
}

var classOperations = map[string]operation{
	"list":       {optional: "name type status counselor-id page page-size"},
	"get":        {required: "id"},
	"create":     {"name type start-date", "end-date description total-sessions", true},
	"update":     {"id", "name start-date end-date description total-sessions", true},
	"set-status": {"id status", "", true},
}

var sessionOperations = map[string]operation{
	"list":   {optional: "class-id mentor-id status page page-size"},
	"get":    {required: "id"},
	"create": {"class-id mentor-id title start", "duration description", true},
	"update": {"", "id title start duration description out plan", true},
	"cancel": {"", "id reason out plan", true},
	"wait":   {required: "id", optional: "timeout for revision start duration title description"},
}

const candidateOptions = "text product-id job-title-id status scope page"

var studentOperations = map[string]operation{
	"list":       {required: "class-id"},
	"products":   {required: "class-id", optional: "text"},
	"candidates": {required: "class-id", optional: candidateOptions},
	"add":        {"class-id student-id contract-id", candidateOptions, true},
	"remove":     {"class-id student-id", "", true},
}

var mentorOperations = map[string]operation{
	"list":   {required: "class-id"},
	"add":    {"class-id mentor-id price", "", true},
	"remove": {"class-id mentor-id", "", true},
}

var counselorOperations = map[string]operation{
	"find":   {required: "text"},
	"list":   {required: "class-id"},
	"add":    {"class-id counselor-id", "", true},
	"remove": {"class-id counselor-id", "", true},
}

var Module = app.Module{Commands: []app.Command{
	group("classes", "  classes                               Manage classes, enrollment and class sessions", classHelp, classOperations),
	group("classes mentors", "", mentorHelp, mentorOperations),
	group("classes counselors", "", counselorHelp, counselorOperations),
	group("classes students", "", studentHelp, studentOperations),
	group("classes sessions", "", sessionHelp, sessionOperations),
}}

func group(path, overview, help string, operations map[string]operation) app.Command {
	policies := make(map[string]app.Confirmation, len(operations))
	for name, op := range operations {
		policies[name] = app.Direct
		if op.write {
			policies[name] = app.FlagConfirmation
			if path == "classes sessions" && isSessionChange(name) {
				policies[name] = app.PlanConfirmation
			}
		}
	}
	resource := strings.TrimPrefix(path, "classes ")
	return app.Command{
		Path: path, Overview: overview, Help: help, Operations: policies,
		Parser: app.WithConfirmation(func(argv []string) (options, error) {
			return parse(resource, operations, argv)
		}, func(o options) (bool, string) { return o.confirm, o.values["plan"] }, run),
	}
}

type options struct {
	resource, action string
	values           map[string]string
	confirm, created bool
	timeout          time.Duration
}

func parse(resource string, operations map[string]operation, argv []string) (options, error) {
	o := options{resource: resource, values: map[string]string{}, timeout: time.Minute}
	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		return o, flag.ErrHelp
	}
	o.action = argv[0]
	op, ok := operations[o.action]
	if !ok {
		return o, clierr.Argument
	}
	flags := flag.NewFlagSet(o.action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, key := range strings.Fields(op.required + " " + op.optional) {
		flags.Func(key, "", func(value string) error {
			if key != "description" {
				value = strings.TrimSpace(value)
				if value == "" {
					return clierr.Argument
				}
			}
			o.values[key] = value
			return nil
		})
	}
	if op.write {
		flags.BoolVar(&o.confirm, "confirm", false, "")
	}
	if resource == "classes" && o.action == "list" {
		flags.BoolVar(&o.created, "created-by-me", false, "")
	}
	if err := flags.Parse(argv[1:]); errors.Is(err, flag.ErrHelp) {
		return o, err
	} else if err != nil || flags.NArg() != 0 {
		return o, clierr.Argument
	}
	for _, key := range strings.Fields(op.required) {
		if o.values[key] == "" {
			return o, clierr.Argument
		}
	}
	if err := o.validate(); err != nil {
		return o, err
	}
	return o, nil
}

var classTypes = []string{"session", "external_hours", "internal_hours", "no_entitlement"}
var classStatuses = []string{"Active", "Inactive"}
var sessionStatuses = []string{"pending_meeting", "scheduled", "meeting_failed", "cancelled", "completed"}
var studentStatuses = []string{"urgent", "at_risk", "in_progress", "on_hold", "completed_placed", "completed_refunded", "completed_ended", "unknown"}

func isSessionChange(action string) bool { return action == "update" || action == "cancel" }

func (o *options) validate() error {
	v := o.values
	if o.resource == "sessions" && isSessionChange(o.action) {
		if o.confirm {
			if v["plan"] == "" || len(v) != 1 {
				return clierr.Argument
			}
			return nil
		}
		if v["id"] == "" || v["out"] == "" || v["plan"] != "" ||
			o.action == "update" && len(v) == 2 {
			return clierr.Argument
		}
	}
	for _, key := range []string{"name", "title", "text"} {
		max := 255
		if key == "text" && o.resource == "students" {
			max = 200
		}
		if utf8.RuneCountInString(v[key]) > max {
			return clierr.Argument
		}
	}
	for _, key := range []string{"page", "page-size", "total-sessions", "duration", "price"} {
		if raw, ok := v[key]; ok {
			n, err := strconv.ParseInt(raw, 10, 32)
			if err != nil || n < 0 || n == 0 && key != "price" ||
				key == "page-size" && n > 100 ||
				key == "page" && o.resource == "students" && n > 100000 ||
				key == "duration" && n < 15 {
				return clierr.Argument
			}
			v[key] = strconv.FormatInt(n, 10)
		}
	}
	for key, value := range v {
		if key == "id" || strings.HasSuffix(key, "-id") {
			if !cliargs.UUID(value) {
				return clierr.Argument
			}
			v[key] = strings.ToLower(value)
		}
	}
	if raw := v["start"]; raw != "" {
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return clierr.Argument
		}
		v["start"] = at.UTC().Format(time.RFC3339Nano)
	}
	for _, key := range []string{"start-date", "end-date"} {
		if raw := v[key]; raw != "" {
			date, err := time.Parse(time.DateOnly, raw)
			if err != nil {
				return clierr.Argument
			}
			v[key] = date.Format(time.RFC3339)
		}
	}
	if v["start-date"] != "" && v["end-date"] != "" && v["end-date"] < v["start-date"] {
		return clierr.Argument
	}
	if raw := v["timeout"]; raw != "" {
		timeout, err := time.ParseDuration(raw)
		if err != nil || timeout <= 0 {
			return clierr.Argument
		}
		o.timeout = timeout
	}
	if o.action == "update" && len(v) == 1 {
		return clierr.Argument
	}
	switch o.resource {
	case "classes":
		if v["status"] != "" && !slices.Contains(classStatuses, v["status"]) {
			return clierr.Argument
		}
		if v["type"] != "" && !slices.Contains(classTypes, v["type"]) && !(o.action == "list" && v["type"] == "enroll") {
			return clierr.Argument
		}
		if o.action == "create" {
			if (v["type"] == "session") != (v["total-sessions"] != "") {
				return clierr.Argument
			}
		}
	case "sessions":
		if o.action == "wait" {
			fields := len(writeFields(v, "title", "title", "start", "scheduledAt", "duration", "durationMins", "description", "description"))
			switch v["for"] {
			case "", "create":
				if v["revision"] != "" || fields != 0 {
					return clierr.Argument
				}
			case "update", "cancel":
				if _, err := time.Parse(time.RFC3339, v["revision"]); err != nil ||
					v["for"] == "update" && fields == 0 || v["for"] == "cancel" && fields != 0 {
					return clierr.Argument
				}
			default:
				return clierr.Argument
			}
		}
		if o.action == "list" && (v["class-id"] == "") == (v["mentor-id"] == "") {
			return clierr.Argument
		}
		if v["status"] != "" && !slices.Contains(sessionStatuses, v["status"]) {
			return clierr.Argument
		}
	case "students":
		if v["scope"] != "" && v["scope"] != "mine" && v["scope"] != "all" ||
			v["status"] != "" && !slices.Contains(studentStatuses, v["status"]) {
			return clierr.Argument
		}
	}
	return nil
}

func run(ctx context.Context, e app.Env, o options, decision app.Decision) (any, error) {
	c := client{api: e.API, origin: e.Origin, identity: e.Identity, token: e.Token}
	switch o.resource {
	case "classes":
		return c.classes(ctx, o, decision)
	case "sessions":
		return c.sessions(ctx, o, decision)
	default:
		return c.members(ctx, o, decision)
	}
}

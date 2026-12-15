package students

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const mentorAdminHelp = `sa2 mentors search [--text TEXT] [--limit N] [--status STATUS]
sa2 mentors list
sa2 mentors leaderboard [--months 1|3|6]
sa2 mentors profile --mentor-id ID
sa2 mentors profile-update --mentor-id ID (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors note-update --mentor-id ID (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors create (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors unassign --student-id ID --mentor-id ID [--confirm]
sa2 mentors invites [--status STATUS] [--search TEXT] [--page N] [--page-size N]
sa2 mentors invite --invite-id ID
sa2 mentors invite-file --invite-id ID --file-id ID --out PATH
sa2 mentors invite-create (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors invite-draft --invite-id ID (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors invite-review --invite-id ID (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors rewards [--status STATUS] [--page N] [--page-size N]
sa2 mentors reward-update --id ID (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors guides
sa2 mentors guide-file --file-id ID --out PATH
sa2 mentors guide-upload --file PATH [--confirm]
sa2 mentors guide-update --file-id ID (--data FILE --out PLAN | --plan PLAN --confirm)
sa2 mentors guide-delete --file-id ID [--confirm]
sa2 mentors resources

JSON write commands use --data FILE --out PLAN for preview, then --plan PLAN --confirm to submit the reviewed body.
Other write commands use --confirm after preview.
`

type mentorAdminOptions struct {
	action, mentorID, studentID, inviteID, fileID, id, data, text, search, status, file, out, plan string
	limit, months, page, pageSize                                                                  int
	confirm                                                                                        bool
}

func parseMentorAdmin(argv []string) (mentorAdminOptions, error) {
	var o mentorAdminOptions
	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		return o, flag.ErrHelp
	}
	o.action = argv[0]
	f := flag.NewFlagSet("mentors "+o.action, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.mentorID, "mentor-id", "", "")
	f.StringVar(&o.studentID, "student-id", "", "")
	f.StringVar(&o.inviteID, "invite-id", "", "")
	f.StringVar(&o.fileID, "file-id", "", "")
	f.StringVar(&o.id, "id", "", "")
	f.StringVar(&o.data, "data", "", "")
	f.StringVar(&o.file, "file", "", "")
	f.StringVar(&o.out, "out", "", "")
	f.StringVar(&o.plan, "plan", "", "")
	f.StringVar(&o.text, "text", "", "")
	f.StringVar(&o.search, "search", "", "")
	f.StringVar(&o.status, "status", "", "")
	f.IntVar(&o.limit, "limit", 10, "")
	f.IntVar(&o.months, "months", 1, "")
	f.IntVar(&o.page, "page", 1, "")
	f.IntVar(&o.pageSize, "page-size", 20, "")
	f.BoolVar(&o.confirm, "confirm", false, "")
	if err := f.Parse(argv[1:]); err != nil {
		return o, err
	}
	if f.NArg() != 0 {
		return o, clierr.Argument
	}
	ids := map[string]string{"profile": o.mentorID, "profile-update": o.mentorID, "note-update": o.mentorID, "unassign": o.mentorID, "invite": o.inviteID, "invite-file": o.inviteID, "invite-draft": o.inviteID, "invite-review": o.inviteID, "reward-update": o.id, "guide-file": o.fileID, "guide-update": o.fileID, "guide-delete": o.fileID}
	if id, ok := ids[o.action]; ok && !cliargs.UUID(id) {
		return o, clierr.Argument
	}
	if o.action == "unassign" && !cliargs.UUID(o.studentID) {
		return o, clierr.Argument
	}
	if o.action == "invite-file" && !cliargs.UUID(o.fileID) {
		return o, clierr.Argument
	}
	if (o.action == "invite-file" || o.action == "guide-file") && o.out == "" {
		return o, clierr.Argument
	}
	if o.action == "guide-upload" && o.file == "" {
		return o, clierr.Argument
	}
	writes := map[string]bool{"profile-update": true, "note-update": true, "create": true, "invite-create": true, "invite-draft": true, "invite-review": true, "reward-update": true, "guide-upload": true, "guide-update": true, "guide-delete": true, "unassign": true}
	jsonWrite := writes[o.action] && o.action != "guide-delete" && o.action != "unassign" && o.action != "guide-upload"
	if jsonWrite && (o.confirm != (o.plan != "") || (!o.confirm && (o.out == "" || o.data == "")) || (o.confirm && (o.out != "" || o.data != ""))) {
		return o, clierr.Argument
	}
	if !jsonWrite && o.plan != "" {
		return o, clierr.Argument
	}
	if !writes[o.action] && o.confirm {
		return o, clierr.Argument
	}
	if jsonWrite && !o.confirm {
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
	if o.page < 1 || o.pageSize < 1 || o.pageSize > 100 || o.limit < 1 || o.limit > 100 {
		return o, clierr.Argument
	}
	if o.action == "leaderboard" && o.months != 1 && o.months != 3 && o.months != 6 {
		return o, clierr.Argument
	}
	switch o.action {
	case "search", "list", "leaderboard", "profile", "profile-update", "note-update", "create", "unassign", "invites", "invite", "invite-file", "invite-create", "invite-draft", "invite-review", "rewards", "reward-update", "guides", "guide-file", "guide-upload", "guide-update", "guide-delete", "resources":
	default:
		return o, clierr.Argument
	}
	return o, nil
}

func mentorAdmin(ctx context.Context, e app.Env, o mentorAdminOptions, d app.Decision) (any, error) {
	if o.action == "invite-file" || o.action == "guide-file" || o.action == "guide-upload" {
		return mentorFile(ctx, e, o, d)
	}
	path := "/api/mentors"
	method := http.MethodGet
	q := url.Values{}
	var body any
	switch o.action {
	case "search":
		path += "/find"
		q.Set("text", o.text)
		q.Set("limit", strconv.Itoa(o.limit))
		if o.status != "" {
			q.Set("status", o.status)
		}
	case "list":
		path += "/find"
		q.Set("limit", "100")
	case "leaderboard":
		path += "/leaderboard"
		q.Set("months", strconv.Itoa(o.months))
	case "profile":
		path += "/" + o.mentorID + "/profile"
	case "profile-update":
		path += "/" + o.mentorID + "/profile"
		method = http.MethodPut
	case "note-update":
		path += "/" + o.mentorID + "/profile/counselor-note"
		method = http.MethodPatch
	case "create":
		method = http.MethodPost
	case "unassign":
		path = "/api/students/" + o.studentID + "/mentors/" + o.mentorID
		method = http.MethodDelete
	case "invites", "invite", "invite-file", "invite-create", "invite-draft", "invite-review":
		path = "/api/mentor-onboarding/invites"
		if o.action == "invites" {
			for k, v := range map[string]string{"status": o.status, "search": o.search} {
				if v != "" {
					q.Set(k, v)
				}
			}
			q.Set("page", strconv.Itoa(o.page))
			q.Set("pageSize", strconv.Itoa(o.pageSize))
		} else if o.action == "invite-create" {
			method = http.MethodPost
		} else {
			path += "/" + o.inviteID
			if o.action == "invite-draft" {
				path += "/draft"
				method = http.MethodPut
			}
			if o.action == "invite-review" {
				path += "/review"
				method = http.MethodPost
			}
		}
	case "rewards", "reward-update":
		path = "/api/mentor-onboarding/referral-incentives"
		if o.action == "rewards" {
			if o.status != "" {
				q.Set("status", o.status)
			}
			q.Set("page", strconv.Itoa(o.page))
			q.Set("pageSize", strconv.Itoa(o.pageSize))
		} else {
			path += "/" + o.id
			method = http.MethodPatch
		}
	case "guides", "guide-file", "guide-upload", "guide-update", "guide-delete":
		path = "/api/mentor-onboarding/guide-files"
		if o.action != "guides" {
			path += "/" + o.fileID
			if o.action == "guide-update" {
				method = http.MethodPatch
			} else {
				method = http.MethodDelete
			}
		}
	case "resources":
		path = "/api/reports/mentor-resource-overview"
	}
	if o.plan != "" {
		var planned struct {
			Action, Path, Method string
			Body                 any
		}
		if err := app.ConfirmPlan(o.plan, "mentors:"+o.action, e.Origin, e.Identity.ID, &planned); err != nil {
			return nil, err
		}
		if planned.Action != o.action || planned.Path != path || planned.Method != method {
			return nil, app.ErrStalePlan
		}
		body = planned.Body
	} else if o.data != "" {
		b, err := os.ReadFile(o.data)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &body); err != nil {
			return nil, clierr.Argument
		}
	}
	preview := map[string]any{"method": method, "path": path}
	if body != nil {
		if o.action == "create" {
			if fields, ok := body.(map[string]any); ok {
				safe := make(map[string]any, len(fields))
				for key, value := range fields {
					if key == "password" {
						safe[key] = "[redacted]"
					} else {
						safe[key] = value
					}
				}
				preview["body"] = safe
			}
		} else {
			preview["body"] = body
		}
	}
	if len(q) > 0 {
		preview["query"] = q
	}
	if method != http.MethodGet && !d {
		if o.data != "" {
			if _, err := app.PreviewPlan(o.out, "mentors:"+o.action, e.Origin, e.Identity.ID, 10*time.Minute, struct {
				Action, Path, Method string
				Body                 any
			}{o.action, path, method, body}); err != nil {
				return nil, err
			}
			preview["plan"] = o.out
			preview["expiresInMinutes"] = 10
		}
		preview["submitted"] = false
		return preview, nil
	}
	var result any
	var output any = &result
	if method == http.MethodDelete {
		output = nil
	}
	err := e.API.Call(ctx, e.Origin, e.Token, api.Call{Method: method, Path: path, Query: q, Body: body}, output)
	if err != nil {
		return nil, err
	}
	if method != http.MethodGet {
		return map[string]any{"submitted": true, "result": result}, nil
	}
	if result == nil {
		return map[string]any{}, nil
	}
	return result, nil
}

var mentorAdminCommand = app.Command{Path: "mentors", Overview: "  mentors                               Manage mentors and onboarding", Help: mentorAdminHelp, Descriptions: map[string]string{
	"search": "Search mentors", "list": "List mentors", "leaderboard": "Show mentor leaderboard",
	"profile":        "Get mentor profile, including permitted email, service ratings and counselor note",
	"profile-update": "Update mentor profile", "note-update": "Update counselor note on a mentor",
	"create": "Create mentor", "unassign": "Remove a mentor from a student",
	"invites": "List mentor onboarding invitations", "invite": "Get an onboarding invitation",
	"invite-file": "Download an invitation file", "invite-create": "Create an onboarding invitation",
	"invite-draft": "Update an invitation draft", "invite-review": "Review an onboarding invitation",
	"rewards": "List mentor rewards", "reward-update": "Update a mentor reward",
	"guides": "List mentor guides", "guide-file": "Download a mentor guide file",
	"guide-upload": "Upload a mentor guide", "guide-update": "Update a mentor guide",
	"guide-delete": "Delete a mentor guide", "resources": "List mentor resources",
}, Operations: map[string]app.Confirmation{"search": app.Direct, "list": app.Direct, "leaderboard": app.Direct, "profile": app.Direct, "profile-update": app.PlanConfirmation, "note-update": app.PlanConfirmation, "create": app.PlanConfirmation, "unassign": app.FlagConfirmation, "invites": app.Direct, "invite": app.Direct, "invite-file": app.Direct, "invite-create": app.PlanConfirmation, "invite-draft": app.PlanConfirmation, "invite-review": app.PlanConfirmation, "rewards": app.Direct, "reward-update": app.PlanConfirmation, "guides": app.Direct, "guide-file": app.Direct, "guide-upload": app.FlagConfirmation, "guide-update": app.PlanConfirmation, "guide-delete": app.FlagConfirmation, "resources": app.Direct}, Parser: app.WithConfirmation(parseMentorAdmin, func(o mentorAdminOptions) (bool, string) { return o.confirm, o.plan }, mentorAdmin)}

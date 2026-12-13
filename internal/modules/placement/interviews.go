package placement

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// An interview registration is a job application that reached the interview
// stage. Both command groups write the same status history; this one also
// records the round, the interview time and the evidence.
const interviewsHelp = `sa2 interview-registrations list [--student-id ID] [--search TEXT] [--status STATUS[,STATUS...]]
               [--type direct|proxy|referral|bd[,...]] [--round first_interview|second_interview|final_interview|oa[,...]]
               [--company TEXT] [--proxy-teacher-id ID[,ID...]] [--counselor-id ID[,ID...]]
               [--from DATE] [--to DATE] [--date-field receiveInterviewTime|submittedAt|firstInterviewAt|secondInterviewAt|finalInterviewAt|gotOfferAt]
               [--filter FIELD:OPERATOR[:VALUE]]... [--group-by FIELD[,FIELD...]] [--mine] [--timezone America/New_York|Asia/Shanghai]
               [--sort FIELD] [--order asc|desc] [--page N] [--page-size 20|50|100|200] [--full]
sa2 interview-registrations get --student-id ID --id ID [--timezone ZONE]
sa2 interview-registrations candidates --student-id ID [--search TEXT] [--job-link URL] [--all]
sa2 interview-registrations people --field proxyTeacher|registrant|counselor|counselorAssistant [--search TEXT]
sa2 interview-registrations fields
sa2 interview-registrations register --student-id ID --id ID --stage STAGE --received-at RFC3339 [--interview-at RFC3339]
               [--comments TEXT] [--file PATH | --attachment-url URL] [--timezone ZONE] --out FILE
sa2 interview-registrations register --student-id ID --type direct|proxy|referral|bd --company TEXT --job-title TEXT
               (--job-link URL | --job-description TEXT) [--job-type TYPE] [--location TEXT] [--contract-id ID]
               [--mentor-id ID] [--proxy-teacher-id ID] --stage STAGE --received-at RFC3339 [--interview-at RFC3339]
               [--comments TEXT] [--file PATH | --attachment-url URL] [--timezone ZONE] --out FILE
sa2 interview-registrations round --student-id ID --id ID --round first_interview|second_interview|final_interview
               [--status interview_scheduled|interviewed|rejected|interview_terminated] [--interview-at RFC3339]
               [--participation yes|no|pending|clear] [--result-at RFC3339] [--reason TEXT]
               [--file PATH | --attachment-url URL] [--timezone ZONE] --out FILE
sa2 interview-registrations offer --student-id ID --id ID --at RFC3339 [--file PATH | --attachment-url URL] [--timezone ZONE] --out FILE
sa2 interview-registrations status --student-id ID --id ID --at RFC3339
               --status interview_invitation|assessment_received|assessment_completed|rejected|interview_terminated
               [--reason TEXT] [--comments TEXT] [--file PATH | --attachment-url URL] [--timezone ZONE] --out FILE
sa2 interview-registrations update --student-id ID --id ID --field FIELD (--value VALUE | --clear) --out FILE
sa2 interview-registrations correct-time --student-id ID --id ID --field receiveInterviewTime|gotOfferAt --at RFC3339 --out FILE
sa2 interview-registrations remove --student-id ID --id ID[,ID...] [--with-application] --out FILE

STAGE is interview_invitation, assessment_received, first_interview, second_interview, final_interview or got_offer.
register with --id registers an application the student already has; find it with candidates. Without --id it
creates the application. --id is always the application ID.
Writes preview first and save a private plan. Submit with the same command and --plan FILE --confirm.
Attachments are .png, .jpg, .jpeg, .gif, .webp, .pdf, .doc or .docx up to 10 MiB, or an http(s) URL.
`

const interviewPlanTTL = 15 * time.Minute

var (
	interviewReads  = []string{"list", "get", "candidates", "people", "fields"}
	interviewWrites = []string{"register", "round", "offer", "status", "update", "correct-time", "remove"}

	interviewStages = []string{"interview_invitation", "assessment_received", "first_interview", "second_interview", "final_interview", "got_offer"}
	interviewRounds = []string{"first_interview", "second_interview", "final_interview"}
	// The offer has its own command, as it has its own column on the web page.
	interviewRoundStatuses  = []string{"interview_scheduled", "interviewed", "rejected", "interview_terminated"}
	interviewChangeStatuses = []string{"interview_invitation", "assessment_received", "assessment_completed", "rejected", "interview_terminated"}
	interviewStatuses       = []string{"interview_invitation", "interview_scheduled", "interviewed", "assessment_received",
		"assessment_completed", "interview_terminated", "got_offer", "rejected"}
	interviewZones      = []string{"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "Asia/Shanghai"}
	interviewListZones  = []string{"America/New_York", "Asia/Shanghai"}
	interviewPeople     = []string{"proxyTeacher", "registrant", "counselor", "counselorAssistant"}
	interviewMilestones = []string{"receiveInterviewTime", "gotOfferAt"}
	interviewDateFields = []string{"receiveInterviewTime", "submittedAt", "firstInterviewAt", "secondInterviewAt", "finalInterviewAt", "gotOfferAt"}
	interviewPageSizes  = []int{20, 50, 100, 200}
	interviewJobTypes   = []string{"full-time", "internship", "part-time", "contract"}
)

// interviewFields lists the built-in table fields and their types. The server
// ignores an unknown filter instead of rejecting it, so they are checked here.
var interviewFields = map[string]string{
	"studentName": "text", "applicationType": "enum", "companyName": "text", "jobTitle": "text", "jobLink": "url",
	"jobType": "enum", "status": "enum", "currentInterviewRound": "enum", "submittedAt": "date",
	"receiveInterviewTime": "date", "attachmentCount": "number", "firstInterviewAt": "date", "firstParticipation": "enum",
	"secondInterviewAt": "date", "secondParticipation": "enum", "finalInterviewAt": "date", "finalParticipation": "enum",
	"gotOfferAt": "date", "offerAccepted": "enum", "proxyTeacher": "people", "registrant": "people", "counselor": "people",
	"counselorAssistant": "people", "studentGrade": "enum", "interviewRemarks": "text",
}

var interviewCustomField = regexp.MustCompile(`^cf_[a-z0-9]{8,32}$`)

var interviewOperators = []string{"contains", "notContains", "in", "notIn", "before", "after", "onOrBefore", "onOrAfter",
	"between", "eq", "neq", "gt", "lt", "is", "includesMe", "isEmpty", "isNotEmpty"}

var interviewsCommand = app.Command{
	Path:       "interview-registrations",
	Overview:   "  interview-registrations               Track real interviews: rounds, OA, offers and their evidence",
	Help:       interviewsHelp,
	Operations: interviewOperations(),
	Parser:     app.ConfirmationParser(parseInterviewRegistrations),
}

func interviewOperations() map[string]app.Confirmation {
	policies := make(map[string]app.Confirmation, len(interviewReads)+len(interviewWrites))
	for _, action := range interviewReads {
		policies[action] = app.Direct
	}
	for _, action := range interviewWrites {
		policies[action] = app.PlanConfirmation
	}
	return policies
}

// interviewJob describes a job the student has no application for yet.
type interviewJob struct {
	Type           string `json:"type"`
	Company        string `json:"company"`
	Title          string `json:"title"`
	Link           string `json:"link,omitempty"`
	Description    string `json:"description,omitempty"`
	JobType        string `json:"jobType,omitempty"`
	Location       string `json:"location,omitempty"`
	ContractID     string `json:"contractId,omitempty"`
	MentorID       string `json:"mentorId,omitempty"`
	ProxyTeacherID string `json:"proxyTeacherId,omitempty"`
}

// interviewRequest carries every validated input of a write. Plans store it so
// that confirmation inspects the same target again.
type interviewRequest struct {
	Action          string         `json:"action"`
	StudentID       string         `json:"studentId"`
	IDs             []string       `json:"ids,omitempty"`
	Job             *interviewJob  `json:"job,omitempty"`
	Stage           string         `json:"stage,omitempty"`
	Round           string         `json:"round,omitempty"`
	Status          string         `json:"status,omitempty"`
	ReceivedAt      string         `json:"receivedAt,omitempty"`
	InterviewAt     string         `json:"interviewAt,omitempty"`
	ResultAt        string         `json:"resultAt,omitempty"`
	At              string         `json:"at,omitempty"`
	Timezone        string         `json:"timezone,omitempty"`
	Participation   string         `json:"participation,omitempty"`
	Reason          string         `json:"reason,omitempty"`
	Comments        string         `json:"comments,omitempty"`
	Field           string         `json:"field,omitempty"`
	Value           string         `json:"value,omitempty"`
	Clear           bool           `json:"clear,omitempty"`
	WithApplication bool           `json:"withApplication,omitempty"`
	File            *interviewFile `json:"file,omitempty"`
	AttachmentURL   string         `json:"attachmentUrl,omitempty"`
	// Key makes a repeated submission of the same plan recognizable to SA2.
	Key string `json:"key,omitempty"`
}

func (r interviewRequest) id() string {
	if len(r.IDs) == 0 {
		return ""
	}
	return r.IDs[0]
}

type interviewOptions struct {
	interviewRequest
	path, out, plan string
	confirm         bool

	search, jobLink string
	all, full       bool
	zone            string
	query           map[string]any
}

func parseInterviewRegistrations(argv []string) (app.Invocation, error) {
	if len(argv) == 0 || isHelp(argv[0]) {
		return app.Invocation{}, flag.ErrHelp
	}
	o := interviewOptions{}
	o.Action = argv[0]
	var err error
	switch {
	case slices.Contains(interviewReads, o.Action):
		if err = o.parseRead(argv[1:]); err != nil {
			return app.Invocation{}, err
		}
		return app.Invocation{Run: func(ctx context.Context, env app.Env) (any, error) {
			return client{env}.readInterviews(ctx, o)
		}}, nil
	case slices.Contains(interviewWrites, o.Action):
		if err = o.parseWrite(argv[1:]); err != nil {
			return app.Invocation{}, err
		}
		return app.BindWrite(o.confirm, o.plan, func(ctx context.Context, env app.Env, decision app.Decision) (any, error) {
			c := client{env}
			if decision {
				return c.confirmInterview(ctx, o.Action, o.plan)
			}
			return c.previewInterview(ctx, o)
		}), nil
	}
	return app.Invocation{}, clierr.Argument
}

func (o *interviewOptions) parseRead(argv []string) error {
	flags := newFlags()
	var id string
	switch o.Action {
	case "list":
		return o.parseInterviewSearch(argv)
	case "get":
		flags.StringVar(&o.StudentID, "student-id", "", "")
		flags.StringVar(&id, "id", "", "")
		flags.StringVar(&o.zone, "timezone", interviewZones[0], "")
		if err := parseFlags(flags, argv); err != nil {
			return err
		}
		o.IDs = []string{id}
		return firstError(uuid("student-id", o.StudentID, true), uuid("id", id, true), required("timezone", o.zone, interviewZones))
	case "candidates":
		flags.StringVar(&o.StudentID, "student-id", "", "")
		flags.StringVar(&o.search, "search", "", "")
		flags.StringVar(&o.jobLink, "job-link", "", "")
		flags.BoolVar(&o.all, "all", false, "")
		if err := parseFlags(flags, argv); err != nil {
			return err
		}
		return firstError(uuid("student-id", o.StudentID, true), text("search", o.search, 300), webURL("job-link", o.jobLink))
	case "people":
		flags.StringVar(&o.Field, "field", "", "")
		flags.StringVar(&o.search, "search", "", "")
		if err := parseFlags(flags, argv); err != nil {
			return err
		}
		return firstError(required("field", o.Field, interviewPeople), text("search", o.search, 100))
	}
	return parseFlags(flags, argv)
}

type repeated []string

func (r *repeated) String() string         { return strings.Join(*r, " ") }
func (r *repeated) Set(value string) error { *r = append(*r, value); return nil }

func (o *interviewOptions) parseInterviewSearch(argv []string) error {
	flags := newFlags()
	var status, kind, round, company, teachers, counselors, from, to, dateField, sort, order, groupBy string
	var filters repeated
	var mine bool
	page, size := 1, 20
	flags.StringVar(&o.StudentID, "student-id", "", "")
	flags.StringVar(&o.search, "search", "", "")
	flags.StringVar(&status, "status", "", "")
	flags.StringVar(&kind, "type", "", "")
	flags.StringVar(&round, "round", "", "")
	flags.StringVar(&company, "company", "", "")
	flags.StringVar(&teachers, "proxy-teacher-id", "", "")
	flags.StringVar(&counselors, "counselor-id", "", "")
	flags.StringVar(&from, "from", "", "")
	flags.StringVar(&to, "to", "", "")
	flags.StringVar(&dateField, "date-field", "", "")
	flags.Var(&filters, "filter", "")
	flags.StringVar(&groupBy, "group-by", "", "")
	flags.BoolVar(&mine, "mine", false, "")
	flags.StringVar(&o.zone, "timezone", interviewListZones[0], "")
	flags.StringVar(&sort, "sort", "", "")
	flags.StringVar(&order, "order", "desc", "")
	flags.IntVar(&page, "page", 1, "")
	flags.IntVar(&size, "page-size", 20, "")
	flags.BoolVar(&o.full, "full", false, "")
	if err := parseFlags(flags, argv); err != nil {
		return err
	}
	among := func(allowed []string) func(string) bool {
		return func(value string) bool { return slices.Contains(allowed, value) }
	}
	statusList, err1 := list("status", status, among(interviewStatuses))
	kinds, err2 := list("type", kind, among(applicationTypes))
	roundList, err3 := list("round", round, among(append([]string{"oa"}, interviewRounds...)))
	teacherList, err4 := list("proxy-teacher-id", teachers, args.UUID)
	counselorList, err5 := list("counselor-id", counselors, args.UUID)
	groups, err6 := list("group-by", groupBy, groupableInterviewField)
	err := firstError(err1, err2, err3, err4, err5, err6, uuid("student-id", o.StudentID, false),
		text("search", o.search, 100), text("company", company, 200), day("from", from), day("to", to),
		oneOf("date-field", dateField, interviewDateFields), required("timezone", o.zone, interviewListZones),
		required("order", order, orders))
	switch {
	case err != nil:
		return err
	case dateField != "" && from == "" && to == "":
		return invalid("date-field", "--from or --to together with a date field")
	case from != "" && to != "" && from > to:
		return invalid("from", "a date that is not after --to")
	case len(groups) > 3:
		return invalid("group-by", "at most three fields")
	case sort != "" && (interviewFieldType(sort) == "" || interviewFieldType(sort) == "people"):
		return invalid("sort", "a table field other than people; run interview-registrations fields")
	case page < 1 || page > 10000:
		return invalid("page", "a page number from 1")
	case !slices.Contains(interviewPageSizes, size):
		return invalid("page-size", "20, 50, 100 or 200")
	case o.StudentID != "" && (o.search != "" || page != 1 || len(groups) > 0):
		return clierr.New("INVALID_ARGUMENT", "--student-id returns all of the student's registrations. Do not combine it with --search, --page or --group-by.", 2)
	}
	where := []any{}
	add := func(field, operator string, value any) {
		where = append(where, map[string]any{"field": field, "operator": operator, "value": value})
	}
	for _, item := range []struct {
		field  string
		values []string
	}{{"status", statusList}, {"applicationType", kinds}, {"currentInterviewRound", roundList}, {"proxyTeacher", teacherList}, {"counselor", counselorList}} {
		if len(item.values) > 0 {
			add(item.field, "in", item.values)
		}
	}
	if company != "" {
		add("companyName", "contains", company)
	}
	if dateField == "" {
		dateField = interviewDateFields[0]
	}
	switch {
	case from != "" && to != "":
		add(dateField, "between", []string{from, to})
	case from != "":
		add(dateField, "onOrAfter", from)
	case to != "":
		add(dateField, "onOrBefore", to)
	}
	for _, raw := range filters {
		field, operator, value, err := interviewFilter(raw)
		if err != nil {
			return err
		}
		add(field, operator, value)
	}
	if len(where) > 20 {
		return invalid("filter", "at most 20 conditions")
	}
	o.query = map[string]any{"timezone": o.zone, "page": page, "pageSize": size, "filters": where}
	if o.search != "" {
		o.query["search"] = o.search
	}
	if mine {
		o.query["mine"] = true
	}
	if sort != "" {
		o.query["sorts"] = []any{map[string]any{"field": sort, "direction": order}}
	}
	if len(groups) > 0 {
		o.query["groupBy"] = groups
	}
	return nil
}

func interviewFieldType(field string) string {
	if interviewCustomField.MatchString(field) {
		return "custom"
	}
	return interviewFields[field]
}

func groupableInterviewField(field string) bool {
	switch interviewFieldType(field) {
	case "enum", "people", "custom":
		return true
	}
	return field == "studentName" || field == "companyName"
}

// interviewFilter parses FIELD:OPERATOR[:VALUE] for conditions without a flag.
func interviewFilter(raw string) (string, string, any, error) {
	parts := strings.SplitN(raw, ":", 3)
	bad := func(expected string) (string, string, any, error) { return "", "", nil, invalid("filter", expected) }
	if len(parts) < 2 || interviewFieldType(parts[0]) == "" || !slices.Contains(interviewOperators, parts[1]) {
		return bad("FIELD:OPERATOR[:VALUE] with a field from interview-registrations fields")
	}
	field, operator, value := parts[0], parts[1], ""
	if len(parts) == 3 {
		value = parts[2]
	}
	people := interviewFieldType(field) == "people"
	if bare := operator == "isEmpty" || operator == "isNotEmpty" || operator == "includesMe"; bare || value == "" {
		if !bare || value != "" || operator == "includesMe" && !people {
			return bad("a value only where the operator " + operator + " takes one")
		}
		return field, operator, nil, nil
	}
	if operator == "in" || operator == "notIn" || operator == "between" || people {
		items, err := list("filter", value, nil)
		if err != nil {
			return "", "", nil, err
		}
		if operator == "between" && (len(items) != 2 || day("filter", items[0]) != nil || day("filter", items[1]) != nil) {
			return bad("between:YYYY-MM-DD,YYYY-MM-DD")
		}
		if people && slices.ContainsFunc(items, func(id string) bool { return !args.UUID(id) }) {
			return bad("user IDs for a people field; find them with interview-registrations people")
		}
		return field, operator, items, nil
	}
	switch operator {
	case "before", "after", "onOrBefore", "onOrAfter":
		if day("filter", value) != nil {
			return bad("a YYYY-MM-DD date for " + operator)
		}
	case "eq", "gt", "lt":
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return bad("a number for " + operator + "; use in for text")
		}
		return field, operator, number, nil
	case "is":
		yes, err := strconv.ParseBool(value)
		if err != nil {
			return bad("is:true or is:false")
		}
		return field, operator, yes, nil
	}
	return field, operator, value, nil
}

func (o *interviewOptions) parseWrite(argv []string) error {
	flags := newFlags()
	job := interviewJob{}
	var ids string
	common := func() {
		flags.StringVar(&o.StudentID, "student-id", "", "")
		flags.StringVar(&ids, "id", "", "")
	}
	evidence := func() {
		flags.StringVar(&o.path, "file", "", "")
		flags.StringVar(&o.AttachmentURL, "attachment-url", "", "")
		flags.StringVar(&o.Timezone, "timezone", interviewZones[0], "")
	}
	common()
	switch o.Action {
	case "register":
		flags.StringVar(&job.Type, "type", "", "")
		flags.StringVar(&job.Company, "company", "", "")
		flags.StringVar(&job.Title, "job-title", "", "")
		flags.StringVar(&job.Link, "job-link", "", "")
		flags.StringVar(&job.Description, "job-description", "", "")
		flags.StringVar(&job.JobType, "job-type", "", "")
		flags.StringVar(&job.Location, "location", "", "")
		flags.StringVar(&job.ContractID, "contract-id", "", "")
		flags.StringVar(&job.MentorID, "mentor-id", "", "")
		flags.StringVar(&job.ProxyTeacherID, "proxy-teacher-id", "", "")
		flags.StringVar(&o.Stage, "stage", "", "")
		flags.StringVar(&o.ReceivedAt, "received-at", "", "")
		flags.StringVar(&o.InterviewAt, "interview-at", "", "")
		flags.StringVar(&o.Comments, "comments", "", "")
		evidence()
	case "round":
		flags.StringVar(&o.Round, "round", "", "")
		flags.StringVar(&o.Status, "status", "", "")
		flags.StringVar(&o.InterviewAt, "interview-at", "", "")
		flags.StringVar(&o.Participation, "participation", "", "")
		flags.StringVar(&o.ResultAt, "result-at", "", "")
		flags.StringVar(&o.Reason, "reason", "", "")
		evidence()
	case "offer":
		flags.StringVar(&o.At, "at", "", "")
		evidence()
	case "status":
		flags.StringVar(&o.Status, "status", "", "")
		flags.StringVar(&o.At, "at", "", "")
		flags.StringVar(&o.Reason, "reason", "", "")
		flags.StringVar(&o.Comments, "comments", "", "")
		evidence()
	case "update":
		flags.StringVar(&o.Field, "field", "", "")
		flags.StringVar(&o.Value, "value", "", "")
		flags.BoolVar(&o.Clear, "clear", false, "")
	case "correct-time":
		flags.StringVar(&o.Field, "field", "", "")
		flags.StringVar(&o.At, "at", "", "")
	case "remove":
		flags.BoolVar(&o.WithApplication, "with-application", false, "")
	}
	flags.StringVar(&o.out, "out", "", "")
	flags.StringVar(&o.plan, "plan", "", "")
	flags.BoolVar(&o.confirm, "confirm", false, "")
	if err := parseFlags(flags, argv); err != nil {
		return err
	}
	if o.confirm {
		if o.plan == "" || flags.NFlag() != 2 {
			return clierr.New("INVALID_ARGUMENT", "Submit with exactly --plan FILE --confirm.", 2)
		}
		return nil
	}
	if o.plan != "" || o.out == "" {
		return invalid("out", "a new private plan file")
	}
	if o.path != "" && o.AttachmentURL != "" {
		return clierr.New("INVALID_ARGUMENT", "Use either --file or --attachment-url, not both.", 2)
	}
	for option, at := range map[string]*string{"received-at": &o.ReceivedAt, "interview-at": &o.InterviewAt, "result-at": &o.ResultAt, "at": &o.At} {
		if *at == "" {
			continue
		}
		moment, err := time.Parse(time.RFC3339, *at)
		if err != nil {
			return invalid(option, "an RFC3339 time with an offset")
		}
		*at = moment.UTC().Format(time.RFC3339)
	}
	parsed, err := list("id", ids, args.UUID)
	if err != nil {
		return invalid("id", "application IDs")
	}
	for _, id := range parsed {
		if id = strings.ToLower(id); !slices.Contains(o.IDs, id) {
			o.IDs = append(o.IDs, id)
		}
	}
	o.Reason, o.Comments = strings.TrimSpace(o.Reason), strings.TrimSpace(o.Comments)
	if job != (interviewJob{}) {
		job.Company, job.Title = strings.TrimSpace(job.Company), strings.TrimSpace(job.Title)
		job.Link, job.Description = strings.TrimSpace(job.Link), strings.TrimSpace(job.Description)
		job.Location = strings.TrimSpace(job.Location)
		o.Job = &job
	}
	return o.check()
}

// check validates one write. Plans pass through it again before their IDs
// become request paths.
func (r interviewRequest) check() error {
	err := firstError(uuid("student-id", r.StudentID, true), prose("reason", r.Reason, 1000), prose("comments", r.Comments, 5000),
		webURL("attachment-url", r.AttachmentURL))
	if err != nil {
		return err
	}
	if slices.Contains([]string{"register", "round", "offer", "status"}, r.Action) {
		if err = required("timezone", r.Timezone, interviewZones); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(r.IDs, func(id string) bool { return !args.UUID(id) }) {
		return invalid("id", "an application ID")
	}
	if r.Action == "remove" {
		if len(r.IDs) == 0 || len(r.IDs) > 20 {
			return invalid("id", "1 to 20 application IDs of the same student")
		}
		return nil
	}
	if len(r.IDs) > 1 || len(r.IDs) == 0 && r.Action != "register" {
		return invalid("id", "one application ID")
	}
	need := func(option, value string) error {
		if value == "" {
			return invalid(option, "an RFC3339 time with an offset")
		}
		return nil
	}
	switch r.Action {
	case "register":
		if err = firstError(required("stage", r.Stage, interviewStages), need("received-at", r.ReceivedAt)); err != nil {
			return err
		}
		isRound := slices.Contains(interviewRounds, r.Stage)
		if isRound != (r.InterviewAt != "") {
			return invalid("interview-at", "the interview time exactly when --stage is a round")
		}
		if isRound && r.InterviewAt < r.ReceivedAt {
			return invalid("interview-at", "a time that is not before --received-at")
		}
		return r.checkJob()
	case "round":
		if err = firstError(required("round", r.Round, interviewRounds), oneOf("status", r.Status, interviewRoundStatuses),
			oneOf("participation", r.Participation, []string{"yes", "no", "pending", "clear"})); err != nil {
			return err
		}
		if r.Participation == "pending" && r.Round != interviewRounds[0] {
			return invalid("participation", "pending only for first_interview")
		}
		if r.Status == "" && r.InterviewAt == "" && r.Participation == "" && r.ResultAt == "" {
			return clierr.New("INVALID_ARGUMENT", "Give the round a --status, --interview-at, --participation or --result-at.", 2)
		}
	case "offer":
		return need("at", r.At)
	case "status":
		return firstError(required("status", r.Status, interviewChangeStatuses), need("at", r.At))
	case "update":
		if interviewFieldType(r.Field) == "" {
			return invalid("field", "a field from interview-registrations fields")
		}
		if r.Clear == (r.Value != "") {
			return clierr.New("INVALID_ARGUMENT", "Use either --value or --clear.", 2)
		}
		return prose("value", r.Value, 5000)
	case "correct-time":
		return firstError(required("field", r.Field, interviewMilestones), need("at", r.At))
	}
	return nil
}

func (r interviewRequest) checkJob() error {
	j := r.Job
	if j == nil {
		if len(r.IDs) == 0 {
			return clierr.New("INVALID_ARGUMENT", "Give --id to register an existing application, or --type, --company, --job-title and a job link or description for a new one.", 2)
		}
		return nil
	}
	if len(r.IDs) == 1 && r.Key == "" {
		return clierr.New("INVALID_ARGUMENT", "--id registers an existing application as it is. Leave out the job options, or leave out --id to create a new application.", 2)
	}
	if err := firstError(required("type", j.Type, applicationTypes), text("company", j.Company, 300), text("job-title", j.Title, 300),
		webURL("job-link", j.Link), prose("job-description", j.Description, 20000), oneOf("job-type", j.JobType, interviewJobTypes),
		text("location", j.Location, 255), uuid("contract-id", j.ContractID, j.Type != "direct"),
		uuid("mentor-id", j.MentorID, j.Type == "referral"), uuid("proxy-teacher-id", j.ProxyTeacherID, false)); err != nil {
		return err
	}
	switch {
	case j.Company == "":
		return invalid("company", "the company name")
	case j.Title == "":
		return invalid("job-title", "the job title")
	case j.Link == "" && j.Description == "":
		return invalid("job-link", "a job link, or --job-description when there is none")
	case j.Type == "referral" && j.JobType == "":
		return invalid("job-type", strings.Join(interviewJobTypes, ", "))
	case j.Type != "referral" && j.MentorID != "":
		return invalid("mentor-id", "a mentor only with --type referral")
	case j.Type != "proxy" && j.ProxyTeacherID != "":
		return invalid("proxy-teacher-id", "a proxy teacher only with --type proxy")
	case j.Type == "direct" && j.ContractID != "":
		return invalid("contract-id", "a contract only for proxy, referral or bd")
	}
	return nil
}

func day(option, value string) error {
	if value == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return invalid(option, "YYYY-MM-DD")
	}
	return nil
}

// prose accepts line breaks, unlike text.
func prose(option, value string, max int) error {
	if len([]rune(value)) > max || strings.ContainsRune(value, 0) {
		return invalid(option, fmt.Sprintf("text of at most %d characters", max))
	}
	return nil
}

func webURL(option, value string) error {
	if value == "" {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" || len(value) > 2048 || strings.ContainsAny(value, " \t\r\n") {
		return invalid(option, "an http or https URL")
	}
	return nil
}

func canonical(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

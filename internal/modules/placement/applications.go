package placement

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const statusPath = applicationsWrite + "/{id}/status"

// The lookup reads at most this many pages of a student's applications.
const lookupPages = 50

func parseApplications(argv []string) (app.Invocation, error) {
	if len(argv) == 0 || isHelp(argv[0]) {
		return app.Invocation{}, flag.ErrHelp
	}
	o := options{group: "applications", action: argv[0], query: url.Values{}}
	var err error
	switch o.action {
	case "list":
		err = o.parseApplicationSearch(argv[1:])
	case "history", "emails":
		flags := newFlags()
		flags.StringVar(&o.id, "id", "", "")
		if err = parseFlags(flags, argv[1:]); err == nil {
			err = uuid("id", o.id, true)
		}
	case "schema":
		if err = parseFlags(newFlags(), argv[1:]); err == nil {
			return local(func() (any, error) { return catalog.PlacementRequestBody(http.MethodPatch, statusPath) }), nil
		}
	case "status":
		err = o.parseStatusChange(argv[1:])
	case "rollback":
		flags := newFlags()
		o.applicationFlags(flags)
		flags.StringVar(&o.reason, "reason", "", "")
		flags.StringVar(&o.mentorID, "mentor-id", "", "")
		if err = parseFlags(flags, argv[1:]); err == nil {
			err = firstError(o.checkApplicationFlags(), text("reason", o.reason, 500), uuid("mentor-id", o.mentorID, false))
		}
		o.body = map[string]any{}
		if o.reason != "" {
			o.body["rollbackReason"] = o.reason
		}
		if o.mentorID != "" {
			o.body["mentorId"] = o.mentorID
		}
	default:
		return app.Invocation{}, clierr.Argument
	}
	if err != nil {
		return app.Invocation{}, err
	}
	return o.bind(), nil
}

func (o *options) applicationFlags(flags *flag.FlagSet) {
	flags.StringVar(&o.id, "id", "", "")
	flags.StringVar(&o.studentID, "student-id", "", "")
	flags.StringVar(&o.fromStatus, "from-status", "", "")
	flags.BoolVar(&o.confirm, "confirm", false, "")
}

func (o *options) checkApplicationFlags() error {
	return firstError(uuid("id", o.id, true), uuid("student-id", o.studentID, true), oneOf("from-status", o.fromStatus, statuses))
}

func (o *options) parseApplicationSearch(argv []string) error {
	flags := newFlags()
	var status, students, studentName, scope, keyword, company, jobTitle, jobID, mentorID, from, to, dateField,
		zone, sort, order string
	page, size := 1, 20
	flags.StringVar(&o.appType, "type", "", "")
	flags.StringVar(&status, "status", "", "")
	flags.StringVar(&students, "student-id", "", "")
	flags.StringVar(&studentName, "student-name", "", "")
	flags.StringVar(&scope, "scope", "", "")
	flags.StringVar(&keyword, "keyword", "", "")
	flags.StringVar(&company, "company", "", "")
	flags.StringVar(&jobTitle, "job-title", "", "")
	flags.StringVar(&jobID, "job-id", "", "")
	flags.StringVar(&mentorID, "mentor-id", "", "")
	flags.StringVar(&from, "from", "", "")
	flags.StringVar(&to, "to", "", "")
	flags.StringVar(&dateField, "date-field", "", "")
	flags.StringVar(&zone, "timezone", "", "")
	flags.StringVar(&sort, "sort", "", "")
	flags.StringVar(&order, "order", "", "")
	flags.IntVar(&page, "page", 1, "")
	flags.IntVar(&size, "page-size", 20, "")
	flags.BoolVar(&o.full, "full", false, "")
	if err := parseFlags(flags, argv); err != nil {
		return err
	}
	statusList, err1 := list("status", status, func(s string) bool { return slices.Contains(statuses, s) })
	studentList, err2 := list("student-id", students, args.UUID)
	err := firstError(err1, err2, oneOf("type", o.appType, applicationTypes), text("student-name", studentName, 100),
		oneOf("scope", scope, scopes), text("keyword", keyword, 200), text("company", company, 200),
		text("job-title", jobTitle, 200), uuid("mentor-id", mentorID, false), date("from", from), date("to", to),
		oneOf("date-field", dateField, dateFields), oneOf("sort", sort, applicationSort), oneOf("order", order, orders),
		timezone("timezone", zone), paging(o.query, page, size))
	if err == nil && jobID != "" && !externalID.MatchString(jobID) {
		err = invalid("job-id", "a job ID")
	}
	if err != nil {
		return err
	}
	q := o.query
	setIf(q, "applicationType", o.appType)
	if len(statusList) == 1 {
		q.Set("status", statusList[0])
	} else {
		setAll(q, "statuses", statusList)
	}
	setAll(q, "studentId", studentList)
	setIf(q, "studentName", studentName)
	setIf(q, "applicationRecordsScope", scope)
	setIf(q, "keyword", keyword)
	setIf(q, "companyName", company)
	setIf(q, "jobTitle", jobTitle)
	setIf(q, "jobId", jobID)
	setIf(q, "assignedMentorId", mentorID)
	setIf(q, "startDate", from)
	setIf(q, "endDate", to)
	setIf(q, "dateField", dateField)
	setIf(q, "timezone", zone)
	setIf(q, "sortField", sort)
	setIf(q, "sortDirection", order)
	return nil
}

func (o *options) parseStatusChange(argv []string) error {
	flags := newFlags()
	o.applicationFlags(flags)
	var at, comments, contractID, interviewAt, interviewZone, input string
	flags.StringVar(&o.target, "status", "", "")
	flags.StringVar(&at, "time", "", "")
	flags.StringVar(&comments, "comments", "", "")
	flags.StringVar(&contractID, "contract-id", "", "")
	flags.StringVar(&interviewAt, "interview-at", "", "")
	flags.StringVar(&interviewZone, "interview-timezone", "", "")
	flags.StringVar(&input, "input", "", "")
	if err := parseFlags(flags, argv); err != nil {
		return err
	}
	err := firstError(o.checkApplicationFlags(), required("status", o.target, statuses), uuid("contract-id", contractID, false),
		timezone("interview-timezone", interviewZone))
	if err == nil && o.target == "mentor_assigned" {
		err = clierr.New("INVALID_ARGUMENT", "mentor_assigned is set by the mentor or BD assignment flow, not by applications status.", 2)
	}
	if err == nil && (len([]rune(comments)) > 2000 || strings.ContainsRune(comments, 0)) {
		err = invalid("comments", "text of at most 2000 characters")
	}
	if err == nil && (interviewAt == "") != (interviewZone == "") {
		err = invalid("interview-at", "an RFC3339 time together with --interview-timezone")
	}
	if err != nil {
		return err
	}
	o.body = map[string]any{}
	if input != "" {
		if o.body, err = readInput(input); err != nil {
			return err
		}
		schema, err := catalog.PlacementRequestBody(http.MethodPatch, statusPath)
		if err != nil {
			return err
		}
		if err := checkFields(o.body, object(schema).fields("properties")); err != nil {
			return err
		}
	}
	set := func(option, key string, value any) error {
		if value == "" {
			return nil
		}
		if _, exists := o.body[key]; exists {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("Set %s either in --input or with --%s, not both.", key, option), 2)
		}
		o.body[key] = value
		return nil
	}
	for _, value := range []struct{ option, key, value string }{{"time", "time", at}, {"interview-at", "interviewScheduledAt", interviewAt}} {
		if value.value == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, value.value)
		if err != nil {
			return invalid(value.option, "an RFC3339 time with an offset")
		}
		utc := parsed.UTC().Format(time.RFC3339)
		if value.key == "interviewScheduledAt" {
			utc = value.value
		}
		if err := set(value.option, value.key, utc); err != nil {
			return err
		}
	}
	return firstError(set("status", "status", o.target), set("comments", "comments", comments),
		set("contract-id", "contractId", contractID), set("interview-timezone", "interviewTimezone", interviewZone))
}

func timezone(option, value string) error {
	if value == "" {
		return nil
	}
	if _, err := time.LoadLocation(value); err != nil || value == "Local" || !strings.Contains(value, "/") && value != "UTC" {
		return invalid(option, "an IANA time zone such as Asia/Shanghai")
	}
	return nil
}

func (c client) applications(ctx context.Context, o options, decision app.Decision) (any, error) {
	switch o.action {
	case "list":
		var page listPage
		if err := c.get(ctx, applicationsQuery, o.query, &page); err != nil {
			return nil, err
		}
		return page.output("applications", project(page.Data, applicationFields, o.full)), nil
	case "history":
		history, err := c.history(ctx, o.id)
		return map[string]any{"applicationId": o.id, "history": history}, err
	case "emails":
		var result any
		err := c.get(ctx, applicationsQuery+"/"+o.id+"/emails", nil, &result)
		return result, err
	}
	// Roles that see every registration are routed before the lookup, which only finds their own students.
	if o.action == "status" && c.hasRole(interviewSeesAll) && slices.Contains(interviewStatuses, o.target) {
		if err := c.routeInterviewStatus(ctx, o.studentID, o.id, o.target); err != nil {
			return nil, err
		}
	}
	application, err := c.findApplication(ctx, o.studentID, o.id)
	if err != nil {
		return nil, err
	}
	current, _ := application["status"].(string)
	if o.action == "status" && !c.hasRole(interviewSeesAll) && interviewStageChange(current, o.target) {
		if err = c.routeInterviewStatus(ctx, o.studentID, o.id, o.target); err != nil {
			return nil, err
		}
	}
	if o.fromStatus != "" && current != o.fromStatus {
		problem := clierr.New("STALE_APPLICATION", "The application status changed after the preview. Preview again and ask for a new confirmation.", 1)
		problem.LastStatus = current
		return nil, problem
	}
	if o.action == "status" {
		return c.changeStatus(ctx, o, application, current, decision)
	}
	return c.rollback(ctx, o, application, current, decision)
}

func (c client) changeStatus(ctx context.Context, o options, application map[string]any, current string, decision app.Decision) (any, error) {
	kind, _ := application["applicationType"].(string)
	_, hasContract := o.body["contractId"]
	preview := map[string]any{
		"action": "change status", "submitted": false, "application": pick(application, applicationFields),
		"from": current, "to": o.target, "request": o.body,
		// Proxy and referral submissions draw on the student's entitlement.
		"mayConsumeEntitlement": o.target == "submitted" && (kind == "proxy" || kind == "referral"),
		"contractRequired":      o.target == "submitted" && kind == "referral" && !hasContract,
	}
	if interviewStageChange(current, o.target) && c.hasRole(interviewRoles) {
		preview["route"] = "This interview is not among the registrations the signed-in user can open, so its status is changed on the application."
	}
	return decision.Apply(preview, func() (any, error) {
		var result struct {
			Data map[string]any `json:"data"`
		}
		if err := c.write(ctx, http.MethodPatch, applicationsWrite+"/"+o.id+"/status", nil, o.body, &result); err != nil {
			return nil, err
		}
		status, _ := result.Data["status"].(string)
		return map[string]any{"submitted": true, "verified": status == o.target, "from": current,
			"application": pick(result.Data, applicationFields)}, nil
	})
}

func (c client) rollback(ctx context.Context, o options, application map[string]any, current string, decision app.Decision) (any, error) {
	history, err := c.history(ctx, o.id)
	if err != nil {
		return nil, err
	}
	previous := ""
	if n := len(history); n > 0 {
		if last, _ := history[n-1]["newStatus"].(string); last == current {
			previous, _ = history[n-1]["previousStatus"].(string)
		}
	}
	preview := map[string]any{"action": "roll back status", "submitted": false, "application": pick(application, applicationFields),
		"from": current, "to": previous, "request": o.body}
	if previous == "" {
		preview["to"] = "unknown"
	}
	return decision.Apply(preview, func() (any, error) {
		var result map[string]any
		if err := c.write(ctx, http.MethodPatch, applicationsWrite+"/"+o.id+"/rollback", nil, o.body, &result); err != nil {
			return nil, err
		}
		status, _ := result["status"].(string)
		return map[string]any{"submitted": true, "verified": previous != "" && status == previous, "from": current,
			"application": pick(result, applicationFields)}, nil
	})
}

// history returns the status changes in the order they were recorded.
func (c client) history(ctx context.Context, id string) ([]map[string]any, error) {
	var history []map[string]any
	if err := c.get(ctx, applicationsQuery+"/"+id+"/history", nil, &history); err != nil {
		return nil, err
	}
	if history == nil {
		history = []map[string]any{}
	}
	slices.SortStableFunc(history, func(a, b map[string]any) int {
		x, _ := a["changedAt"].(string)
		y, _ := b["changedAt"].(string)
		return strings.Compare(x, y)
	})
	return history, nil
}

// lookupTypes lists the application types to search. Placement managers and
// support counselors see every student's proxy applications, but only when the
// request names that type; without a counselor role they cannot omit it.
func (c client) lookupTypes() []string {
	if !c.hasRole([]string{"placementcounselormanager", "supportcounselor"}) || c.hasRole([]string{"admin"}) {
		return []string{""}
	}
	if c.hasRole([]string{"counselor", "placementcounselor", "partnercounselor", "bd", "mentor"}) {
		return []string{"", "proxy"}
	}
	return []string{"proxy"}
}

// findApplication reads the student's applications because the API has no
// lookup by application ID. It also proves the record belongs to that student.
func (c client) findApplication(ctx context.Context, studentID, id string) (map[string]any, error) {
	for _, kind := range c.lookupTypes() {
		for page := 1; page <= lookupPages; page++ {
			query := url.Values{"studentId": {studentID}, "page": {strconv.Itoa(page)}, "pageSize": {"100"},
				"sortField": {"updatedAt"}, "sortDirection": {"desc"}}
			setIf(query, "applicationType", kind)
			var result listPage
			if err := c.get(ctx, applicationsQuery, query, &result); err != nil {
				return nil, err
			}
			for _, item := range result.Data {
				if item["id"] == id {
					return item, nil
				}
			}
			if len(result.Data) == 0 || page >= result.TotalPages {
				break
			}
		}
	}
	return nil, clierr.New("APPLICATION_NOT_FOUND",
		"This student has no application with this ID that the signed-in user can see. Check both IDs with applications list.", 1)
}

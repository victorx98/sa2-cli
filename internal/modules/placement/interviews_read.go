package placement

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const (
	interviewGrid     = "/api/interview-registration-grid"
	interviewWrite    = "/api/placement/interview-registrations"
	interviewHistory  = "/api/query/placement/interview-registrations"
	studentDirectory  = "/api/students/listOfCounselorView"
	studentContracts  = "/api/contracts/students"
	interviewLookup   = 200 // the largest page of the table
	interviewMaxPages = 50
)

// Roles as sa2-api checks them on the interview registration routes. The rest
// of the staff who may change an application, such as BD and mentors, cannot
// open the registrations and keep using applications status.
var (
	interviewRoles     = []string{"admin", "counselor", "placementcounselor", "placementcounselormanager", "supportcounselor"}
	interviewSeesAll   = []string{"admin", "placementcounselormanager", "supportcounselor"}
	interviewAnswerers = []string{"admin", "counselor", "supportcounselor"}
	interviewRemovers  = []string{"admin", "placementcounselormanager"}
)

func (c client) hasRole(allowed []string) bool {
	return slices.ContainsFunc(c.Identity.Roles, func(role string) bool { return slices.Contains(allowed, strings.ToLower(role)) })
}

func forbidden(message string) error {
	return &api.BusinessError{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: message}
}

func (c client) authorizeInterviews(action string) error {
	if !c.hasRole(interviewRoles) {
		return forbidden("Interview registrations require an SA2 counselor, placement counselor, placement manager, support counselor or administrator.")
	}
	if action == "remove" && !c.hasRole(interviewRemovers) {
		return forbidden("Only administrators and placement managers remove interview registrations.")
	}
	return nil
}

type interviewRound struct {
	Status        *string `json:"status"`
	At            *string `json:"at"`
	Participation *string `json:"participation"`
}

type interviewRow struct {
	ID        string                    `json:"id"`
	StudentID string                    `json:"studentId"`
	Item      map[string]any            `json:"item"`
	Values    map[string]any            `json:"values"`
	Rounds    map[string]interviewRound `json:"rounds"`
}

func (r interviewRow) text(key string) string {
	value, _ := r.Item[key].(string)
	return value
}

type interviewPage struct {
	Rows     []interviewRow   `json:"rows"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Groups   []map[string]any `json:"groups"`
}

// interviewCandidate is one of the student's applications, registered or not.
type interviewCandidate struct {
	ID              string         `json:"id"`
	ApplicationType string         `json:"applicationType"`
	Status          string         `json:"status"`
	CompanyName     *string        `json:"companyName"`
	JobTitle        *string        `json:"jobTitle"`
	JobLink         *string        `json:"jobLink"`
	JobType         *string        `json:"jobType"`
	ContractID      *string        `json:"contractId"`
	Location        *string        `json:"location"`
	CreatedAt       string         `json:"createdAt"`
	ProxyTeacher    map[string]any `json:"proxyTeacher"`
	Registered      bool           `json:"registered"`
	Match           string         `json:"match,omitempty"`
}

func (c client) queryInterviews(ctx context.Context, body map[string]any) (interviewPage, error) {
	var page interviewPage
	err := c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: http.MethodPost, Path: interviewGrid + "/query", Body: body,
		MaxJSONBytes: maxPageBytes, Safety: api.ReadOnly, MissingRoute: notDeployed}, &page)
	if err == nil && page.Rows == nil {
		err = api.ErrInvalidResponse
	}
	return page, err
}

func (c client) interviewCandidates(ctx context.Context, studentID, search, jobLink string, all bool) ([]interviewCandidate, error) {
	query := url.Values{"studentId": {studentID}}
	setIf(query, "q", search)
	setIf(query, "jobLink", jobLink)
	if all {
		query.Set("all", "true")
	}
	var rows []interviewCandidate
	if err := c.get(ctx, interviewGrid+"/candidates", query, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, api.ErrInvalidResponse
	}
	return rows, nil
}

type interviewStudent struct {
	ID     string `json:"id"`
	NameZh string `json:"nameZh"`
	NameEn string `json:"nameEn"`
}

// servedStudent finds the student among those the user serves, or among every
// proxy student for the roles that see all registrations.
func (c client) servedStudent(ctx context.Context, studentID string) (interviewStudent, bool, error) {
	query := url.Values{"studentId": {studentID}, "page": {"1"}, "pageSize": {"1"}}
	if c.hasRole(interviewSeesAll) {
		query.Set("scope", "all")
	}
	var result struct {
		Data []interviewStudent `json:"data"`
	}
	if err := c.get(ctx, studentDirectory, query, &result); err != nil {
		return interviewStudent{}, false, err
	}
	for _, row := range result.Data {
		if strings.EqualFold(row.ID, studentID) {
			return row, true, nil
		}
	}
	return interviewStudent{}, false, nil
}

// studentInterviews returns the student's registrations that the user can open.
// The table has no student filter, so it searches by name, or by the companies
// of the registered applications when the name is not available, and then keeps
// the rows of this student.
func (c client) studentInterviews(ctx context.Context, studentID string, base map[string]any) ([]interviewRow, error) {
	student, _, err := c.servedStudent(ctx, studentID)
	if err != nil {
		return nil, err
	}
	var terms []string
	name := usableName(student.NameEn)
	if other := usableName(student.NameZh); len(other) > len(name) {
		name = other
	}
	if name != "" {
		terms = []string{name}
	} else {
		candidates, err := c.interviewCandidates(ctx, studentID, "", "", true)
		if err != nil {
			return nil, err
		}
		for _, candidate := range candidates {
			if !candidate.Registered {
				continue
			}
			for _, value := range []*string{candidate.CompanyName, candidate.JobTitle} {
				if value != nil && strings.TrimSpace(*value) != "" {
					if term := clip(strings.TrimSpace(*value), 100); !slices.Contains(terms, term) {
						terms = append(terms, term)
					}
					break
				}
			}
		}
	}
	found, seen := []interviewRow{}, map[string]bool{}
	for _, term := range terms {
		for number := 1; ; number++ {
			if number > interviewMaxPages {
				return nil, clierr.New("TOO_MANY_REGISTRATIONS", "Too many registrations match this student's name. Use list with --search and a company instead.", 1)
			}
			body := map[string]any{"timezone": interviewZones[0]}
			for key, value := range base {
				body[key] = value
			}
			body["search"], body["page"], body["pageSize"] = term, number, interviewLookup
			page, err := c.queryInterviews(ctx, body)
			if err != nil {
				return nil, err
			}
			for _, row := range page.Rows {
				if strings.EqualFold(row.StudentID, studentID) && !seen[row.ID] {
					seen[row.ID] = true
					found = append(found, row)
				}
			}
			if len(page.Rows) < interviewLookup || number*interviewLookup >= page.Total {
				break
			}
		}
	}
	return found, nil
}

func usableName(value string) string {
	value = strings.TrimSpace(value)
	if value == "-" {
		return ""
	}
	return clip(value, 100)
}

func clip(value string, max int) string {
	if runes := []rune(value); len(runes) > max {
		return string(runes[:max])
	}
	return value
}

var errNotRegistered = clierr.New("INTERVIEW_REGISTRATION_NOT_FOUND",
	"This student has no interview registration with this application ID that the signed-in user can open. Check it with list --student-id; register the application first if it is not on the list.", 1)

// interview finds one registration the way the user sees it on the web page.
// The write routes do not check whose student it is, so every write starts here.
func (c client) interview(ctx context.Context, studentID, id string) (interviewRow, error) {
	rows, err := c.studentInterviews(ctx, studentID, nil)
	if err != nil {
		return interviewRow{}, err
	}
	for _, row := range rows {
		if strings.EqualFold(row.ID, id) {
			return row, nil
		}
	}
	return interviewRow{}, errNotRegistered
}

// studentApplication finds one of the student's applications whether or not it
// is registered. The candidate list stops at 100, so older ones are read from
// the application list.
func (c client) studentApplication(ctx context.Context, studentID, id string) (interviewCandidate, error) {
	candidates, err := c.interviewCandidates(ctx, studentID, "", "", true)
	if err != nil {
		return interviewCandidate{}, err
	}
	for _, candidate := range candidates {
		if strings.EqualFold(candidate.ID, id) {
			return candidate, nil
		}
	}
	application, err := c.findApplication(ctx, studentID, id)
	if err != nil {
		return interviewCandidate{}, err
	}
	found := interviewCandidate{ID: id}
	found.Status, _ = application["status"].(string)
	found.ApplicationType, _ = application["applicationType"].(string)
	for key, target := range map[string]**string{"companyName": &found.CompanyName, "jobTitle": &found.JobTitle, "jobLink": &found.JobLink, "contractId": &found.ContractID} {
		if value, ok := application[key].(string); ok {
			*target = &value
		}
	}
	if teacher, ok := application["recommendedBy"].(string); ok {
		found.ProxyTeacher = map[string]any{"id": teacher}
	}
	history, err := c.history(ctx, id)
	if err != nil {
		return interviewCandidate{}, err
	}
	found.Registered = slices.ContainsFunc(history, func(row map[string]any) bool {
		status, _ := row["newStatus"].(string)
		return registersInterview(status)
	})
	return found, nil
}

// registersInterview reports whether a status puts an application on the list.
func registersInterview(status string) bool {
	return status != "rejected" && status != "interview_terminated" && slices.Contains(interviewStatuses, status)
}

// mayRegister reports whether an application that is not registered yet belongs
// to the user: a role that sees everything, the student's team, or the proxy
// teacher of the application.
func (c client) mayRegister(ctx context.Context, studentID string, application *interviewCandidate) (bool, error) {
	if c.hasRole(interviewSeesAll) {
		return true, nil
	}
	if application != nil {
		if teacher, _ := application.ProxyTeacher["id"].(string); teacher != "" && strings.EqualFold(teacher, c.Identity.ID) {
			return true, nil
		}
	}
	_, served, err := c.servedStudent(ctx, studentID)
	return served, err
}

// interviewStageChange reports whether a status change records an interview result.
func interviewStageChange(current, target string) bool {
	if target == "rejected" {
		return current != "rejected" && slices.Contains(interviewStatuses, current)
	}
	return slices.Contains(interviewStatuses, target)
}

// routeInterviewStatus keeps one path per person: whoever can record this
// interview in the registrations does it there, where the round, the time and
// the evidence are kept. Others, such as the BD in charge, change the status here.
func (c client) routeInterviewStatus(ctx context.Context, studentID, id, target string) error {
	if !c.hasRole(interviewRoles) {
		return nil
	}
	application, err := c.studentApplication(ctx, studentID, id)
	if err != nil {
		return err
	}
	own := false
	switch {
	case target == "rejected" && !application.Registered:
		// Turned down without an interview: there is nothing to register.
		return nil
	case c.hasRole(interviewSeesAll):
		own = true
	case application.Registered:
		if _, err = c.interview(ctx, studentID, id); err != nil && !errors.Is(err, errNotRegistered) {
			return err
		}
		own = err == nil
	default:
		if own, err = c.mayRegister(ctx, studentID, &application); err != nil {
			return err
		}
	}
	if !own {
		return nil
	}
	use := clierr.New("USE_INTERVIEW_REGISTRATIONS",
		"Record interview results with interview-registrations so that the round, interview time and evidence are kept.", 2)
	use.Details = map[string]any{"registered": application.Registered}
	return use
}

func (c client) readInterviews(ctx context.Context, o interviewOptions) (any, error) {
	if err := c.authorizeInterviews(o.Action); err != nil {
		return nil, err
	}
	switch o.Action {
	case "get":
		row, err := c.interview(ctx, o.StudentID, o.id())
		if err != nil {
			return nil, err
		}
		history, err := c.interviewHistory(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		location := zoneOf(o.zone)
		view := row.view(location)
		view["jobDescription"] = row.Item["jobDescription"]
		return map[string]any{"timezone": o.zone, "registration": view, "history": historyView(history, location)}, nil
	case "candidates":
		rows, err := c.interviewCandidates(ctx, o.StudentID, o.search, o.jobLink, o.all)
		if err != nil {
			return nil, err
		}
		var grade struct {
			Grade *string `json:"grade"`
		}
		if err = c.get(ctx, interviewGrid+"/student-grade", url.Values{"studentId": {o.StudentID}}, &grade); err != nil {
			return nil, err
		}
		return map[string]any{"studentId": o.StudentID, "studentGrade": grade.Grade, "applications": rows}, nil
	case "people":
		people, err := c.interviewPeople(ctx, o.Field)
		if err != nil {
			return nil, err
		}
		matched := []interviewPerson{}
		for _, person := range people {
			if strings.Contains(strings.ToLower(person.Name), strings.ToLower(strings.TrimSpace(o.search))) {
				matched = append(matched, person)
			}
		}
		return map[string]any{"field": o.Field, "people": matched}, nil
	case "fields":
		fields, err := c.interviewTableFields(ctx)
		if err != nil {
			return nil, err
		}
		for i := range fields {
			fields[i].EditWith = editInterviewWith(fields[i])
		}
		return map[string]any{"fields": fields}, nil
	}
	location := zoneOf(o.zone)
	if o.StudentID != "" {
		rows, err := c.studentInterviews(ctx, o.StudentID, o.query)
		if err != nil {
			return nil, err
		}
		return map[string]any{"studentId": o.StudentID, "timezone": o.zone, "registrations": rowViews(rows, location, o.full), "total": len(rows)}, nil
	}
	page, err := c.queryInterviews(ctx, o.query)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"timezone": o.zone, "registrations": rowViews(page.Rows, location, o.full), "total": page.Total,
		"page": page.Page, "pageSize": page.PageSize, "totalPages": (page.Total + max(page.PageSize, 1) - 1) / max(page.PageSize, 1)}
	if _, grouped := o.query["groupBy"]; grouped {
		out["groups"] = page.Groups
	}
	return out, nil
}

type interviewField struct {
	Key      string   `json:"key"`
	Name     string   `json:"name,omitempty"`
	Type     string   `json:"type"`
	Options  []string `json:"options,omitempty"`
	Editable bool     `json:"editable"`
	EditWith string   `json:"editWith,omitempty"`
}

// interviewTableFields includes the fields the team added, which only the
// layout knows.
func (c client) interviewTableFields(ctx context.Context) ([]interviewField, error) {
	var layout struct {
		Fields []interviewField `json:"fields"`
	}
	if err := c.get(ctx, interviewGrid+"/layout", nil, &layout); err != nil {
		return nil, err
	}
	if layout.Fields == nil {
		return nil, api.ErrInvalidResponse
	}
	return layout.Fields, nil
}

// editInterviewWith names the command that changes a field the user may edit.
func editInterviewWith(field interviewField) string {
	switch {
	case field.Key == "status":
		return "status"
	case !field.Editable:
		return ""
	case strings.HasSuffix(field.Key, "InterviewAt") || strings.HasSuffix(field.Key, "Participation"):
		return "round"
	case field.Key == "gotOfferAt":
		return "offer"
	case field.Key == "receiveInterviewTime":
		return "correct-time"
	}
	return "update"
}

type interviewPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c client) interviewPeople(ctx context.Context, field string) ([]interviewPerson, error) {
	var people []interviewPerson
	if err := c.get(ctx, interviewGrid+"/people-options", url.Values{"field": {field}}, &people); err != nil {
		return nil, err
	}
	if people == nil {
		return nil, api.ErrInvalidResponse
	}
	return people, nil
}

// interviewHistory returns the status changes in the order they were recorded.
func (c client) interviewHistory(ctx context.Context, id string) ([]map[string]any, error) {
	var history []map[string]any
	if err := c.get(ctx, interviewHistory+"/"+id+"/history", nil, &history); err != nil {
		return nil, err
	}
	if history == nil {
		return nil, api.ErrInvalidResponse
	}
	slices.SortStableFunc(history, func(a, b map[string]any) int {
		x, _ := a["changedAt"].(string)
		y, _ := b["changedAt"].(string)
		return strings.Compare(x, y)
	})
	return history, nil
}

func zoneOf(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return location
}

// zoned shows a server time in the chosen time zone, with its offset.
func zoned(value any, location *time.Location) any {
	raw, ok := value.(string)
	if !ok {
		return value
	}
	moment, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return moment.In(location).Format(time.RFC3339)
}

// view keeps what is needed to identify and judge a registration.
func (r interviewRow) view(location *time.Location) map[string]any {
	view := map[string]any{"id": r.ID, "studentId": r.StudentID}
	for _, key := range []string{"applicationType", "status", "companyName", "jobTitle", "jobLink", "jobType", "currentInterviewRound", "interviewRemarks"} {
		view[key] = r.Item[key]
	}
	if student, ok := r.Item["student"].(map[string]any); ok {
		view["student"] = pick(student, []string{"nameZh", "nameEn"})
	}
	if mentor, ok := r.Item["mentor"].(map[string]any); ok {
		view["mentor"] = pick(mentor, []string{"id", "nameZh", "nameEn"})
	}
	for _, key := range []string{"submittedAt", "receiveInterviewTime", "gotOfferAt"} {
		view[key] = zoned(r.Item[key], location)
	}
	// The table resolves 当前轮次, OA included, and the team's own fields.
	for key, value := range r.Values {
		if key == "currentInterviewRound" || key == "offerAccepted" || key == "studentGrade" || key == "attachmentCount" ||
			interviewFields[key] == "people" || interviewCustomField.MatchString(key) {
			view[key] = value
		}
	}
	rounds := map[string]any{}
	for name, round := range r.Rounds {
		if round.Status != nil || round.At != nil || round.Participation != nil {
			state := map[string]any{"status": round.Status, "at": nil, "participation": round.Participation}
			if round.At != nil {
				state["at"] = zoned(*round.At, location)
			}
			rounds[name] = state
		}
	}
	view["rounds"] = rounds
	return view
}

func rowViews(rows []interviewRow, location *time.Location, full bool) []any {
	views := make([]any, 0, len(rows))
	for _, row := range rows {
		if full {
			views = append(views, row)
		} else {
			views = append(views, row.view(location))
		}
	}
	return views
}

func historyView(history []map[string]any, location *time.Location) []map[string]any {
	views := make([]map[string]any, 0, len(history))
	for _, row := range history {
		view := map[string]any{"from": row["previousStatus"], "to": row["newStatus"],
			"occurredAt": zoned(row["occurredAt"], location), "recordedAt": zoned(row["changedAt"], location), "origin": row["changeOrigin"]}
		if user, ok := row["changedByUser"].(map[string]any); ok {
			view["recordedBy"] = pick(user, []string{"nameZh", "nameEn"})
		}
		metadata, _ := row["changeMetadata"].(map[string]any)
		for from, to := range map[string]string{"interviewRound": "round", "note": "reason", "comments": "comments"} {
			if value, ok := metadata[from].(string); ok && value != "" {
				view[to] = value
			}
		}
		if removed, _ := metadata["interviewRegistrationRemoved"].(bool); removed {
			view["registrationRemoved"] = true
		}
		reference, _ := metadata["attachmentUrl"].(string)
		if reference == "" {
			reference, _ = metadata["imageUrl"].(string)
		}
		if reference != "" {
			attachment := map[string]any{"type": metadata["attachmentType"], "fileName": metadata["attachmentFileName"]}
			if strings.HasPrefix(reference, "http://") || strings.HasPrefix(reference, "https://") {
				attachment["url"] = reference
			} else {
				attachment["key"] = reference
			}
			view["attachment"] = attachment
		}
		views = append(views, view)
	}
	return views
}

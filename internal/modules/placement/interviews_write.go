package placement

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type interviewPlan struct {
	Request interviewRequest `json:"request"`
	Before  string           `json:"before"`
}

// inspection is the current server state for one write. state is compared
// between preview and confirmation; view explains the preview; body is sent.
type inspection struct {
	state map[string]any
	view  map[string]any
	body  map[string]any
	rows  []interviewRow
}

func staleInterview() error {
	return clierr.New("STALE_INTERVIEW_PLAN", "The registration or the attachment changed after the preview. Preview the operation again.", 1)
}

func interviewRule(code, message string) error { return clierr.New(code, message, 1) }

func interviewPlanKind(action string) string { return "interview-registrations " + action }

func (in inspection) digest() string {
	sum := sha256.Sum256([]byte(canonical(in.state)))
	return hex.EncodeToString(sum[:])
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", clierr.New("INTERNAL_ERROR", "Could not create an identifier.", 1)
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func (c client) previewInterview(ctx context.Context, o interviewOptions) (any, error) {
	if err := c.authorizeInterviews(o.Action); err != nil {
		return nil, err
	}
	r := o.interviewRequest
	if o.path != "" {
		file, content, err := readInterviewFile(o.path)
		if err != nil {
			return nil, err
		}
		clear(content)
		r.File = &file
	}
	var err error
	if r.Key, err = newUUID(); err != nil {
		return nil, err
	}
	created := len(r.IDs) == 0
	if created {
		id, err := newUUID()
		if err != nil {
			return nil, err
		}
		r.IDs = []string{id}
	}
	in, err := c.inspectInterview(ctx, r)
	if err != nil {
		return nil, err
	}
	stored, err := app.PreviewPlan(o.out, interviewPlanKind(r.Action), c.Origin, c.Identity.ID, interviewPlanTTL, interviewPlan{Request: r, Before: in.digest()})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"preview": true, "submitted": false, "action": r.Action, "planFile": o.out, "expiresAt": stored.ExpiresAt}
	maps.Copy(out, in.view)
	return out, nil
}

func (c client) confirmInterview(ctx context.Context, action, path string) (any, error) {
	if err := c.authorizeInterviews(action); err != nil {
		return nil, err
	}
	var p interviewPlan
	err := app.ConfirmPlan(path, interviewPlanKind(action), c.Origin, c.Identity.ID, &p)
	if errors.Is(err, app.ErrStalePlan) || err == nil && (p.Request.Action != action || len(p.Request.IDs) == 0 || p.Request.Key == "" || p.Request.check() != nil) {
		return nil, clierr.New("INVALID_PLAN_FILE", "Use an unexpired plan for this account, origin and command.", 2)
	}
	if err != nil {
		return nil, err
	}
	r := p.Request
	in, err := c.inspectInterview(ctx, r)
	if err != nil {
		return nil, err
	}
	if in.digest() != p.Before {
		return nil, staleInterview()
	}
	return c.submitInterview(ctx, r, in)
}

func (c client) inspectInterview(ctx context.Context, r interviewRequest) (inspection, error) {
	in := inspection{state: map[string]any{}, view: map[string]any{"studentId": r.StudentID}, body: map[string]any{}}
	if attachment := r.attachmentView(); attachment != nil {
		in.view["attachment"] = attachment
	}
	if r.Action == "register" {
		return in, c.inspectRegister(ctx, r, &in)
	}
	location := time.UTC
	if r.Timezone != "" {
		location, in.view["timezone"], in.body["businessTimezone"] = zoneOf(r.Timezone), r.Timezone, r.Timezone
	} else {
		location, in.view["timezone"] = zoneOf(interviewZones[0]), interviewZones[0]
	}
	rows, err := c.studentInterviews(ctx, r.StudentID, nil)
	if err != nil {
		return in, err
	}
	for _, id := range r.IDs {
		index := slices.IndexFunc(rows, func(row interviewRow) bool { return strings.EqualFold(row.ID, id) })
		if index < 0 {
			return in, errNotRegistered
		}
		in.rows = append(in.rows, rows[index])
		in.state[id] = []any{rows[index].Item, rows[index].Values, rows[index].Rounds}
	}
	row := in.rows[0]
	if r.Action != "remove" {
		in.view["registration"] = row.view(location)
	}
	switch r.Action {
	case "round":
		return in, c.inspectRound(r, row, location, &in)
	case "offer":
		return in, inspectOffer(r, row, location, &in)
	case "status":
		return in, inspectInterviewStatus(r, row, location, &in)
	case "update":
		return in, c.inspectCell(ctx, r, row, &in)
	case "correct-time":
		if notFuture(r.At) != nil {
			return in, notFuture(r.At)
		}
		if row.Item[r.Field] == nil {
			return in, interviewRule("INTERVIEW_TIME_NOT_RECORDED", "This registration has no "+r.Field+" to correct yet.")
		}
		in.view["field"], in.view["from"], in.view["to"] = r.Field, zoned(row.Item[r.Field], location), zoned(r.At, location)
		in.body = map[string]any{"field": r.Field, "at": r.At}
	case "remove":
		return in, inspectRemoval(r, location, &in)
	}
	return in, nil
}

// needsEvidence is the server's evidence rule, the same on every web dialog.
func needsEvidence(applicationType, status string) bool {
	if applicationType == "referral" {
		return status == "interviewed" || status == "got_offer"
	}
	return status == "interview_invitation" || status == "assessment_received" || status == "got_offer"
}

func (r interviewRequest) checkEvidence(applicationType, status string) error {
	if needsEvidence(applicationType, status) && !r.hasAttachment() {
		return interviewRule("INTERVIEW_ATTACHMENT_REQUIRED", "A "+applicationType+" application needs a screenshot, document or link as evidence for "+status+". Add --file or --attachment-url.")
	}
	return nil
}

// notFuture allows the same five minutes of clock difference as the server.
func notFuture(at string) error {
	moment, err := time.Parse(time.RFC3339, at)
	if err != nil || moment.After(time.Now().Add(5*time.Minute)) {
		return clierr.New("INVALID_ARGUMENT", "This event cannot be in the future. Give the time it actually happened.", 2)
	}
	return nil
}

// interviewImpact names the billing that SA2 runs when a status is recorded.
func interviewImpact(applicationType, status string) []string {
	impact := []string{}
	if status != "interviewed" && status != "got_offer" {
		return impact
	}
	if applicationType == "proxy" || applicationType == "referral" {
		impact = append(impact, "An application that was created by an interview registration uses one submission entitlement of its contract now, if it has not used it yet.")
	}
	if applicationType == "referral" {
		impact = append(impact, "The referral mentor is credited the fee for this stage.")
	}
	return impact
}

func (c client) inspectRound(r interviewRequest, row interviewRow, location *time.Location, in *inspection) error {
	current := row.Rounds[r.Round]
	recorded := ""
	if current.Status != nil {
		recorded = *current.Status
	}
	status := r.Status
	if status == "" {
		status = recorded
	}
	changed := status != recorded
	if r.Participation != "" {
		if !c.hasRole(interviewAnswerers) {
			return forbidden("Only counselors, support counselors and administrators record whether the student attended.")
		}
		var answer any
		if r.Participation != "clear" {
			answer = r.Participation
		}
		in.body["participation"] = answer
	}
	answerOnly := status == "" && r.Round == interviewRounds[0] && r.Participation != "" && r.InterviewAt == "" && r.ResultAt == ""
	if status == "" && !answerOnly {
		return interviewRule("ROUND_STATUS_REQUIRED", "This round is not recorded yet. Give its --status, such as interview_scheduled or interviewed.")
	}
	latest := -1
	for i, name := range interviewRounds {
		if round := row.Rounds[name]; round.Status != nil || round.At != nil {
			latest = i
		}
	}
	isResult := status == "rejected" || status == "interview_terminated"
	switch {
	case changed && slices.Index(interviewRounds, r.Round) < latest:
		return interviewRule("ROUND_NOT_LATEST", "Only the latest round can change its status. Earlier rounds accept a time or participation.")
	case changed && !isResult && r.InterviewAt == "" && current.At == nil:
		return interviewRule("INTERVIEW_TIME_REQUIRED", "Give the interview time with --interview-at.")
	case !isResult && r.ResultAt != "":
		return invalid("result-at", "a result time only with rejected or interview_terminated")
	case !changed && (r.hasAttachment() || r.Reason != ""):
		return interviewRule("ATTACHMENT_NOT_APPLICABLE", "An attachment or a reason is saved only together with a new status.")
	case changed && status == "interview_terminated" && r.Reason == "":
		return invalid("reason", "why the interview process ended")
	case r.ResultAt != "" && notFuture(r.ResultAt) != nil:
		return notFuture(r.ResultAt)
	}
	after := map[string]any{"status": nil, "at": nil, "participation": current.Participation}
	if status != "" {
		after["status"] = status
	}
	if current.At != nil {
		after["at"] = zoned(*current.At, location)
	}
	if r.InterviewAt != "" {
		in.body["interviewAt"], after["at"] = r.InterviewAt, zoned(r.InterviewAt, location)
	}
	if answer, given := in.body["participation"]; given {
		after["participation"] = answer
	}
	if r.ResultAt != "" {
		in.body["resultAt"], after["resultAt"] = r.ResultAt, zoned(r.ResultAt, location)
	}
	if changed {
		if err := r.checkEvidence(row.text("applicationType"), status); err != nil {
			return err
		}
		in.body["status"] = status
		if r.Reason != "" {
			in.body["reason"], after["reason"] = r.Reason, r.Reason
		}
		in.view["impact"] = interviewImpact(row.text("applicationType"), status)
	}
	in.view["round"] = r.Round
	before := map[string]any{"status": current.Status, "at": nil, "participation": current.Participation}
	if current.At != nil {
		before["at"] = zoned(*current.At, location)
	}
	in.view["from"], in.view["to"] = before, after
	return nil
}

func inspectOffer(r interviewRequest, row interviewRow, location *time.Location, in *inspection) error {
	if err := notFuture(r.At); err != nil {
		return err
	}
	in.body["at"] = r.At
	recorded := row.Item["gotOfferAt"]
	in.view["from"], in.view["to"] = zoned(recorded, location), zoned(r.At, location)
	if recorded != nil {
		in.view["change"] = "corrects the recorded offer"
		return nil
	}
	in.view["change"] = "records the offer"
	in.view["impact"] = interviewImpact(row.text("applicationType"), "got_offer")
	return r.checkEvidence(row.text("applicationType"), "got_offer")
}

func inspectInterviewStatus(r interviewRequest, row interviewRow, location *time.Location, in *inspection) error {
	current := row.text("status")
	switch {
	case current == r.Status:
		return interviewRule("INTERVIEW_STATUS_UNCHANGED", "The application already has this status. Use round, offer or correct-time to correct its time.")
	case r.Status == "interview_terminated" && r.Reason == "":
		return invalid("reason", "why the interview process ended")
	case notFuture(r.At) != nil:
		return notFuture(r.At)
	}
	in.body["status"], in.body["businessOccurredAt"] = r.Status, r.At
	in.view["from"], in.view["to"], in.view["at"] = current, r.Status, zoned(r.At, location)
	if r.Reason != "" {
		in.body["reason"], in.view["reason"] = r.Reason, r.Reason
	}
	if r.Comments != "" {
		in.body["comments"], in.view["comments"] = r.Comments, r.Comments
	}
	return r.checkEvidence(row.text("applicationType"), r.Status)
}

func (c client) inspectCell(ctx context.Context, r interviewRequest, row interviewRow, in *inspection) error {
	fields, err := c.interviewTableFields(ctx)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(fields, func(field interviewField) bool { return field.Key == r.Field })
	if index < 0 {
		return interviewRule("INTERVIEW_FIELD_NOT_FOUND", "The table has no such field. Run interview-registrations fields.")
	}
	field := fields[index]
	switch with := editInterviewWith(field); {
	case with == "":
		return interviewRule("INTERVIEW_FIELD_NOT_EDITABLE", "The signed-in user cannot change this field.")
	case with != "update":
		return interviewRule("INTERVIEW_FIELD_HAS_COMMAND", "Change this field with interview-registrations "+with+".")
	case slices.Contains([]string{"companyName", "jobTitle", "jobLink", "jobType"}, field.Key) && row.text("applicationType") == "referral":
		return interviewRule("REFERRAL_FOLLOWS_JOB", "A referral takes its job details from the referral job. Change the job instead.")
	case field.Key == "offerAccepted" && !r.Clear && row.Item["gotOfferAt"] == nil:
		return interviewRule("OFFER_REQUIRED", "Record the offer before whether it was accepted.")
	case r.Clear && (field.Key == "companyName" || field.Key == "jobTitle"):
		return invalid("field", "a field that may be empty; the company and the job title may not")
	}
	var value any
	display := any(nil)
	if !r.Clear {
		if value, err = cellValue(field, r.Value); err != nil {
			return err
		}
		display = value
		if field.Type == "people" {
			people, err := c.interviewPeople(ctx, field.Key)
			if err != nil {
				return err
			}
			found := slices.IndexFunc(people, func(person interviewPerson) bool { return strings.EqualFold(person.ID, r.Value) })
			if found < 0 {
				return interviewRule("INTERVIEW_PERSON_NOT_FOUND", "This user cannot be set here. Find the user ID with interview-registrations people.")
			}
			display = people[found]
		}
	}
	current := row.Values[field.Key]
	if field.Key != "offerAccepted" && field.Type != "people" && !interviewCustomField.MatchString(field.Key) {
		current = row.Item[field.Key]
	}
	in.body = map[string]any{"field": field.Key, "value": value}
	in.view["field"], in.view["from"], in.view["to"] = field.Key, current, display
	if field.Name != "" {
		in.view["fieldName"] = field.Name
	}
	return nil
}

func cellValue(field interviewField, raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, invalid("value", "a value, or --clear to empty the field")
	}
	if len(field.Options) > 0 && !slices.Contains(field.Options, raw) {
		return nil, invalid("value", strings.Join(field.Options, ", "))
	}
	switch field.Type {
	case "number":
		number, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, invalid("value", "a number")
		}
		return number, nil
	case "boolean":
		yes, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, invalid("value", "true or false")
		}
		return yes, nil
	case "date":
		return raw, day("value", raw)
	case "people":
		return strings.ToLower(raw), uuid("value", raw, true)
	case "url":
		return raw, webURL("value", raw)
	}
	if field.Key == "companyName" || field.Key == "jobTitle" {
		return raw, text("value", raw, 300)
	}
	return raw, nil
}

func inspectRemoval(r interviewRequest, location *time.Location, in *inspection) error {
	views := make([]any, 0, len(in.rows))
	for _, row := range in.rows {
		if kind := row.text("applicationType"); kind != "direct" && kind != "proxy" {
			return interviewRule("REGISTRATION_NOT_REMOVABLE", "Referral and BD applications carry mentor billing, so their registrations cannot be removed.")
		}
		views = append(views, row.view(location))
	}
	in.view["registrations"], in.view["withApplication"] = views, r.WithApplication
	in.view["impact"] = []string{
		"Removes the rounds, OA, offer and evidence recorded for these interviews. The applications stay and return to their status before the interview.",
		"The web page cannot restore a removed registration.",
	}
	if r.WithApplication {
		in.view["impact"] = []string{
			"Deletes the applications together with their interview records, returns the proxy entitlement and removes the Feishu work item.",
			"The web page cannot restore a deleted application.",
		}
	}
	in.body = map[string]any{"applicationIds": r.IDs, "withApplications": r.WithApplication}
	return nil
}

func (c client) inspectRegister(ctx context.Context, r interviewRequest, in *inspection) error {
	location := zoneOf(r.Timezone)
	in.view["timezone"], in.view["stage"], in.view["receivedAt"] = r.Timezone, r.Stage, zoned(r.ReceivedAt, location)
	in.view["applicationId"] = r.id()
	if err := notFuture(r.ReceivedAt); err != nil {
		return err
	}
	in.body = map[string]any{"studentId": r.StudentID, "stage": r.Stage, "businessOccurredAt": r.ReceivedAt, "businessTimezone": r.Timezone}
	if r.InterviewAt != "" {
		in.body["interviewScheduledAt"], in.view["interviewAt"] = r.InterviewAt, zoned(r.InterviewAt, location)
	}
	if r.Comments != "" {
		in.body["comments"], in.view["comments"] = r.Comments, r.Comments
	}
	kind := ""
	if r.Job == nil {
		application, err := c.studentApplication(ctx, r.StudentID, r.id())
		if err != nil {
			return err
		}
		if application.Registered {
			return interviewRule("INTERVIEW_ALREADY_REGISTERED", "This application is already registered. Record the new result with round, offer or status.")
		}
		if err = c.requireMayRegister(ctx, r.StudentID, &application); err != nil {
			return err
		}
		application.Match, kind = "", application.ApplicationType
		in.state["application"], in.view["application"] = application, application
		in.view["change"] = "registers an application the student already has"
	} else {
		if err := c.requireMayRegister(ctx, r.StudentID, nil); err != nil {
			return err
		}
		j := *r.Job
		kind = j.Type
		// The same words and link as the web dialog, so duplicates show before a second application exists.
		similar, err := c.similarApplications(ctx, r.StudentID, j)
		if err != nil {
			return err
		}
		in.state["similar"], in.view["similarApplications"], in.view["job"] = similar, similar, j
		in.view["change"] = "creates a new application and registers its interview"
		for key, value := range map[string]string{"applicationType": j.Type, "companyName": j.Company, "jobTitle": j.Title, "jobLink": j.Link,
			"jobDescription": j.Description, "jobType": j.JobType, "location": j.Location, "contractId": j.ContractID,
			"assignedMentorId": j.MentorID, "proxyTeacherId": j.ProxyTeacherID} {
			if value != "" {
				in.body[key] = value
			}
		}
		if j.ContractID != "" {
			contract, err := c.interviewContract(ctx, r.StudentID, j.ContractID)
			if err != nil {
				return err
			}
			in.view["contract"] = contract
		}
	}
	status := r.Stage
	if slices.Contains(interviewRounds, r.Stage) {
		status = "interview_scheduled"
	} else if kind == "referral" && r.Stage != "got_offer" {
		return interviewRule("REFERRAL_STAGE_NOT_ALLOWED", "Register a referral from an interview round or an offer.")
	}
	in.view["impact"] = interviewImpact(kind, status)
	return r.checkEvidence(kind, status)
}

func (c client) requireMayRegister(ctx context.Context, studentID string, application *interviewCandidate) error {
	may, err := c.mayRegister(ctx, studentID, application)
	if err != nil || may {
		return err
	}
	return forbidden("This student is not served by the signed-in user. The BD or mentor in charge changes the status with applications status.")
}

func (c client) similarApplications(ctx context.Context, studentID string, j interviewJob) ([]interviewCandidate, error) {
	rows, err := c.interviewCandidates(ctx, studentID, clip(j.Company+" "+j.Title, 300), j.Link, true)
	if err != nil {
		return nil, err
	}
	byCompany, err := c.interviewCandidates(ctx, studentID, j.Company, "", true)
	if err != nil {
		return nil, err
	}
	similar, seen := []interviewCandidate{}, map[string]bool{}
	for _, row := range append(rows, byCompany...) {
		if !seen[row.ID] && slices.Contains([]string{"link", "title", "company"}, row.Match) {
			seen[row.ID] = true
			similar = append(similar, row)
		}
	}
	return similar, nil
}

// interviewContract shows the contract a new application is charged to.
func (c client) interviewContract(ctx context.Context, studentID, contractID string) (map[string]any, error) {
	var result struct {
		Data []map[string]any `json:"data"`
	}
	err := c.get(ctx, studentContracts+"/"+studentID+"/with-stats", nil, &result)
	var denied *api.BusinessError
	if errors.As(err, &denied) && denied.Status == http.StatusForbidden {
		// Some roles register interviews without opening contracts; the server still checks the owner.
		return map[string]any{"id": contractID}, nil
	}
	if err != nil {
		return nil, err
	}
	for _, row := range result.Data {
		if id, _ := row["id"].(string); strings.EqualFold(id, contractID) {
			return pick(row, []string{"id", "contractNumber", "productName", "status"}), nil
		}
	}
	return nil, interviewRule("INTERVIEW_CONTRACT_MISMATCH", "This contract does not belong to the student.")
}

func (c client) submitInterview(ctx context.Context, r interviewRequest, in inspection) (any, error) {
	call := api.Call{Safety: api.UnsafeWrite, MissingRoute: notDeployed, Body: in.body, Headers: map[string]string{"X-Idempotency-Key": r.Key}}
	switch r.Action {
	case "register":
		call.Method, call.Path = http.MethodPost, interviewWrite+"/"+r.id()+"/register"
		if r.Job == nil {
			call.Path += "-existing"
		}
	case "round":
		call.Method, call.Path = http.MethodPut, interviewGrid+"/"+r.id()+"/rounds/"+r.Round
	case "offer":
		call.Method, call.Path = http.MethodPut, interviewGrid+"/"+r.id()+"/offer"
	case "status":
		call.Method, call.Path = http.MethodPost, interviewWrite+"/"+r.id()+"/status"
	case "update":
		call.Method, call.Path = http.MethodPatch, interviewGrid+"/"+r.id()+"/cell"
	case "correct-time":
		call.Method, call.Path = http.MethodPatch, interviewGrid+"/"+r.id()+"/milestone"
	case "remove":
		call.Method, call.Path = http.MethodPost, interviewGrid+"/delete"
	}
	key, err := c.attach(ctx, r, in.body)
	if err != nil {
		return nil, err
	}
	err = c.API.Call(ctx, c.Origin, c.Token, call, nil)
	lost := errors.Is(err, api.ErrOutcomeUnknown)
	if err != nil && !lost {
		if key != "" {
			c.discard(ctx, r.id(), key)
		}
		return nil, err
	}
	// Read back even when the response was lost: the registration shows whether the write applied.
	verified, result, readErr := c.verifyInterview(ctx, r, in)
	if readErr != nil || lost && !verified {
		if !lost {
			return map[string]any{"submitted": true, "verified": false, "action": r.Action, "applicationIds": r.IDs}, nil
		}
		problem := clierr.New("PLACEMENT_OUTCOME_UNKNOWN", "The change may have been saved. Read the registration before retrying.", 1)
		problem.Details = map[string]any{"action": r.Action, "studentId": r.StudentID, "applicationIds": r.IDs}
		return nil, problem
	}
	out := map[string]any{"submitted": true, "verified": verified, "action": r.Action}
	maps.Copy(out, result)
	return out, nil
}

func sameMoment(value any, at string) bool {
	raw, ok := value.(string)
	if !ok {
		return false
	}
	a, err1 := time.Parse(time.RFC3339, raw)
	b, err2 := time.Parse(time.RFC3339, at)
	return err1 == nil && err2 == nil && a.Unix() == b.Unix()
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (c client) verifyInterview(ctx context.Context, r interviewRequest, in inspection) (bool, map[string]any, error) {
	if r.Action == "register" {
		return c.verifyRegistration(ctx, r)
	}
	rows, err := c.studentInterviews(ctx, r.StudentID, nil)
	if err != nil {
		return false, nil, err
	}
	find := func(id string) int {
		return slices.IndexFunc(rows, func(row interviewRow) bool { return strings.EqualFold(row.ID, id) })
	}
	if r.Action == "remove" {
		left := []string{}
		for _, id := range r.IDs {
			if find(id) >= 0 {
				left = append(left, id)
			}
		}
		result := map[string]any{"removed": len(r.IDs) - len(left), "notRemoved": left, "withApplication": r.WithApplication}
		if !r.WithApplication && len(left) == 0 {
			// The status an application went back to; not finding it does not change the result.
			returned := map[string]any{}
			for _, id := range r.IDs {
				if application, err := c.studentApplication(ctx, r.StudentID, id); err == nil {
					returned[id] = application.Status
				}
			}
			result["applicationStatus"] = returned
		}
		return len(left) == 0, result, nil
	}
	index := find(r.id())
	if index < 0 {
		return false, nil, errNotRegistered
	}
	row := rows[index]
	applied := false
	switch r.Action {
	case "round":
		round := row.Rounds[r.Round]
		applied = r.Status == "" || deref(round.Status) == r.Status
		applied = applied && (r.InterviewAt == "" || round.At != nil && sameMoment(*round.At, r.InterviewAt))
		if r.Participation == "clear" {
			applied = applied && round.Participation == nil
		} else if r.Participation != "" {
			applied = applied && deref(round.Participation) == r.Participation
		}
	case "offer":
		applied = sameMoment(row.Item["gotOfferAt"], r.At)
	case "status":
		applied = row.text("status") == r.Status
	case "correct-time":
		applied = sameMoment(row.Item[r.Field], r.At)
	case "update":
		applied = sameCell(row.Values[r.Field], in.body["value"])
	}
	location := zoneOf(interviewZones[0])
	if r.Timezone != "" {
		location = zoneOf(r.Timezone)
	}
	return applied, map[string]any{"registration": row.view(location)}, nil
}

func sameCell(got, want any) bool {
	if people, ok := got.([]any); ok {
		if want == nil {
			return len(people) == 0
		}
		if len(people) != 1 {
			return false
		}
		person, _ := people[0].(map[string]any)
		id, _ := person["id"].(string)
		return strings.EqualFold(id, fmt.Sprint(want))
	}
	return canonical(got) == canonical(want) || got != nil && fmt.Sprint(got) == fmt.Sprint(want)
}

// verifyRegistration reads the status history, because an application on a
// contract of another team is not on the user's own list.
func (c client) verifyRegistration(ctx context.Context, r interviewRequest) (bool, map[string]any, error) {
	history, err := c.interviewHistory(ctx, r.id())
	if err != nil {
		return false, nil, err
	}
	applied := slices.ContainsFunc(history, func(row map[string]any) bool {
		metadata, _ := row["changeMetadata"].(map[string]any)
		return metadata["idempotencyKey"] == r.Key
	})
	result := map[string]any{"applicationId": r.id()}
	if row, err := c.interview(ctx, r.StudentID, r.id()); err == nil {
		result["registration"] = row.view(zoneOf(r.Timezone))
	}
	return applied, result, nil
}

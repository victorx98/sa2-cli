package classes

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type meeting struct {
	ID                   string  `json:"id"`
	Topic                string  `json:"topic"`
	MeetingNo            string  `json:"meetingNo"`
	MeetingProvider      string  `json:"meetingProvider"`
	URL                  string  `json:"meetingUrl"`
	Status               string  `json:"status"`
	ScheduleStartTime    *string `json:"scheduleStartTime"`
	ScheduleDurationMins *int    `json:"scheduleDurationMins"`
}

type sessionRecord struct {
	ID                string   `json:"id"`
	ClassID           string   `json:"classId"`
	MentorID          string   `json:"mentorUserId"`
	MentorName        *name    `json:"mentorName"`
	Title             string   `json:"title"`
	Description       *string  `json:"description,omitempty"`
	Status            string   `json:"status"`
	ScheduledAt       *string  `json:"scheduledAt"`
	Duration          *int     `json:"durationMins"`
	CalendarDuration  *int     `json:"calendarDurationMins"`
	ScheduleStartTime *string  `json:"scheduleStartTime"`
	MeetingID         *string  `json:"meetingId"`
	MeetingProvider   *string  `json:"meetingProvider"`
	Meeting           *meeting `json:"meeting,omitempty"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
	Revision          string   `json:"revision,omitempty"`
}

func (r sessionRecord) valid(id string) bool {
	return cliargs.UUID(r.ID) && (id == "" || r.ID == id) && cliargs.UUID(r.ClassID) &&
		cliargs.UUID(r.MentorID) && r.Status != ""
}

func (c client) sessionDetail(ctx context.Context, id string) (sessionRecord, error) {
	var record sessionRecord
	err := c.get(ctx, sessionsPath+"/"+id, nil, &record)
	if err == nil && !record.valid(id) {
		err = api.ErrInvalidResponse
	}
	return record, err
}

type sessionReceipt struct {
	SessionID           string  `json:"sessionId"`
	Status              string  `json:"status,omitempty"`
	Title               *string `json:"title,omitempty"`
	Description         *string `json:"description,omitempty"`
	ScheduledAt         *string `json:"scheduledAt,omitempty"`
	Duration            *int    `json:"durationMins,omitempty"`
	ExternalMeetingSync string  `json:"externalMeetingSync,omitempty"`
	Revision            string  `json:"updatedAt,omitempty"`
}

func (c client) sessions(ctx context.Context, o options, decision app.Decision) (any, error) {
	v := o.values
	id := v["id"]
	switch o.action {
	case "list":
		q := queryValues(v, "class-id", "classId", "mentor-id", "mentorId", "status", "status",
			"page", "page", "page-size", "pageSize")
		var result page[sessionRecord]
		err := c.get(ctx, sessionsPath, q, &result)
		if err == nil && (!result.valid() || slices.ContainsFunc(result.Data, func(r sessionRecord) bool {
			return !r.valid("") || v["class-id"] != "" && r.ClassID != v["class-id"] ||
				v["mentor-id"] != "" && r.MentorID != v["mentor-id"]
		})) {
			err = api.ErrInvalidResponse
		}
		return result, err
	case "get":
		return c.sessionDetail(ctx, id)
	case "wait":
		return c.waitFor(ctx, o)
	}
	if err := c.checkManagementRole(); err != nil {
		return nil, err
	}
	if o.action == "create" {
		return c.createSession(ctx, o, decision)
	}
	return c.changeSession(ctx, o, decision)
}

type sessionChangePlan struct {
	ID       string            `json:"id"`
	ClassID  string            `json:"classId"`
	Revision string            `json:"revision"`
	Changes  map[string]string `json:"changes"`
}

func (c client) changeSession(ctx context.Context, o options, decision app.Decision) (any, error) {
	kind := "class-session-" + o.action
	if decision {
		var planned sessionChangePlan
		err := app.ConfirmPlan(o.values["plan"], kind, c.origin, c.identity.ID, &planned)
		if errors.Is(err, app.ErrStalePlan) {
			return nil, clierr.New("STALE_SESSION", "Use a new preview for this identity, environment and operation.", 1)
		}
		if err != nil {
			return nil, err
		}
		if !cliargs.UUID(planned.ID) || !cliargs.UUID(planned.ClassID) {
			return nil, clierr.Argument
		}
		values := planned.Changes
		if len(values) != len(sessionChangeBody(o.action, values)) {
			return nil, clierr.Argument
		}
		if values == nil {
			values = map[string]string{}
		}
		values["id"], values["out"] = planned.ID, o.values["plan"]
		check := options{resource: "sessions", action: o.action, values: values}
		if err := check.validate(); err != nil {
			return nil, err
		}
		record, err := c.changeTarget(ctx, planned.ID, o.action)
		if err != nil {
			return nil, err
		}
		if record.ClassID != planned.ClassID || record.Revision != planned.Revision {
			return nil, sessionProblem("STALE_SESSION", "The session changed after preview. Create a new preview.", planned.ID, record.Status)
		}
		return c.submitSessionChange(ctx, o.action, values, record)
	}

	record, err := c.changeTarget(ctx, o.values["id"], o.action)
	if err != nil {
		return nil, err
	}
	body := sessionChangeBody(o.action, o.values)
	values := make(map[string]string)
	for _, key := range []string{"title", "start", "duration", "description", "reason"} {
		if value, ok := o.values[key]; ok {
			values[key] = value
		}
	}
	plan, err := app.PreviewPlan(o.values["out"], kind, c.origin, c.identity.ID, 10*time.Minute,
		sessionChangePlan{ID: record.ID, ClassID: record.ClassID, Revision: record.Revision, Changes: values})
	if err != nil {
		return nil, err
	}
	preview := writePreview{Preview: true, Action: "classes sessions " + o.action, ClassID: record.ClassID, Before: record, Changes: body,
		Effects: []string{"SA2 processes meeting changes and applicable notifications asynchronously."}}
	return struct {
		writePreview
		Path      string    `json:"plan"`
		ExpiresAt time.Time `json:"expiresAt"`
	}{preview, o.values["out"], plan.ExpiresAt}, nil
}

func (c client) changeTarget(ctx context.Context, id, action string) (sessionRecord, error) {
	record, err := c.sessionDetail(ctx, id)
	if err != nil {
		return record, err
	}
	if err := c.checkClassCounselor(ctx, record.ClassID); err != nil {
		return record, err
	}
	if record.Status != "scheduled" && !(action == "cancel" && record.Status == "pending_meeting") {
		return record, sessionProblem("CLASS_SESSION_STATE_CONFLICT", "This operation is unavailable for the current session status.", id, record.Status)
	}
	if _, err := time.Parse(time.RFC3339, record.Revision); err != nil {
		return record, clierr.New("CLASSES_API_NOT_DEPLOYED", "This SA2 deployment does not advertise class session revision checks.", 1)
	}
	return record, nil
}

func sessionChangeBody(action string, v map[string]string) map[string]any {
	if action == "cancel" {
		return writeFields(v, "reason", "reason")
	}
	return writeFields(v, "title", "title", "start", "scheduledAt", "duration", "durationMins", "description", "description")
}

func (c client) submitSessionChange(ctx context.Context, action string, v map[string]string, record sessionRecord) (any, error) {
	id := record.ID
	path := sessionsPath + "/" + id
	method := http.MethodPatch
	body := sessionChangeBody(action, v)
	if action == "cancel" {
		method = http.MethodPost
		path += "/cancel"
	}
	var receipt sessionReceipt
	err := c.api.Call(ctx, c.origin, c.token, api.Call{Method: method, Path: path, Body: body,
		Headers: map[string]string{"If-Match": strconv.Quote(record.Revision)}, MissingRoute: errMissingRoute}, &receipt)
	_, parseErr := time.Parse(time.RFC3339, receipt.Revision)
	valid := receipt.SessionID == id && parseErr == nil
	if action == "cancel" {
		valid = valid && receipt.Status == "cancelled"
	} else {
		valid = valid && matchesUpdate(v, receipt.Title, receipt.Description, receipt.ScheduledAt, receipt.Duration)
	}
	receipt.ExternalMeetingSync = "unverified"
	return receipt, checkWrite(err, valid, record.ClassID, id, "Use classes sessions get with the original session ID before retrying.")
}

func matchesUpdate(v map[string]string, title, description, start *string, duration *int) bool {
	if expected, ok := v["title"]; ok && (title == nil || *title != expected) {
		return false
	}
	if expected, ok := v["description"]; ok && (description == nil || *description != expected) {
		return false
	}
	if expected := v["start"]; expected != "" && !sameTime(start, expected) {
		return false
	}
	if expected := v["duration"]; expected != "" && (duration == nil || strconv.Itoa(*duration) != expected) {
		return false
	}
	return true
}

func (c client) createSession(ctx context.Context, o options, decision app.Decision) (any, error) {
	v := o.values
	classID := v["class-id"]
	class, err := c.classDetail(ctx, classID)
	if err != nil {
		return nil, err
	}
	if err := c.checkClassCounselor(ctx, classID); err != nil {
		return nil, err
	}
	mentors, err := c.classMembers(ctx, classID, "mentors")
	if err != nil {
		return nil, err
	}
	mentor, found := findMember(mentors, v["mentor-id"])
	if !found {
		return nil, clierr.New("CLASS_MENTOR_NOT_ASSIGNED", "Choose a mentor assigned to this class.", 1)
	}
	body := writeFields(v, "class-id", "classId", "mentor-id", "mentorId", "title", "title",
		"start", "scheduledAt", "duration", "durationMins", "description", "description")
	if v["duration"] == "" {
		body["durationMins"] = 60
	}
	body["meetingProvider"] = "feishu"
	var availability struct {
		CanSchedule bool `json:"canSchedule"`
	}
	err = c.api.Call(ctx, c.origin, c.token, api.Call{Method: http.MethodPost, Path: sessionsPath + "/preview",
		Body: body, Safety: api.ReadOnly, MissingRoute: errMissingRoute}, &availability)
	if err != nil {
		return nil, err
	}
	if !availability.CanSchedule {
		return nil, api.ErrInvalidResponse
	}
	preview := writePreview{Preview: true, Action: "classes sessions create", ClassID: classID,
		Before: map[string]any{"class": class, "mentor": mentor}, Changes: body,
		Effects: []string{"SA2 reserves the mentor's calendar and creates the Feishu meeting asynchronously."}}
	if class.Type == "internal_hours" || class.Type == "external_hours" {
		preview.Effects = append(preview.Effects, "SA2 holds the enrolled students' mentoring hours for this session.")
	}
	return decision.Apply(preview, func() (any, error) {
		var receipt sessionReceipt
		err := c.submit(ctx, http.MethodPost, sessionsPath, body, &receipt)
		id := receipt.SessionID
		if !cliargs.UUID(id) {
			id = ""
		}
		valid := id != "" && receipt.Status == "pending_meeting" && sameTime(receipt.ScheduledAt, v["start"])
		recovery := "Use classes sessions list with the original class ID and compare the mentor, title and start time before retrying."
		if id != "" {
			recovery = "Use classes sessions get with the returned session ID before retrying."
		}
		return receipt, checkWrite(err, valid, classID, id, recovery)
	})
}

func sessionProblem(code, message, id, status string) error {
	return &clierr.Error{Code: code, Message: message, Exit: 1, SessionID: id, LastStatus: status}
}

func (c client) waitFor(ctx context.Context, o options) (any, error) {
	v := o.values
	id := v["id"]
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	last := ""
	for {
		record, err := c.sessionDetail(ctx, id)
		if ctx.Err() == context.DeadlineExceeded {
			return nil, sessionProblem("CLASS_SESSION_WAIT_TIMEOUT", "Check the same session and meeting state before retrying the write.", id, last)
		}
		if err != nil {
			return nil, err
		}
		last = record.Status
		result, err := meetingProgress(v, record)
		if err != nil || result != nil {
			return result, err
		}
		select {
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded {
				return nil, sessionProblem("CLASS_SESSION_WAIT_TIMEOUT", "Check the same session and meeting state before retrying the write.", id, last)
			}
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

type verifiedSession struct {
	sessionRecord
	ExternalMeetingSync string `json:"externalMeetingSync"`
}

func meetingProgress(v map[string]string, record sessionRecord) (any, error) {
	id, status := record.ID, record.Status
	op := v["for"]
	if (op == "update" || op == "cancel") && !sameTime(&record.Revision, v["revision"]) {
		return nil, sessionProblem("STALE_SESSION", "The session revision changed. Read the current session and follow up on the original change.", id, status)
	}
	if op == "cancel" {
		if status != "cancelled" {
			return nil, sessionProblem("CLASS_SESSION_STATE_CONFLICT", "The expected cancellation is absent.", id, status)
		}
		if record.MeetingID == nil || *record.MeetingID == "" {
			return verifiedSession{record, "no_attached_meeting"}, nil
		}
		if record.Meeting != nil && record.Meeting.Status == "cancelled" {
			return verifiedSession{record, "verified"}, nil
		}
		return nil, nil
	}
	switch status {
	case "pending_meeting":
		return nil, nil
	case "scheduled":
		if record.Meeting == nil || strings.TrimSpace(record.Meeting.URL) == "" ||
			(record.Meeting.Status != "scheduled" && record.Meeting.Status != "active") {
			return nil, nil
		}
		if op != "update" {
			return record, nil
		}
		if matchesUpdate(v, &record.Title, record.Description, record.ScheduledAt, record.CalendarDuration) &&
			matchesUpdate(v, &record.Meeting.Topic, record.Description, record.Meeting.ScheduleStartTime, record.Meeting.ScheduleDurationMins) {
			return verifiedSession{record, "verified"}, nil
		}
		return nil, nil
	case "meeting_failed":
		return nil, sessionProblem("CLASS_MEETING_FAILED", "SA2 could not create the meeting. Check the session before scheduling again.", id, status)
	case "cancelled", "completed", "deleted":
		return nil, sessionProblem("CLASS_SESSION_STATE_CONFLICT", "The session reached a terminal state while waiting for its meeting.", id, status)
	default:
		return nil, api.ErrInvalidResponse
	}
}

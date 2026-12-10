package classes

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const classesPath = "/api/services/classes"
const sessionsPath = "/api/services/class-sessions"

var errMissingRoute = &api.BusinessError{Status: http.StatusNotFound, Code: "CLASSES_API_NOT_DEPLOYED"}

type client struct {
	api      api.Client
	origin   string
	identity api.Identity
	token    []byte
}

type writePreview struct {
	Preview bool           `json:"preview"`
	Action  string         `json:"action"`
	ClassID string         `json:"classId,omitempty"`
	Before  any            `json:"before,omitempty"`
	Changes map[string]any `json:"changes,omitempty"`
	Effects []string       `json:"effects,omitempty"`
}

func (c client) get(ctx context.Context, path string, query url.Values, result any) error {
	return c.api.Call(ctx, c.origin, c.token, api.Call{
		Method: http.MethodGet, Path: path, Query: query, MissingRoute: errMissingRoute,
	}, result)
}

func (c client) submit(ctx context.Context, method, path string, body map[string]any, result any) error {
	call := api.Call{Method: method, Path: path, MissingRoute: errMissingRoute}
	if body != nil {
		call.Body = body
	}
	return c.api.Call(ctx, c.origin, c.token, call, result)
}

func checkWrite(err error, valid bool, classID, sessionID, recovery string) error {
	if errors.Is(err, api.ErrOutcomeUnknown) || err == nil && !valid {
		problem := &clierr.Error{
			Code: "CLASS_WRITE_OUTCOME_UNKNOWN", Exit: 1, SessionID: sessionID,
			Message: "The write may have succeeded. " + recovery,
		}
		if classID != "" {
			problem.Details = map[string]any{"classId": classID}
		}
		return problem
	}
	return err
}

func queryValues(v map[string]string, fields ...string) url.Values {
	q := url.Values{}
	for i := 0; i < len(fields); i += 2 {
		if value, ok := v[fields[i]]; ok {
			q.Set(fields[i+1], value)
		}
	}
	return q
}

func writeFields(v map[string]string, fields ...string) map[string]any {
	body := map[string]any{}
	for i := 0; i < len(fields); i += 2 {
		key := fields[i]
		if value, ok := v[key]; ok {
			switch key {
			case "total-sessions", "duration", "price":
				body[fields[i+1]], _ = strconv.Atoi(value)
			default:
				body[fields[i+1]] = value
			}
		}
	}
	return body
}

type page[T any] struct {
	Data       []T `json:"data"`
	Total      int `json:"total"`
	Page       int `json:"page"`
	PageSize   int `json:"pageSize"`
	TotalPages int `json:"totalPages"`
}

func (p page[T]) valid() bool {
	return p.Data != nil && p.Total >= 0 && p.Page > 0 && p.PageSize > 0 &&
		p.PageSize <= 100 && p.TotalPages > 0 && len(p.Data) <= p.PageSize
}

type classRecord struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Status        string   `json:"status"`
	StartDate     *string  `json:"startDate"`
	EndDate       *string  `json:"endDate"`
	Description   *string  `json:"description,omitempty"`
	TotalSessions int      `json:"totalSessions"`
	Mentors       []member `json:"mentors,omitempty"`
	Counselors    []member `json:"counselors,omitempty"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

func (r classRecord) valid(id string) bool {
	return cliargs.UUID(r.ID) && (id == "" || r.ID == id) && r.Name != "" && r.Type != "" && r.Status != ""
}

func (c client) classDetail(ctx context.Context, id string) (classRecord, error) {
	var record classRecord
	err := c.get(ctx, classesPath+"/"+id, nil, &record)
	if err == nil && !record.valid(id) {
		err = api.ErrInvalidResponse
	}
	return record, err
}

func (c client) role(role string) bool {
	return slices.ContainsFunc(c.identity.Roles, func(actual string) bool { return strings.EqualFold(actual, role) })
}

func (c client) checkManagementRole() error {
	if !c.role("googlereviewplacementcounselor") && (c.role("admin") || c.role("counselor")) {
		return nil
	}
	return clierr.New("FORBIDDEN", "SA2 requires the counselor or admin role for this action.", 1)
}

func (c client) checkClassCounselor(ctx context.Context, classID string) error {
	if c.role("admin") {
		return nil
	}
	roster, err := c.classMembers(ctx, classID, "counselors")
	if err != nil {
		return err
	}
	if _, found := findMember(roster, c.identity.ID); !found {
		return clierr.New("FORBIDDEN", "SA2 requires you to be an assigned counselor of this class.", 1)
	}
	return nil
}

type classReceipt struct {
	ClassID string `json:"classId"`
	Name    string `json:"name,omitempty"`
	Type    string `json:"type,omitempty"`
	Status  string `json:"status"`
}

func (c client) classes(ctx context.Context, o options, decision app.Decision) (any, error) {
	v := o.values
	id := v["id"]
	switch o.action {
	case "list":
		q := queryValues(v, "name", "name", "type", "type", "status", "status", "counselor-id", "counselorId",
			"page", "page", "page-size", "pageSize")
		if o.created {
			q.Set("createdByMe", "true")
		}
		var result page[classRecord]
		err := c.get(ctx, classesPath, q, &result)
		if err == nil && (!result.valid() || slices.ContainsFunc(result.Data, func(r classRecord) bool {
			return !r.valid("")
		})) {
			err = api.ErrInvalidResponse
		}
		return result, err
	case "get":
		return c.classDetail(ctx, id)
	}
	if err := c.checkManagementRole(); err != nil {
		return nil, err
	}
	body := writeFields(v, "name", "name", "type", "type", "start-date", "startDate", "end-date", "endDate",
		"description", "description", "total-sessions", "totalSessions", "status", "status")
	preview := writePreview{Preview: true, Action: "classes " + o.action, ClassID: id, Changes: body}
	if o.action == "create" {
		return decision.Apply(preview, func() (any, error) {
			var receipt classReceipt
			err := c.submit(ctx, http.MethodPost, classesPath, body, &receipt)
			err = checkWrite(err, cliargs.UUID(receipt.ClassID) && receipt.Name == v["name"] &&
				receipt.Type == v["type"] && receipt.Status == "Active", "", "",
				"Use classes list --created-by-me --name with the requested class name before retrying.")
			return receipt, err
		})
	}

	record, err := c.classDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := c.checkClassCounselor(ctx, id); err != nil {
		return nil, err
	}
	preview.Before = record
	if o.action == "set-status" {
		if record.Status == v["status"] {
			return nil, clierr.New("CLASS_STATE_CONFLICT", "The class already has the requested status.", 1)
		}
		return decision.Apply(preview, func() (any, error) {
			var receipt classReceipt
			err := c.submit(ctx, http.MethodPatch, classesPath+"/"+id+"/status", body, &receipt)
			return receipt, checkWrite(err, receipt.ClassID == id && receipt.Status == v["status"], id, "",
				"Use classes get with the original class ID before retrying.")
		})
	}
	if v["start-date"] != "" || v["end-date"] != "" {
		start, end := effectiveDate(v["start-date"], record.StartDate), effectiveDate(v["end-date"], record.EndDate)
		if !start.IsZero() && !end.IsZero() && end.Before(start) {
			return nil, clierr.New("CLASS_DATE_RANGE_INVALID", "The class end date must be on or after the start date.", 1)
		}
	}
	if v["total-sessions"] != "" && (record.Type == "session" || record.Type == "enroll") {
		preview.Effects = []string{"SA2 may resize students' class entitlement holds."}
	}
	return decision.Apply(preview, func() (any, error) {
		var updated classRecord
		err := c.submit(ctx, http.MethodPatch, classesPath+"/"+id, body, &updated)
		valid := updated.valid(id) && (v["name"] == "" || updated.Name == v["name"]) &&
			(v["start-date"] == "" || sameTime(updated.StartDate, v["start-date"])) &&
			(v["end-date"] == "" || sameTime(updated.EndDate, v["end-date"]))
		if description, ok := v["description"]; ok {
			valid = valid && updated.Description != nil && *updated.Description == description
		}
		if total, ok := body["totalSessions"]; ok {
			valid = valid && updated.TotalSessions == total
		}
		return updated, checkWrite(err, valid, id, "", "Use classes get with the original class ID before retrying.")
	})
}

func effectiveDate(update string, existing *string) time.Time {
	if update == "" && existing != nil {
		update = *existing
	}
	date, _ := time.Parse(time.RFC3339, update)
	return date
}

func sameTime(value *string, expected string) bool {
	if value == nil {
		return false
	}
	actual, err := time.Parse(time.RFC3339, *value)
	desired, wantErr := time.Parse(time.RFC3339, expected)
	return err == nil && wantErr == nil && actual.Equal(desired)
}

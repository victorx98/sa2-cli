package gap

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const draftHeader = "X-Gap-Draft-Reset-Version"
const idempotencyHeader = "X-Idempotency-Key"

var missingRoute = &api.BusinessError{Status: http.StatusNotFound, Code: "GAP_API_NOT_DEPLOYED"}
var fieldPath = regexp.MustCompile(`^[A-Za-z0-9_.\[\]-]{1,180}$`)

type client struct{ app.Env }

func run(ctx context.Context, env app.Env, o options, decision app.Decision) (any, error) {
	if !o.role.allowed(env.Identity.Roles) {
		return nil, o.publicError(gapError(http.StatusForbidden, "FORBIDDEN", "This GAP command is unavailable for the signed-in roles."))
	}
	body, err := o.body()
	if err != nil {
		return nil, err
	}
	c := client{env}
	result, err := c.execute(ctx, o, body, decision)
	if err != nil {
		return nil, o.publicError(err)
	}
	return result, nil
}

func (r role) allowed(roles []string) bool {
	hasCounselor := slices.ContainsFunc(roles, func(s string) bool { return strings.EqualFold(s, "counselor") })
	hasAdmin := slices.ContainsFunc(roles, func(s string) bool { return strings.EqualFold(s, "admin") })
	switch r {
	case counselor:
		return hasCounselor
	case admin:
		return hasAdmin
	default:
		return hasCounselor || hasAdmin
	}
}

func gapError(status int, code, message string) *api.BusinessError {
	return &api.BusinessError{Status: status, Code: code, Message: message}
}

func (c client) execute(ctx context.Context, o options, body any, decision app.Decision) (any, error) {
	if o.out != "" {
		if err := destinationAvailable(o.out); err != nil {
			return nil, err
		}
	}
	var current object
	if o.needsRecord() {
		var err error
		current, err = c.record(ctx, o.recordID)
		if err != nil {
			return nil, err
		}
		if err := o.checkRecord(current); err != nil {
			return nil, err
		}
	}

	if o.name == "reports ai-status" {
		return map[string]any{
			"recordId":   o.recordID,
			"resume":     current.child("technical").child("resumeAnalysis"),
			"jobHunting": current.child("jobHunting").child("jobHuntingAnalysis"),
		}, nil
	}
	if o.file != "" {
		return c.sourceUpload(ctx, o, current, decision)
	}
	if o.out != "" {
		return c.download(ctx, o)
	}
	if !o.write {
		return c.request(ctx, o, body)
	}
	preview := o.preview(current, body)
	return decision.Apply(preview, func() (any, error) {
		if o.name == "eval submit" {
			raw, err := c.request(ctx, o, nil)
			if err != nil {
				return nil, err
			}
			var submitted object
			if json.Unmarshal(raw, &submitted) != nil || submitted.text("mentorSubmittedAt") == "" {
				return nil, api.ErrOutcomeUnknown
			}
			return c.generateReport(ctx, o.recordID, true)
		}
		if o.name == "eval generate-report" {
			return c.generateReport(ctx, o.recordID, current.text("mentorSubmittedAt") != "")
		}
		if o.name == "templates delete" {
			err := c.call(ctx, o.call(body), nil, 0)
			return map[string]bool{"deleted": true}, err
		}
		return c.request(ctx, o, body)
	})
}

func (o options) needsRecord() bool {
	return o.draft || o.name == "records delete" || o.name == "eval generate-report" ||
		o.name == "reports ai-status"
}

func (c client) record(ctx context.Context, id string) (object, error) {
	var record object
	call := api.Call{Method: http.MethodGet, Path: records + "/" + id}
	if err := c.call(ctx, call, &record, 0); err != nil {
		return nil, err
	}
	if !strings.EqualFold(record.text("id"), id) || !slices.Contains(recordStatuses, record.text("status")) {
		return nil, api.ErrInvalidResponse
	}
	return record, nil
}

func (o options) checkRecord(record object) error {
	status := record.text("status")
	submitted := record.text("mentorSubmittedAt") != ""
	if o.draft {
		var version int64
		if raw := record["draftResetVersion"]; len(raw) != 0 && (json.Unmarshal(raw, &version) != nil || version < 0) {
			return api.ErrInvalidResponse
		}
		if o.draftVersion != version {
			return gapError(http.StatusConflict, "GAP_DRAFT_RESET_STALE", "Read the record again and review your changes against the current draft version.")
		}
		if submitted && o.name == "eval submit" {
			return gapError(http.StatusConflict, "GAP_RECORD_SECTION_READONLY", "The assessment is already submitted. Use gap eval generate-report to recover report generation.")
		}
		if submitted || status != "pending" && status != "in_progress" {
			return gapError(http.StatusConflict, "GAP_RECORD_SECTION_READONLY", "The assessment draft is no longer open.")
		}
		if o.name == "eval reset" && string(record["canResetDraft"]) != "true" {
			return gapError(http.StatusForbidden, "GAP_RECORD_NOT_OWNED", "The signed-in counselor cannot reset this draft.")
		}
	}
	switch {
	case o.name == "records delete" && status != "pending":
		return gapError(http.StatusConflict, "GAP_RECORD_INVALID_TRANSITION", "Only pending GAP records can be deleted.")
	case o.name == "eval generate-report" && status == "deleted":
		return gapError(http.StatusConflict, "GAP_RECORD_SECTION_READONLY", "The GAP record has been deleted.")
	case o.name == "eval generate-report" && status != "done" && !submitted:
		return gapError(http.StatusBadRequest, "GAP_MENTOR_NOT_SUBMITTED", "Submit the assessment before generating the report.")
	}
	return nil
}

func (o options) preview(current object, body any) map[string]any {
	result := map[string]any{"action": o.name, "submitted": false}
	if o.recordID != "" {
		result["recordId"] = o.recordID
	}
	if current != nil {
		result["recordStatus"] = current.text("status")
	}
	if o.draft {
		result["draftResetVersion"] = o.draftVersion
	}
	if o.templateID != "" {
		result["templateId"] = o.templateID
	}
	if body != nil {
		result["proposed"] = body
	}
	if o.idempotencyKey != "" {
		result["idempotencyKey"] = o.idempotencyKey
		result["allCategories"] = len(o.categoryIDs) == 0
	}
	switch o.name {
	case "reports get":
		result["effect"] = "Read the latest report and create a published snapshot for a finalized record if its report is missing."
	case "reports draft":
		result["effect"] = "Open the report draft and create it if missing."
	case "reports submit", "reports publish":
		result["effect"] = "Publish the report draft and archive the previous published version."
	case "reports refresh-basic-info":
		result["effect"] = "Replace the draft's basic information with the current student profile."
	case "records delete":
		result["effect"] = "Permanently delete the pending GAP record."
	case "templates delete":
		result["effect"] = "Deactivate the template."
	case "eval reset":
		result["effect"] = "Reset the assessment draft and advance its reset version."
	case "eval submit":
		result["effect"] = "Lock the assessment and generate the report."
	case "eval generate-report":
		result["effect"] = "Generate the report or refresh the export of the latest published version."
	}
	return result
}

func (o options) call(body any) api.Call {
	path := strings.NewReplacer("{id}", o.recordID+o.templateID, "{batchId}", o.batchID).Replace(o.path)
	call := api.Call{Method: o.method, Path: path, Query: o.query, Body: body}
	if o.draft {
		call.Headers = map[string]string{draftHeader: strconv.FormatInt(o.draftVersion, 10)}
	}
	if o.idempotencyKey != "" {
		call.Headers = map[string]string{idempotencyHeader: o.idempotencyKey}
	}
	if !o.write {
		call.Safety = api.ReadOnly
	} else if o.method == http.MethodGet {
		call.Safety = api.UnsafeWrite
	}
	return call
}

func (c client) request(ctx context.Context, o options, body any) (json.RawMessage, error) {
	var timeout time.Duration
	switch o.name {
	case "source-report prefill-preview", "eval translate", "eval generate-report",
		"templates create", "templates update", "templates import", "templates generate start":
		timeout = 180 * time.Second
	case "reports resume-ai-upload", "reports job-hunting-ai":
		timeout = 60 * time.Second
	}
	var raw json.RawMessage
	err := c.call(ctx, o.call(body), &raw, timeout)
	if err == nil && string(raw) == "null" {
		if o.write {
			err = api.ErrOutcomeUnknown
		} else {
			err = api.ErrInvalidResponse
		}
	}
	return raw, err
}

func (c client) call(ctx context.Context, call api.Call, dst any, timeout time.Duration) error {
	call.MissingRoute = missingRoute
	call.MaxJSONBytes = maxInputSize
	a := c.API
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
		a.HTTP = a.TransferHTTP()
	}
	err := a.Call(ctx, c.Origin, c.Token, call, dst)
	if errors.Is(err, context.DeadlineExceeded) {
		return api.ErrUnavailable
	}
	return err
}

func (c client) generateReport(ctx context.Context, id string, assessmentSubmitted bool) (any, error) {
	const name = "eval generate-report"
	o := options{operation: operations[name], name: name, recordID: id}
	raw, err := c.request(ctx, o, nil)
	if err != nil {
		problem := o.publicError(err)
		if !assessmentSubmitted {
			return nil, problem
		}
		if e, ok := clierr.Public(problem); ok {
			e.Details["assessmentSubmitted"] = true
			return nil, e
		}
		code, message, exit := "GAP_REPORT_GENERATION_INCOMPLETE", "The assessment is submitted. Read the record before retrying report generation.", 1
		switch {
		case errors.Is(err, api.ErrRejected):
			code, message, exit = "AUTH_REJECTED", "The assessment is submitted. Restore access before checking report generation.", 3
		case errors.Is(err, context.Canceled):
			code, message, exit = "CANCELLED", "The assessment is submitted. Read the record to check report generation.", 130
		}
		e := clierr.New(code, message, exit)
		e.Details = map[string]any{"recordId": id, "assessmentSubmitted": true}
		return nil, e
	}
	var result struct {
		OK     *bool  `json:"ok"`
		Reason string `json:"reason"`
		Record object `json:"record"`
	}
	if json.Unmarshal(raw, &result) != nil || result.OK == nil || !strings.EqualFold(result.Record.text("id"), id) {
		problem := o.unknown()
		if assessmentSubmitted {
			problem.Details["assessmentSubmitted"] = true
		}
		return nil, problem
	}
	if !*result.OK {
		e := clierr.New("GAP_REPORT_GENERATION_FAILED", "Check the report and its export status before retrying generation.", 1)
		e.Details = map[string]any{"recordId": id, "recordStatus": result.Record.text("status")}
		if assessmentSubmitted {
			e.Details["assessmentSubmitted"] = true
		}
		if result.Reason != "" {
			e.Details["reason"] = result.Reason
		}
		return nil, e
	}
	return raw, nil
}

func (o options) unknown() *clierr.Error {
	e := clierr.New("OUTCOME_UNKNOWN", "Check the current record, report or template before submitting again.", 1)
	e.Details = o.target()
	if o.idempotencyKey != "" {
		e.Message = "Retry the same template generation request with its original idempotency key."
		e.Details["idempotencyKey"] = o.idempotencyKey
	}
	return e
}

func (o options) target() map[string]any {
	result := map[string]any{"action": o.name}
	if o.recordID != "" {
		result["recordId"] = o.recordID
	}
	if o.templateID != "" {
		result["templateId"] = o.templateID
	}
	return result
}

func (o options) publicError(err error) error {
	if errors.Is(err, api.ErrOutcomeUnknown) {
		return o.unknown()
	}
	var business *api.BusinessError
	if !errors.As(err, &business) {
		return err
	}
	message := business.Message
	if message == "" {
		message = "SA2 rejected the GAP request."
	}
	e := clierr.New(business.Code, message, 1)
	e.HTTPStatus = business.Status
	e.Details = o.target()
	var fields []string
	for _, field := range business.ValidationFields {
		if fieldPath.MatchString(field) {
			fields = append(fields, field)
		}
	}
	if len(fields) > 0 {
		e.Details["fields"] = fields
		if business.Status == http.StatusBadRequest && business.Code == "API_ERROR" &&
			(o.name == "reports submit" || o.name == "reports publish") {
			e.Code = "GAP_REPORT_DRAFT_INVALID"
		}
	}
	return e
}

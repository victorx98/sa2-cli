package recommletters

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const planTTL = 15 * time.Minute

type writePlan struct {
	Request request         `json:"request"`
	Before  json.RawMessage `json:"before"`
}

// inspection is the current server state for one write. state is compared
// between preview and confirmation; view only explains the preview.
type inspection struct {
	state map[string]any
	view  map[string]any
	body  map[string]any
}

func kind(action string) string { return "recomm-letters " + action }

func jsonValue(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

func sameJSON(a, b json.RawMessage) bool {
	var first, second any
	return json.Unmarshal(a, &first) == nil && json.Unmarshal(b, &second) == nil && reflect.DeepEqual(first, second)
}

func stalePlan() error {
	return clierr.New("STALE_RECOMM_LETTER_PLAN", "The recommendation letters changed after the preview. Preview the operation again.", 1)
}

func (c client) preview(ctx context.Context, o options) (any, error) {
	if err := authorized(c.env, o.Action); err != nil {
		return nil, err
	}
	r := o.request
	if r.Action == "upload" {
		doc, err := inspectDocument(o.path)
		if err != nil {
			return nil, err
		}
		r.File = &doc
	}
	in, err := c.inspect(ctx, r)
	if err != nil {
		return nil, err
	}
	p := writePlan{Request: r, Before: jsonValue(in.state)}
	stored, err := app.PreviewPlan(o.out, kind(r.Action), c.env.Origin, c.env.Identity.ID, planTTL, p)
	if err != nil {
		return nil, err
	}
	output := map[string]any{"preview": true, "submitted": false, "action": r.Action, "planFile": o.out, "expiresAt": stored.ExpiresAt}
	maps.Copy(output, in.view)
	return output, nil
}

func (c client) confirm(ctx context.Context, action, path string) (any, error) {
	if err := authorized(c.env, action); err != nil {
		return nil, err
	}
	var p writePlan
	err := app.ConfirmPlan(path, kind(action), c.env.Origin, c.env.Identity.ID, &p)
	if errors.Is(err, app.ErrStalePlan) || err == nil && !p.Request.valid(action) {
		return nil, clierr.New("INVALID_PLAN_FILE", "Use an unexpired plan for this account, origin and command.", 2)
	}
	if err != nil {
		return nil, err
	}
	r := p.Request
	if action == "upload" {
		current, err := inspectDocument(r.File.Path)
		if err != nil || current != *r.File {
			return nil, stalePlan()
		}
	}
	in, err := c.inspect(ctx, r)
	if err != nil {
		return nil, err
	}
	if !sameJSON(jsonValue(in.state), p.Before) {
		return nil, stalePlan()
	}
	result, err := c.submit(ctx, r, in)
	if errors.Is(err, api.ErrOutcomeUnknown) {
		problem := clierr.New("OUTCOME_UNKNOWN", "The write may have applied. List the student's letters before retrying.", 1)
		problem.Details = map[string]any{"action": action, "studentId": r.StudentID}
		if r.LetterID != "" {
			problem.Details["letterId"] = r.LetterID
		}
		return nil, problem
	}
	return result, err
}

// valid re-checks a stored plan before its IDs become request paths.
func (r request) valid(action string) bool {
	if r.Action != action || !args.UUID(r.StudentID) {
		return false
	}
	needed := fields(action).required
	values := map[string]string{
		"letter-id": r.LetterID, "letter-type-id": r.LetterTypeID, "package-type-id": r.PackageTypeID,
		"contract-id": r.ContractID, "mentor-id": r.MentorID,
	}
	for name, value := range values {
		if slices.Contains(needed, name) && value == "" || value != "" && !args.UUID(value) {
			return false
		}
	}
	return action != "upload" || r.File != nil && r.File.Path != ""
}

func letterView(l letter) map[string]any {
	view := map[string]any{"id": l.ID, "fileName": l.FileName, "letterType": l.LetterType, "packageType": l.PackageType, "serviceType": l.ServiceType, "createdAt": l.CreatedAt}
	if l.billed() {
		view["mentorName"], view["billedAt"], view["contractId"] = l.MentorName, l.BilledAt, l.ContractID
	}
	return view
}

func letterIDs(rows []letter) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, strings.ToLower(row.ID))
	}
	slices.Sort(ids)
	return ids
}

func (c client) inspect(ctx context.Context, r request) (inspection, error) {
	in := inspection{state: map[string]any{}, view: map[string]any{"studentId": r.StudentID}, body: map[string]any{}}
	if r.Action == "upload" {
		return in, c.inspectUpload(ctx, r, &in)
	}
	l, _, err := c.letter(ctx, r.StudentID, r.LetterID)
	if err != nil {
		return in, err
	}
	in.view["letter"] = letterView(l)
	in.state["letterId"], in.state["billed"] = strings.ToLower(l.ID), l.billed()
	if r.Description != "" {
		in.body["description"], in.view["description"] = r.Description, r.Description
	}
	switch r.Action {
	case "bill":
		return in, c.inspectBill(ctx, r, l, &in)
	case "cancel-bill":
		return in, c.inspectCancel(ctx, r, l, &in)
	case "delete":
		if l.billed() {
			return in, rejected("BILLED_RECOMM_LETTER_CANNOT_DELETE", "A billed recommendation letter cannot be deleted. Cancel the billing first.")
		}
	}
	return in, nil
}

func (c client) inspectUpload(ctx context.Context, r request, in *inspection) error {
	tree, err := c.available(ctx, r.StudentID)
	if err != nil {
		return err
	}
	var chosen *letterType
	for i := range tree {
		if tree[i].ParentID == nil && strings.EqualFold(tree[i].ID, r.LetterTypeID) {
			chosen = &tree[i]
		}
	}
	if chosen == nil {
		return rejected("RECOMM_LETTER_TYPE_UNAVAILABLE", "The student's contracts have no remaining entitlement for this letter type, or it is not a top-level letter type. List the available types.")
	}
	var pkg *letterType
	for i := range chosen.Children {
		if strings.EqualFold(chosen.Children[i].ID, r.PackageTypeID) {
			pkg = &chosen.Children[i]
		}
	}
	switch {
	case len(chosen.Children) > 0 && r.PackageTypeID == "":
		return invalid("PACKAGE_TYPE_REQUIRED", "This letter type needs a package type.")
	case r.PackageTypeID != "" && pkg == nil:
		return invalid("PACKAGE_TYPE_NOT_APPLICABLE", "This package type does not belong to the letter type.")
	}
	rows, err := c.letters(ctx, r.StudentID)
	if err != nil {
		return err
	}
	// The current letters let a replayed plan notice a letter an uncertain upload created.
	in.state["letters"] = letterIDs(rows)
	in.state["letterTypeId"], in.state["serviceType"] = strings.ToLower(chosen.ID), chosen.ServiceTypeCode
	in.body["studentUserId"], in.body["letterTypeId"], in.body["serviceType"] = r.StudentID, chosen.ID, chosen.ServiceTypeCode
	in.view["letterType"] = typeRef{ID: chosen.ID, Code: chosen.TypeCode, Name: chosen.TypeName}
	if pkg != nil {
		in.state["packageTypeId"] = strings.ToLower(pkg.ID)
		in.body["packageTypeId"] = pkg.ID
		in.view["packageType"] = typeRef{ID: pkg.ID, Code: pkg.TypeCode, Name: pkg.TypeName}
	}
	in.view["serviceType"] = chosen.ServiceTypeCode
	in.view["file"] = map[string]any{"name": r.File.Name, "size": r.File.Size}
	return nil
}

func (c client) inspectBill(ctx context.Context, r request, l letter, in *inspection) error {
	switch {
	case l.billed():
		return rejected("RECOMM_LETTER_ALREADY_BILLED", "This recommendation letter is already billed.")
	case l.BlockedBy != "":
		return rejected("RECOMM_LETTER_TYPE_ALREADY_BILLED", "Another letter of this type and package is billed. Cancel that billing before billing this letter.")
	}
	k, err := c.contract(ctx, r.StudentID, r.ContractID)
	if err != nil {
		return err
	}
	current, err := c.balance(ctx, r.StudentID, r.ContractID, l.ServiceType)
	if err != nil {
		return err
	}
	if !current.Exists || current.Available < 1 {
		return invalid("INSUFFICIENT_BALANCE", "The contract has no "+l.ServiceType+" entitlement left.")
	}
	m, err := c.activeMentor(ctx, r.MentorID)
	if err != nil {
		return err
	}
	in.state["contractId"], in.state["balance"], in.state["blockedBy"] = strings.ToLower(r.ContractID), current, l.BlockedBy
	in.body["contractId"], in.body["mentorId"] = r.ContractID, r.MentorID
	in.view["contract"], in.view["mentor"] = k, m
	in.view["balanceBefore"], in.view["availableAfter"] = current, current.Available-1
	return nil
}

func (c client) inspectCancel(ctx context.Context, r request, l letter, in *inspection) error {
	if !l.billed() {
		return rejected("RECOMM_LETTER_NOT_BILLED", "This recommendation letter is not billed.")
	}
	if l.ContractID == nil || !args.UUID(*l.ContractID) {
		return api.ErrInvalidResponse
	}
	k, err := c.contract(ctx, r.StudentID, *l.ContractID)
	if err != nil {
		return err
	}
	current, err := c.balance(ctx, r.StudentID, *l.ContractID, l.ServiceType)
	if err != nil {
		return err
	}
	in.state["contractId"], in.state["mentorUserId"], in.state["balance"] = strings.ToLower(*l.ContractID), l.MentorUserID, current
	in.view["refundContract"], in.view["refundQuantity"] = k, 1
	in.view["balanceBefore"], in.view["availableAfter"] = current, current.Available+1
	return nil
}

func (c client) submit(ctx context.Context, r request, in inspection) (any, error) {
	if r.Action == "upload" {
		return c.upload(ctx, r, in)
	}
	call := api.Call{Method: http.MethodPost, Path: base + "/" + r.LetterID + "/" + r.Action, Body: in.body}
	if r.Action == "delete" {
		call = api.Call{Method: http.MethodDelete, Path: base + "/" + r.LetterID}
	}
	err := c.call(ctx, call, nil)
	if err != nil && !errors.Is(err, api.ErrOutcomeUnknown) {
		return nil, err
	}
	// Read back even when the response was lost: the letter shows whether the write applied.
	l, _, readErr := c.letter(ctx, r.StudentID, r.LetterID)
	if r.Action == "delete" {
		var missing *api.BusinessError
		if errors.As(readErr, &missing) && missing.Code == "RECOMM_LETTER_NOT_FOUND" {
			return map[string]any{"submitted": true, "action": r.Action, "letterId": r.LetterID}, nil
		}
		return nil, api.ErrOutcomeUnknown
	}
	if readErr != nil {
		return nil, api.ErrOutcomeUnknown
	}
	applied := !l.billed()
	if r.Action == "bill" {
		applied = l.billed() && l.MentorUserID != nil && strings.EqualFold(*l.MentorUserID, r.MentorID) &&
			l.ContractID != nil && strings.EqualFold(*l.ContractID, r.ContractID)
	}
	if !applied {
		return nil, api.ErrOutcomeUnknown
	}
	result := map[string]any{"submitted": true, "action": r.Action, "letter": l}
	contractID := r.ContractID
	if r.Action == "cancel-bill" {
		contractID, _ = in.state["contractId"].(string)
	}
	if after, err := c.balance(ctx, r.StudentID, contractID, l.ServiceType); err == nil {
		result["balanceAfter"] = after
	}
	return result, nil
}

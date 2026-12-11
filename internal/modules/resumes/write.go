package resumes

import (
	"context"
	"crypto/rand"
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
	Key     string          `json:"idempotencyKey,omitempty"`
}

// inspection is the current server state for one write. state is compared
// between preview and confirmation; view only explains the preview.
type inspection struct {
	state map[string]any
	view  map[string]any
	body  any
	title jobTitle
}

func kind(action string) string { return "resumes " + action }

func invalid(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusBadRequest, Message: message}
}

func noChange(message string) error { return rejected("NO_CHANGE", message) }

func jsonValue(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

func sameJSON(a, b json.RawMessage) bool {
	var first, second any
	return json.Unmarshal(a, &first) == nil && json.Unmarshal(b, &second) == nil && reflect.DeepEqual(first, second)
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
	in, err := c.inspect(ctx, &r)
	if err != nil {
		return nil, err
	}
	p := writePlan{Request: r, Before: jsonValue(in.state)}
	if r.Action == "upload" {
		p.Key = "sa2-cli-" + rand.Text()
	}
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
	in, err := c.inspect(ctx, &r)
	if err != nil {
		return nil, err
	}
	if !sameJSON(jsonValue(in.state), p.Before) {
		return nil, stalePlan()
	}
	result, err := c.submit(ctx, p, in)
	if errors.Is(err, api.ErrOutcomeUnknown) {
		problem := clierr.New("OUTCOME_UNKNOWN", "The write may have applied. Read the same target before retrying.", 1)
		problem.Details = map[string]any{"action": action, "studentId": r.StudentID}
		for key, value := range map[string]string{"resumeId": r.ResumeID, "fileId": r.FileID, "market": r.Market, "jobTitleId": r.JobTitleID} {
			if value != "" {
				problem.Details[key] = value
			}
		}
		return nil, problem
	}
	return result, err
}

func stalePlan() error {
	return clierr.New("STALE_RESUME_PLAN", "The resume data changed after the preview. Preview the operation again.", 1)
}

// valid re-checks a stored plan before its IDs become request paths.
func (r request) valid(action string) bool {
	if r.Action != action || !args.UUID(r.StudentID) {
		return false
	}
	needed := fields(action).required
	values := map[string]string{
		"resume-id": r.ResumeID, "file-id": r.FileID, "contract-id": r.ContractID, "mentor-id": r.MentorID,
		"job-title-id": r.JobTitleID, "new-job-title-id": r.NewJobTitleID, "market": r.Market,
	}
	for name, value := range values {
		if slices.Contains(needed, name) && value == "" {
			return false
		}
		if value != "" && name != "market" && !args.UUID(value) {
			return false
		}
	}
	if !validMarket(action, r.Market) || r.Market == "history" {
		return false
	}
	for _, list := range [][]string{r.Purposes, r.Add, r.Remove} {
		if slices.ContainsFunc(list, func(code string) bool { return !slices.Contains(purposeCodes, code) }) {
			return false
		}
	}
	if slices.Contains(needed, "purposes") && len(r.Purposes) == 0 {
		return false
	}
	return action != "upload" || r.File != nil && r.File.Path != ""
}

func titleView(g group) map[string]string {
	return map[string]string{"jobTitleId": g.JobTitleID, "nameEn": g.NameEn, "nameZh": g.NameZh}
}

func findTab(groups []group, jobTitleID string) *group {
	for i := range groups {
		if strings.EqualFold(groups[i].JobTitleID, jobTitleID) {
			return &groups[i]
		}
	}
	return nil
}

func resumeIDs(g group) []string {
	ids := make([]string, 0, len(g.Resumes))
	for _, f := range g.Resumes {
		ids = append(ids, strings.ToLower(f.ID))
	}
	slices.Sort(ids)
	return ids
}

func (c client) inspect(ctx context.Context, r *request) (inspection, error) {
	switch r.Action {
	case "upload":
		return c.inspectUpload(ctx, r)
	case "jobs add", "jobs replace", "jobs remove":
		return c.inspectTab(ctx, *r)
	case "proxy migrate", "proxy discard-duplicate":
		return c.inspectProxy(ctx, *r)
	}
	loc, err := c.locate(ctx, r.StudentID, r.ResumeID)
	if err != nil {
		return inspection{}, err
	}
	f, g := loc.File, loc.Group
	in := inspection{
		state: map[string]any{"resumeId": strings.ToLower(f.ID), "market": loc.Market, "status": f.Status, "finalPurposes": f.FinalPurposes},
		view:  map[string]any{"studentId": r.StudentID, "market": loc.Market, "jobTitle": titleView(g), "resume": f},
	}
	switch r.Action {
	case "set-final", "cancel-final":
		return in, finalChange(r, loc, &in)
	case "purposes":
		add, remove := difference(r.Add, f.Purposes), intersection(r.Remove, f.Purposes)
		if len(intersection(remove, f.FinalPurposes)) > 0 {
			return in, invalid("CANCEL_FINAL_PURPOSE_FIRST", "Cancel the final status for this purpose first.")
		}
		if len(add)+len(remove) == 0 {
			return in, noChange("The file already has these purposes.")
		}
		in.state["purposes"] = f.Purposes
		in.body = map[string][]string{"add": add, "remove": remove}
		after := append(difference(f.Purposes, remove), add...)
		slices.Sort(after)
		in.view["purposesAfter"] = after
	case "move":
		if loc.Market == r.Market {
			return in, noChange("The file is already in this market.")
		}
		if loc.Market == "history" && f.Status == "final" || g.GroupVersion == "" {
			return in, errNeedsWeb
		}
		if !f.CanChangeMarket {
			return in, rejected("RESUME_MARKET_FINAL", "Only non-final uploaded files can change market.")
		}
		in.state["groupVersion"] = g.GroupVersion
		in.body = map[string]string{"marketCode": r.Market, "expectedGroupVersion": g.GroupVersion}
		in.view["toMarket"] = r.Market
	case "delete":
		if f.Status == "final" || len(f.FinalPurposes) > 0 {
			return in, rejected("RESUME_IS_FINAL", "Cancel the final status before deleting this file.")
		}
		if f.billed() {
			return in, rejected("BILLED_RESUME_CANNOT_DELETE", "Cancel the billing before deleting this file.")
		}
		in.state["billed"] = false
	case "bill":
		return in, c.inspectBill(ctx, *r, f, &in)
	case "cancel-bill":
		if !f.billed() {
			return in, invalid("RESUME_NOT_BILLED", "This resume is not billed.")
		}
		in.state["mentorUserId"], in.state["billedAt"], in.state["contractId"] = f.MentorUserID, f.BilledAt, f.ContractID
		body := map[string]string{"serviceType": "Resume"}
		if r.Description != "" {
			body["description"] = r.Description
			in.view["description"] = r.Description
		}
		in.body = body
		in.view["refundQuantity"] = 1
		if f.ContractID != nil && args.UUID(*f.ContractID) {
			current, err := c.resumeBalance(ctx, r.StudentID, *f.ContractID)
			if err != nil {
				return in, err
			}
			in.view["refundContractId"], in.view["balanceBefore"] = *f.ContractID, current
		}
	case "ats save":
		if loc.Market == "history" || f.Status != "final" || len(f.FinalPurposes) == 0 {
			return in, invalid("RESUME_NOT_FINAL", "Only a current final file can save an ATS score.")
		}
		saved, err := c.savedScore(ctx, f.ID)
		if err != nil {
			return in, err
		}
		in.state["saved"] = saved
		in.view["currentSaved"] = scoreSummary(saved)
	}
	return in, nil
}

func finalChange(r *request, loc located, in *inspection) error {
	f, g := loc.File, loc.Group
	set := r.Action == "set-final"
	if loc.Market == "history" {
		return invalid("RESUME_MARKET_REQUIRED", "Move this file to a market before changing its final status.")
	}
	if g.NeedsWeb || g.GroupVersion == "" {
		return errNeedsWeb
	}
	type holder struct {
		Purpose  string  `json:"purpose"`
		ResumeID *string `json:"resumeId"`
	}
	holders := make([]holder, 0, len(r.Purposes))
	replaces := []map[string]string{}
	for _, purpose := range r.Purposes {
		if set && !slices.Contains(f.Purposes, purpose) {
			return invalid("FINAL_PURPOSE_NOT_APPLICABLE", "Add this purpose to the file before setting it final.")
		}
		if !set && !slices.Contains(f.FinalPurposes, purpose) {
			return invalid("FINAL_PURPOSE_NOT_HELD", "This file is not final for that purpose.")
		}
		h := holder{Purpose: purpose}
		for _, other := range g.Resumes {
			if slices.Contains(other.FinalPurposes, purpose) {
				id := strings.ToLower(other.ID)
				h.ResumeID = &id
				if set && !strings.EqualFold(other.ID, f.ID) {
					replaces = append(replaces, map[string]string{"purpose": purpose, "resumeId": id, "fileName": other.FileName})
				}
			}
		}
		holders = append(holders, h)
	}
	if set && len(difference(r.Purposes, f.FinalPurposes)) == 0 {
		return noChange("The file is already final for these purposes.")
	}
	in.state["groupVersion"], in.state["purposes"], in.state["holders"] = g.GroupVersion, f.Purposes, holders
	in.body = map[string]any{"purposes": r.Purposes, "expectedGroupVersion": g.GroupVersion, "expectedFinals": holders}
	in.view["purposes"] = r.Purposes
	if set {
		in.view["replaces"] = replaces
	}
	return nil
}

func (c client) inspectBill(ctx context.Context, r request, f file, in *inspection) error {
	if f.billed() {
		return rejected("RESUME_ALREADY_BILLED", "This resume is already billed.")
	}
	k, err := c.contract(ctx, r.StudentID, r.ContractID)
	if err != nil {
		return err
	}
	current, err := c.resumeBalance(ctx, r.StudentID, r.ContractID)
	if err != nil {
		return err
	}
	if !current.Exists || current.Available < 1 {
		return invalid("INSUFFICIENT_BALANCE", "The contract has no Resume entitlement left.")
	}
	m, err := c.activeMentor(ctx, r.MentorID)
	if err != nil {
		return err
	}
	in.state["billed"], in.state["contractId"], in.state["balance"] = false, strings.ToLower(r.ContractID), current
	body := map[string]string{"studentId": r.StudentID, "contractId": r.ContractID, "mentorId": r.MentorID, "serviceType": "Resume"}
	if r.Description != "" {
		body["description"] = r.Description
		in.view["description"] = r.Description
	}
	in.body = body
	in.view["contract"], in.view["mentor"] = k, m
	in.view["balanceBefore"], in.view["availableAfter"] = current, current.Available-1
	return nil
}

func scoreSummary(saved *savedScore) any {
	if saved == nil {
		return nil
	}
	var result struct {
		Total    any `json:"total"`
		MaxScore any `json:"maxScore"`
		Risk     any `json:"risk"`
	}
	_ = json.Unmarshal(saved.Result, &result)
	return map[string]any{"total": result.Total, "maxScore": result.MaxScore, "risk": result.Risk, "jobTitle": saved.JobTitle, "checkedAt": saved.CheckedAt, "savedAt": saved.SavedAt}
}

func (c client) inspectTab(ctx context.Context, r request) (inspection, error) {
	groups, err := c.groups(ctx, r.StudentID, r.Market)
	if err != nil {
		return inspection{}, err
	}
	in := inspection{
		state: map[string]any{"market": r.Market, "jobTitleId": strings.ToLower(r.JobTitleID)},
		view:  map[string]any{"studentId": r.StudentID, "market": r.Market},
	}
	source := findTab(groups, r.JobTitleID)
	switch r.Action {
	case "jobs add":
		title, err := c.activeJobTitle(ctx, r.JobTitleID)
		if err != nil {
			return in, err
		}
		if source != nil {
			return in, noChange("This market already shows the job title.")
		}
		hidden, err := c.hiddenIDs(ctx, r.StudentID, r.Market)
		if err != nil {
			return in, err
		}
		restores := slices.Contains(hidden, title.ID)
		in.state["visible"], in.state["hidden"] = false, restores
		in.view["jobTitle"], in.view["restoresHiddenTab"] = title, restores
		return in, nil
	case "jobs replace":
		if source == nil {
			return in, notFound("RESUME_MARKET_JOB_NOT_FOUND", "This market has no tab for that job title.")
		}
		title, err := c.activeJobTitle(ctx, r.NewJobTitleID)
		if err != nil {
			return in, err
		}
		if strings.EqualFold(title.ID, r.JobTitleID) || findTab(groups, title.ID) != nil {
			return in, rejected("RESUME_MANAGEMENT_JOB_IN_USE", "The new job title already has a tab in this market.")
		}
		in.state["resumeIds"], in.state["newJobTitleId"] = resumeIDs(*source), title.ID
		in.body = map[string]string{"jobTitleId": title.ID}
		in.view["from"], in.view["to"], in.view["movesResumes"] = titleView(*source), title, len(source.Resumes)
		return in, nil
	default:
		if source == nil {
			return in, notFound("RESUME_MARKET_JOB_NOT_FOUND", "This market has no tab for that job title.")
		}
		if len(source.Resumes) > 0 {
			return in, rejected("RESUME_MARKET_JOB_NOT_EMPTY", "Move or delete the files in this tab first.")
		}
		in.state["resumeIds"] = []string{}
		in.view["jobTitle"] = titleView(*source)
		return in, nil
	}
}

func (c client) hiddenIDs(ctx context.Context, studentID, market string) ([]string, error) {
	var ids []string
	if err := c.get(ctx, base+"/student/"+studentID+"/markets/"+market+"/jobs/hidden", nil, &ids); err != nil {
		return nil, err
	}
	if ids == nil {
		return nil, api.ErrInvalidResponse
	}
	for i, id := range ids {
		if !args.UUID(id) {
			return nil, api.ErrInvalidResponse
		}
		ids[i] = strings.ToLower(id)
	}
	return ids, nil
}

func (c client) inspectProxy(ctx context.Context, r request) (inspection, error) {
	pf, err := c.proxyFile(ctx, r.StudentID, r.FileID)
	if err != nil {
		return inspection{}, err
	}
	in := inspection{
		state: map[string]any{"fileId": strings.ToLower(pf.ID), "fileName": pf.FileName},
		view:  map[string]any{"studentId": r.StudentID, "file": pf},
	}
	if r.Action == "proxy migrate" {
		title, err := c.activeJobTitle(ctx, r.JobTitleID)
		if err != nil {
			return in, err
		}
		groups, err := c.groups(ctx, r.StudentID, r.Market)
		if err != nil {
			return in, err
		}
		in.body = map[string]any{"marketCode": r.Market, "jobTitleId": title.ID, "purposes": r.Purposes}
		in.view["market"], in.view["jobTitle"], in.view["purposes"] = r.Market, title, r.Purposes
		in.view["addsTab"] = findTab(groups, title.ID) == nil
	}
	return in, nil
}

func difference(first, second []string) []string {
	out := []string{}
	for _, item := range first {
		if !slices.Contains(second, item) {
			out = append(out, item)
		}
	}
	return out
}

func intersection(first, second []string) []string {
	out := []string{}
	for _, item := range first {
		if slices.Contains(second, item) {
			out = append(out, item)
		}
	}
	return out
}

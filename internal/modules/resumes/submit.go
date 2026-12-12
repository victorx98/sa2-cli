package resumes

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/args"
)

// submit sends one confirmed write and reads the target again; a missing
// read-back is reported as an unknown outcome, never as success.
func (c client) submit(ctx context.Context, p writePlan, in inspection) (any, error) {
	r := p.Request
	switch r.Action {
	case "upload":
		return c.upload(ctx, p, in)
	case "jobs add", "jobs replace", "jobs remove":
		return c.submitTab(ctx, r, in)
	case "proxy migrate", "proxy discard-duplicate":
		return c.submitProxy(ctx, r, in)
	}
	call := api.Call{Method: http.MethodPost, Path: base + "/" + r.ResumeID + "/" + r.Action, Body: in.body}
	switch r.Action {
	case "purposes":
		call.Method, call.Path = http.MethodPatch, base+"/student/"+r.StudentID+"/"+r.ResumeID+"/purposes"
	case "move":
		call.Method, call.Path = http.MethodPut, base+"/student/"+r.StudentID+"/"+r.ResumeID+"/market"
	case "delete":
		call.Method, call.Path = http.MethodDelete, base+"/"+r.ResumeID
	case "ats save":
		call.Path = base + "/" + r.ResumeID + "/ats-score/save"
	}
	send := c.call
	if r.Action == "ats save" {
		send = c.slow
	}
	if err := send(ctx, call, nil); err != nil {
		return nil, err
	}
	return c.verify(ctx, r)
}

func (c client) verify(ctx context.Context, r request) (any, error) {
	switch r.Action {
	case "delete":
		_, err := c.locate(ctx, r.StudentID, r.ResumeID)
		var problem *api.BusinessError
		if errors.As(err, &problem) && problem.Code == "RESUME_NOT_FOUND" {
			return map[string]any{"submitted": true, "action": r.Action, "resumeId": r.ResumeID, "deleted": true}, nil
		}
		return nil, api.ErrOutcomeUnknown
	case "ats save":
		saved, err := c.savedScore(ctx, r.ResumeID)
		if err != nil || saved == nil || saved.SavedAt == nil {
			return nil, api.ErrOutcomeUnknown
		}
		return map[string]any{"submitted": true, "action": r.Action, "resumeId": r.ResumeID, "saved": saved}, nil
	}
	loc, err := c.locate(ctx, r.StudentID, r.ResumeID)
	if err != nil {
		return nil, api.ErrOutcomeUnknown
	}
	f := loc.File
	var applied bool
	switch r.Action {
	case "set-final":
		applied = len(difference(r.Purposes, f.FinalPurposes)) == 0
	case "cancel-final":
		applied = len(intersection(r.Purposes, f.FinalPurposes)) == 0
	case "purposes":
		applied = len(difference(r.Add, f.Purposes)) == 0 && len(intersection(r.Remove, f.Purposes)) == 0
	case "move":
		applied = loc.Market == r.Market
	case "bill":
		applied = f.MentorUserID != nil && strings.EqualFold(*f.MentorUserID, r.MentorID) && f.BilledAt != nil
	case "cancel-bill":
		applied = !f.billed()
	}
	if !applied {
		return nil, api.ErrOutcomeUnknown
	}
	result := map[string]any{"submitted": true, "action": r.Action, "market": loc.Market, "jobTitle": titleView(loc.Group), "resume": f}
	contractID := r.ContractID
	if r.Action == "cancel-bill" && f.ContractID != nil && args.UUID(*f.ContractID) {
		contractID = *f.ContractID
	}
	if (r.Action == "bill" || r.Action == "cancel-bill") && contractID != "" {
		// The write is already verified; a failed balance read only omits the extra detail.
		if after, err := c.resumeBalance(ctx, r.StudentID, contractID); err == nil {
			result["balanceAfter"] = after
		}
	}
	return result, nil
}

func (c client) submitTab(ctx context.Context, r request, in inspection) (any, error) {
	path := base + "/student/" + r.StudentID + "/markets/" + r.Market + "/jobs/" + r.JobTitleID
	call := api.Call{Method: http.MethodPut, Path: path}
	switch r.Action {
	case "jobs replace":
		call.Method, call.Body = http.MethodPatch, in.body
	case "jobs remove":
		call.Method = http.MethodDelete
	}
	if err := c.call(ctx, call, nil); err != nil {
		return nil, err
	}
	groups, err := c.groups(ctx, r.StudentID, r.Market)
	if err != nil {
		return nil, api.ErrOutcomeUnknown
	}
	source := findTab(groups, r.JobTitleID)
	result := map[string]any{"submitted": true, "action": r.Action, "studentId": r.StudentID, "market": r.Market}
	switch r.Action {
	case "jobs add":
		if source == nil {
			return nil, api.ErrOutcomeUnknown
		}
		result["tab"] = titleView(*source)
	case "jobs replace":
		target := findTab(groups, r.NewJobTitleID)
		moved, _ := in.state["resumeIds"].([]string)
		if source != nil || target == nil || !slices.Equal(resumeIDs(*target), moved) {
			return nil, api.ErrOutcomeUnknown
		}
		result["tab"] = titleView(*target)
	default:
		if source != nil {
			return nil, api.ErrOutcomeUnknown
		}
		result["removedJobTitleId"] = r.JobTitleID
	}
	return result, nil
}

func (c client) submitProxy(ctx context.Context, r request, in inspection) (any, error) {
	path := base + "/student/" + r.StudentID + "/proxy-materials/" + r.FileID
	if r.Action == "proxy discard-duplicate" {
		if err := c.call(ctx, api.Call{Method: http.MethodDelete, Path: path + "/duplicate"}, nil); err != nil {
			return nil, err
		}
		files, err := c.proxyFiles(ctx, r.StudentID)
		if err != nil || slices.ContainsFunc(files, func(f proxyFile) bool { return strings.EqualFold(f.ID, r.FileID) }) {
			return nil, api.ErrOutcomeUnknown
		}
		return map[string]any{"submitted": true, "action": r.Action, "fileId": r.FileID, "discarded": true}, nil
	}
	var migrated struct {
		ResumeID string `json:"resumeId"`
	}
	if err := c.slow(ctx, api.Call{Method: http.MethodPost, Path: path + "/migrate", Body: in.body}, &migrated); err != nil {
		return nil, err
	}
	if !args.UUID(migrated.ResumeID) {
		return nil, api.ErrOutcomeUnknown
	}
	loc, err := c.locate(ctx, r.StudentID, migrated.ResumeID)
	if err != nil || loc.Market != r.Market || !strings.EqualFold(loc.Group.JobTitleID, r.JobTitleID) {
		return nil, api.ErrOutcomeUnknown
	}
	return map[string]any{"submitted": true, "action": r.Action, "market": loc.Market, "jobTitle": titleView(loc.Group), "resume": loc.File}, nil
}

package studentfiles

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

func kind(action string) string { return "student-files " + action }

func jsonValue(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

func sameJSON(a, b json.RawMessage) bool {
	var first, second any
	return json.Unmarshal(a, &first) == nil && json.Unmarshal(b, &second) == nil && reflect.DeepEqual(first, second)
}

func stalePlan() error {
	return clierr.New("STALE_STUDENT_FILE_PLAN", "The student's files changed after the preview. Preview the operation again.", 1)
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
	var result any
	if action == "upload" {
		result, err = c.upload(ctx, r, in)
	} else {
		result, err = c.remove(ctx, r)
	}
	if errors.Is(err, api.ErrOutcomeUnknown) {
		problem := clierr.New("OUTCOME_UNKNOWN", "The write may have applied. List the student's files before retrying.", 1)
		problem.Details = map[string]any{"action": action, "studentId": r.StudentID}
		if r.FileID != "" {
			problem.Details["fileId"] = r.FileID
		}
		return nil, problem
	}
	return result, err
}

// valid re-checks a stored plan before its IDs become request paths.
func (r request) valid(action string) bool {
	if r.Action != action || !args.UUID(r.StudentID) || r.ContractID != "" && !args.UUID(r.ContractID) {
		return false
	}
	if action == "delete" {
		return args.UUID(r.FileID)
	}
	return typeCode.MatchString(r.Type) && r.File != nil && r.File.Path != ""
}

func fileIDs(rows []file) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, strings.ToLower(row.ID))
	}
	slices.Sort(ids)
	return ids
}

func (c client) inspect(ctx context.Context, r request) (inspection, error) {
	in := inspection{state: map[string]any{}, view: map[string]any{"studentId": r.StudentID}, body: map[string]any{}}
	if r.Action == "delete" {
		f, _, err := c.file(ctx, r.StudentID, r.FileID)
		if err != nil {
			return in, err
		}
		in.state["fileId"] = strings.ToLower(f.ID)
		in.view["file"] = f
		return in, nil
	}
	if message, ok := archived[r.Type]; ok {
		return in, &api.BusinessError{Code: "FILE_TYPE_ARCHIVED", Status: http.StatusConflict, Message: message}
	}
	all, err := c.types(ctx)
	if err != nil {
		return in, err
	}
	i := slices.IndexFunc(all, func(t fileType) bool { return t.Code == r.Type })
	if i < 0 {
		return in, notFound("FILE_TYPE_NOT_FOUND", "No active file type has this code. List the types.")
	}
	t := all[i]
	if t.MaxSizeMb > 0 && float64(r.File.Size) > t.MaxSizeMb*(1<<20) {
		return in, invalid("FILE_TOO_LARGE", "The file is larger than this file type allows.")
	}
	contracts, err := c.contracts(ctx, r.StudentID)
	if err != nil {
		return in, err
	}
	var chosen *contract
	for i := range contracts {
		if strings.EqualFold(contracts[i].ID, r.ContractID) {
			chosen = &contracts[i]
		}
	}
	switch {
	case t.PerContract && len(contracts) > 0 && r.ContractID == "":
		return in, invalid("CONTRACT_REQUIRED", "This file type is filed under a contract. Choose one of the student's contracts.")
	case r.ContractID != "" && (!t.PerContract || len(contracts) == 0):
		return in, invalid("CONTRACT_NOT_APPLICABLE", "This file type belongs to the student, not to a contract.")
	case r.ContractID != "" && chosen == nil:
		return in, notFound("STUDENT_FILE_CONTRACT_MISMATCH", "This contract does not belong to the student.")
	}
	rows, err := c.files(ctx, r.StudentID)
	if err != nil {
		return in, err
	}
	// The current files let a replayed plan notice a file an uncertain upload created.
	in.state["files"], in.state["type"] = fileIDs(rows), t.Code
	in.body["fileTypeCode"], in.body["studentId"], in.body["fileSize"] = t.Code, r.StudentID, r.File.Size
	in.view["type"] = map[string]any{"code": t.Code, "nameZh": t.NameZh, "nameEn": t.NameEn, "visibleToStudent": t.VisibleToStudent, "visibleToMentor": t.VisibleToMentor}
	in.view["file"] = map[string]any{"name": r.File.Name, "size": r.File.Size}
	if chosen != nil {
		in.state["contractId"] = strings.ToLower(chosen.ID)
		in.body["contractId"] = chosen.ID
		in.view["contract"] = chosen
	}
	if r.Description != "" {
		in.body["description"], in.view["description"] = r.Description, r.Description
	}
	return in, nil
}

func (c client) remove(ctx context.Context, r request) (any, error) {
	err := c.call(ctx, api.Call{Method: http.MethodDelete, Path: base + "/" + r.FileID}, nil)
	if err != nil && !errors.Is(err, api.ErrOutcomeUnknown) {
		return nil, err
	}
	// Read back even when the response was lost: the list shows whether the delete applied.
	_, _, readErr := c.file(ctx, r.StudentID, r.FileID)
	var missing *api.BusinessError
	if errors.As(readErr, &missing) && missing.Code == "STUDENT_FILE_NOT_FOUND" {
		return map[string]any{"submitted": true, "action": r.Action, "fileId": r.FileID}, nil
	}
	return nil, api.ErrOutcomeUnknown
}

package talents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type writePlan struct {
	Action, Path, ID, ItemID string
	Body                     map[string]any
	Before                   any
}
type change struct {
	Field      string `json:"field"`
	Old        any    `json:"old"`
	New        any    `json:"new"`
	OldDisplay string `json:"oldDisplay,omitempty"`
	NewDisplay string `json:"newDisplay,omitempty"`
}

var errChanged = clierr.New("TALENT_CHANGED", "The talent changed after preview. Review it and create a new plan.", 1)

func runWrite(ctx context.Context, e app.Env, o options, s spec, path string, raw any, confirm bool) (any, error) {
	kind := "talents:" + o.action
	if !confirm {
		body, _ := raw.(map[string]any)
		before, err := readBefore(ctx, e, o)
		if err != nil {
			return nil, err
		}
		p := writePlan{Action: o.action, Path: path, ID: o.id, ItemID: o.itemID, Body: body, Before: before}
		changes := changesFor(o, before, body)
		if err := enrichChangeLabels(ctx, e, before, changes); err != nil {
			return nil, err
		}
		if _, err := app.PreviewPlan(o.out, kind, e.Origin, e.Identity.ID, 10*time.Minute, p); err != nil {
			return nil, err
		}
		return map[string]any{"submitted": false, "plan": o.out, "expiresInMinutes": 10, "method": s.method, "path": path, "changes": changes, "table": changeTable(changes)}, nil
	}
	var p writePlan
	if err := app.ConfirmPlan(o.plan, kind, e.Origin, e.Identity.ID, &p); err != nil {
		return nil, err
	}
	if p.Action != o.action || p.Path != path || p.ID != o.id || p.ItemID != o.itemID {
		return nil, app.ErrStalePlan
	}
	current, err := readBefore(ctx, e, o)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(current, p.Before) {
		return nil, errChanged
	}
	var result any
	var output any = &result
	if o.action == "work-delete-by-id" {
		output = nil
	}
	err = e.API.Call(ctx, e.Origin, e.Token, api.Call{Method: s.method, Path: path, Body: p.Body}, output)
	if err != nil {
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, clierr.New("TALENT_WRITE_OUTCOME_UNKNOWN", "Check the talent detail before retrying.", 1)
		}
		return nil, err
	}
	return map[string]any{"submitted": true, "result": result}, nil
}
func readBefore(ctx context.Context, e app.Env, o options) (any, error) {
	if o.action == "create" || o.action == "major-create" || o.action == "industry-create" {
		return nil, nil
	}
	if strings.HasPrefix(o.action, "industry-") {
		var raw struct {
			Data []map[string]any `json:"data"`
		}
		err := e.API.Call(ctx, e.Origin, e.Token, api.Call{Method: http.MethodGet, Path: "/api/talents/work/industries", Query: url.Values{"id": {o.id}}}, &raw)
		if err != nil {
			return nil, err
		}
		for _, item := range raw.Data {
			if item["id"] == o.id {
				return item, nil
			}
		}
		return nil, clierr.New("NOT_FOUND", "Industry not found for preview.", 1)
	}
	var detail map[string]any
	err := e.API.Call(ctx, e.Origin, e.Token, api.Call{Method: http.MethodGet, Path: "/api/talents/" + o.id}, &detail)
	if err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, api.ErrInvalidResponse
	}
	switch o.action {
	case "basic":
		return detail["basicInfo"], nil
	case "assessment", "cooperation":
		return detail["assessment"], nil
	case "status":
		return map[string]any{"status": detail["status"]}, nil
	case "contacts":
		return map[string]any{"records": detail["contactRecords"]}, nil
	}
	key := ""
	for prefix, field := range map[string]string{"education-": "educations", "work-": "workExperiences", "highlight-": "highlights", "relative-": "relatives", "preference-": "collaborationPreferences"} {
		if strings.HasPrefix(o.action, prefix) {
			key = field
			break
		}
	}
	if key == "" {
		return nil, api.ErrInvalidResponse
	}
	rows, ok := detail[key].([]any)
	if !ok {
		return nil, api.ErrInvalidResponse
	}
	if strings.HasSuffix(o.action, "-add") {
		return rows, nil
	}
	for _, row := range rows {
		if m, ok := row.(map[string]any); ok && m["id"] == o.itemID {
			return m, nil
		}
	}
	return nil, clierr.New("NOT_FOUND", "Child record not found in talent detail.", 1)
}
func changesFor(o options, before any, body map[string]any) []change {
	if o.action == "industry-delete" {
		old, _ := before.(map[string]any)
		return []change{{Field: "status", Old: old["status"], New: "inactive"}}
	}
	if strings.HasSuffix(o.action, "-delete") || o.action == "work-delete-by-id" {
		old, ok := before.(map[string]any)
		if !ok {
			return []change{{Field: o.action, Old: before, New: "无"}}
		}
		return fieldChanges(old, nil)
	}
	if strings.HasSuffix(o.action, "-add") || o.action == "create" || o.action == "major-create" || o.action == "industry-create" {
		return fieldChanges(nil, body)
	}
	old, _ := before.(map[string]any)
	return fieldChanges(old, body)
}

func fieldChanges(old, next map[string]any) []change {
	source := next
	if source == nil {
		source = old
	}
	keys := make([]string, 0, len(source))
	for k := range source {
		if next == nil && (k == "id" || k == "userId" || k == "selfUserId" || k == "relativeProfileId") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	changes := make([]change, 0, len(keys))
	for _, k := range keys {
		var prev any = "无"
		var updated any = "无"
		if old != nil {
			prev = old[k]
			if _, ok := old[k]; !ok {
				prev = "未返回"
			}
		}
		if next != nil {
			updated = next[k]
		}
		changes = append(changes, change{Field: k, Old: prev, New: updated})
	}
	return changes
}
func changeTable(changes []change) string {
	var b strings.Builder
	b.WriteString("| 字段 | 旧值 | 新值 |\n| --- | --- | --- |")
	for _, c := range changes {
		oldValue, newValue := cell(c.Old), cell(c.New)
		if c.OldDisplay != "" {
			oldValue = cell(c.OldDisplay)
		}
		if c.NewDisplay != "" {
			newValue = cell(c.NewDisplay)
		}
		fmt.Fprintf(&b, "\n| %s | %s | %s |", cell(c.Field), oldValue, newValue)
	}
	return b.String()
}
func cell(v any) string {
	if v == nil {
		return "无"
	}
	if text, ok := v.(string); ok {
		return strings.NewReplacer("|", "\\|", "\r", " ", "\n", " ").Replace(text)
	}
	b, _ := json.Marshal(v)
	return strings.NewReplacer("|", "\\|", "\r", " ", "\n", " ").Replace(string(b))
}

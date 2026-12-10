package reports

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

func (c Client) create(ctx context.Context, cmd Command, decision app.Decision) (any, error) {
	data, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period, Section: "milestones"})
	if err != nil {
		return nil, err
	}
	report := data.(map[string]any)
	if report["id"] != cmd.ReportID {
		return nil, clierr.New("REPORT_ID_MISMATCH", "The report ID does not match the selected student and month.", 1)
	}
	if report["updatedAt"] != cmd.ExpectedUpdatedAt {
		return nil, clierr.New("STALE_REPORT", "Read the current report and review the change again.", 1)
	}
	items, ok := report["monthlyMilestonesSnapshot"].([]any)
	if !ok {
		return nil, api.ErrInvalidResponse
	}
	label := strings.TrimSpace(cmd.Label)
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			return nil, api.ErrInvalidResponse
		}
		if item["label"] == label {
			return nil, clierr.New("MILESTONE_NAME_EXISTS", "The report already has a milestone with this name.", 1)
		}
	}
	after := map[string]any{"label": label, "status": cmd.Status}
	body := map[string]any{"reportPeriod": cmd.Period, "expectedUpdatedAt": cmd.ExpectedUpdatedAt, "label": label, "status": cmd.Status}
	if cmd.Notes != nil {
		after["notes"] = *cmd.Notes
		body["notes"] = *cmd.Notes
	}
	result := map[string]any{"studentId": cmd.StudentID, "reportId": cmd.ReportID, "reportPeriod": cmd.Period, "before": nil, "after": after, "submitted": false}
	return decision.Apply(result, func() (any, error) {
		var updated map[string]any
		err := c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: "POST", Path: "/api/reports/students/" + cmd.StudentID + "/monthly-service-reports/" + cmd.ReportID + "/milestones", Body: body, MissingRoute: errMissingMilestone}, &updated)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, clierr.New("CREATE_OUTCOME_UNKNOWN", "Read the selected report before any further submission.", 1)
		}
		if err != nil {
			return nil, err
		}
		if updated["id"] != cmd.ReportID || updated["studentId"] != cmd.StudentID || updated["reportPeriod"] != cmd.Period {
			return nil, clierr.New("CREATE_OUTCOME_UNKNOWN", "The create response could not be verified. Read the selected report.", 1)
		}
		readback, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period, Section: "milestones"})
		if err != nil {
			return nil, clierr.New("CREATE_VERIFICATION_FAILED", "Readback failed. Read the report before retrying.", 1)
		}
		verified := readback.(map[string]any)
		newItems, ok := verified["monthlyMilestonesSnapshot"].([]any)
		if !ok || verified["id"] != cmd.ReportID || len(newItems) != len(items)+1 || !reflect.DeepEqual(newItems[:len(items)], items) {
			return nil, clierr.New("CREATE_VERIFICATION_FAILED", "The new milestone could not be verified. Read the report before retrying.", 1)
		}
		observed, ok := newItems[len(newItems)-1].(map[string]any)
		key, _ := observed["key"].(string)
		if !ok || !strings.HasPrefix(key, "custom_") || observed["label"] != label || observed["status"] != cmd.Status || (cmd.Notes != nil && noteText(observed) != strings.TrimSpace(*cmd.Notes)) {
			return nil, clierr.New("CREATE_VERIFICATION_FAILED", "The new milestone could not be verified. Read the report before retrying.", 1)
		}
		result["after"] = observed
		result["submitted"] = true
		result["verified"] = true
		result["updatedAt"] = verified["updatedAt"]
		return result, nil
	})
}

package reports

import (
	"context"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

var errMissingMilestone = &api.BusinessError{Status: 404, Code: "MILESTONE_API_NOT_DEPLOYED"}
var milestoneKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,200}$`)

func validStatus(value string) bool {
	switch value {
	case "not_started", "done", "on_track", "needs_attention", "at_risk", "critical":
		return true
	}
	return false
}

func readNotes(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", ErrArgument
	}
	raw, err := io.ReadAll(io.LimitReader(f, 400001))
	if err != nil || len(raw) > 400000 || !utf8.Valid(raw) {
		return "", ErrArgument
	}
	// Keep supplementary characters within the API length limit.
	units := 0
	for _, r := range string(raw) {
		units++
		if r > 0xffff {
			units++
		}
	}
	if units > 100000 {
		return "", ErrArgument
	}
	return string(raw), nil
}

func findMilestone(report map[string]any, key string) (map[string]any, error) {
	items, ok := report["monthlyMilestonesSnapshot"].([]any)
	if !ok {
		return nil, api.ErrInvalidResponse
	}
	var found map[string]any
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			return nil, api.ErrInvalidResponse
		}
		if item["key"] == key {
			if found != nil {
				return nil, clierr.New("AMBIGUOUS_MILESTONE_KEY", "The report contains duplicate milestone keys.", 1)
			}
			found = item
		}
	}
	if found == nil {
		return nil, clierr.New("MILESTONE_NOT_FOUND", "Read the report and use an existing milestone key.", 1)
	}
	return found, nil
}

func (c Client) update(ctx context.Context, cmd Command, decision app.Decision) (any, error) {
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
	before, err := findMilestone(report, cmd.Key)
	if err != nil {
		return nil, err
	}
	status, ok := before["status"].(string)
	if !ok || !validStatus(status) {
		return nil, api.ErrInvalidResponse
	}
	after := map[string]any{}
	for k, v := range before {
		after[k] = v
	}
	body := map[string]any{"reportPeriod": cmd.Period, "expectedUpdatedAt": cmd.ExpectedUpdatedAt}
	if cmd.Status != "" {
		body["status"] = cmd.Status
		after["status"] = cmd.Status
	}
	if cmd.Notes != nil {
		body["notes"] = *cmd.Notes
		after["notes"] = *cmd.Notes
	}
	result := map[string]any{"studentId": cmd.StudentID, "reportId": cmd.ReportID, "reportPeriod": cmd.Period, "milestoneKey": cmd.Key, "expectedUpdatedAt": cmd.ExpectedUpdatedAt, "before": before, "after": after, "submitted": false}
	return decision.Apply(result, func() (any, error) {
		var updated map[string]any
		err = c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: "PATCH", Path: "/api/reports/students/" + cmd.StudentID + "/monthly-service-reports/" + cmd.ReportID + "/milestones/" + cmd.Key, Body: body, MissingRoute: errMissingMilestone}, &updated)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, clierr.New("UPDATE_OUTCOME_UNKNOWN", "The update outcome is unknown. Read the selected report before any further submission.", 1)
		}
		if err != nil {
			return nil, err
		}
		if updated["id"] != cmd.ReportID || updated["studentId"] != cmd.StudentID || updated["reportPeriod"] != cmd.Period {
			return nil, clierr.New("UPDATE_OUTCOME_UNKNOWN", "The update response could not be verified. Read the selected report.", 1)
		}
		// Read back the stored report rather than trusting the write response alone.
		readback, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period, Section: "milestones"})
		if err != nil {
			return nil, clierr.New("UPDATE_VERIFICATION_FAILED", "The update succeeded but readback failed. Read the report; do not blindly resubmit.", 1)
		}
		verified := readback.(map[string]any)
		observed, err := findMilestone(verified, cmd.Key)
		if err != nil || verified["id"] != cmd.ReportID || observed["status"] != after["status"] || noteText(observed) != strings.TrimSpace(noteText(after)) {
			return nil, clierr.New("UPDATE_VERIFICATION_FAILED", "The observed milestone differs from the requested result. Read the current report before further changes.", 1)
		}
		result["submitted"] = true
		result["verified"] = true
		result["after"] = observed
		result["updatedAt"] = verified["updatedAt"]
		return result, nil
	})
}

func noteText(item map[string]any) string {
	text, _ := item["notes"].(string)
	return text
}

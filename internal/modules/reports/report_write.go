package reports

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

var editableFields = map[string]bool{"overallPlan": true, "nextMonthPlans": true, "interviewProgress": true, "monthlySummary": true, "externalMentorTrainingSnapshot": true, "internalCounselorSessionsSnapshot": true, "applicationStatsSnapshot": true, "monthlyServiceDataSnapshot": true, "profileRadarsSnapshot": true, "sectionVisibility": true}

func readFields(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, ErrArgument
	}
	raw, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, ErrArgument
	}
	var fields map[string]any
	if err = json.Unmarshal(raw, &fields); err != nil || len(fields) == 0 {
		return nil, ErrArgument
	}
	for key, value := range fields {
		if !editableFields[key] || value == nil {
			return nil, ErrArgument
		}
	}
	return fields, nil
}

func reportQuery(period string) url.Values {
	date, _ := time.Parse("2006-01", period)
	return url.Values{"year": {strconv.Itoa(date.Year())}, "month": {strconv.Itoa(int(date.Month()))}}
}

func (c Client) generate(ctx context.Context, cmd Command, decision app.Decision) (any, error) {
	var before any
	data, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period})
	if err == nil {
		before = data
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	result := map[string]any{"studentId": cmd.StudentID, "reportPeriod": cmd.Period, "existingReport": before, "submitted": false}
	return decision.Apply(result, func() (any, error) {
		// A second read protects against creating a report after another operator has just created one.
		current, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period})
		if err == nil {
			if !reflect.DeepEqual(current, before) {
				return nil, clierr.New("STALE_REPORT", "Report changed since preview; review it again.", 1)
			}
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		} else if before != nil {
			return nil, clierr.New("STALE_REPORT", "Report disappeared since preview.", 1)
		}
		var updated map[string]any
		err = c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: "POST", Path: "/api/reports/students/" + cmd.StudentID + "/monthly-service-reports/generate", Query: reportQuery(cmd.Period)}, &updated)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, clierr.New("UPDATE_OUTCOME_UNKNOWN", "Read the report before retrying generation.", 1)
		}
		if err != nil {
			return nil, err
		}
		if updated["studentId"] != cmd.StudentID || updated["reportPeriod"] != cmd.Period {
			return nil, api.ErrInvalidResponse
		}
		if id, ok := updated["id"].(string); !ok || id == "" {
			return nil, api.ErrInvalidResponse
		}
		stored, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period})
		if err != nil || stored.(map[string]any)["id"] != updated["id"] {
			return nil, clierr.New("UPDATE_VERIFICATION_FAILED", "Generation returned but readback could not be verified; inspect the report.", 1)
		}
		result["submitted"] = true
		result["verified"] = true
		result["report"] = stored
		return result, nil
	})
}

func (c Client) edit(ctx context.Context, cmd Command, decision app.Decision) (any, error) {
	data, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period})
	if err != nil {
		return nil, err
	}
	report := data.(map[string]any)
	if report["id"] != cmd.ReportID {
		return nil, clierr.New("REPORT_ID_MISMATCH", "Report ID does not match student and month.", 1)
	}
	if report["updatedAt"] != cmd.ExpectedUpdatedAt {
		return nil, clierr.New("STALE_REPORT", "Read and review the current report.", 1)
	}
	before := map[string]any{}
	for key := range cmd.Fields {
		before[key] = report[key]
	}
	result := map[string]any{"studentId": cmd.StudentID, "reportId": cmd.ReportID, "reportPeriod": cmd.Period, "before": before, "after": cmd.Fields, "submitted": false}
	return decision.Apply(result, func() (any, error) {
		current, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period})
		if err != nil {
			return nil, err
		}
		fresh := current.(map[string]any)
		if fresh["id"] != cmd.ReportID || fresh["updatedAt"] != cmd.ExpectedUpdatedAt {
			return nil, clierr.New("STALE_REPORT", "Report changed since preview.", 1)
		}
		var updated map[string]any
		err = c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: "PUT", Path: "/api/reports/students/" + cmd.StudentID + "/monthly-service-reports/" + cmd.ReportID, Body: cmd.Fields}, &updated)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, clierr.New("UPDATE_OUTCOME_UNKNOWN", "Read the report before retrying.", 1)
		}
		if err != nil {
			return nil, err
		}
		readback, err := c.Run(ctx, Command{Action: "get", StudentID: cmd.StudentID, Period: cmd.Period})
		if err != nil {
			return nil, clierr.New("UPDATE_VERIFICATION_FAILED", "Readback failed; inspect the report.", 1)
		}
		observed := readback.(map[string]any)
		if observed["id"] != cmd.ReportID {
			return nil, api.ErrInvalidResponse
		}
		for key, value := range cmd.Fields {
			if !reflect.DeepEqual(observed[key], value) {
				return nil, clierr.New("UPDATE_VERIFICATION_FAILED", "Stored field differs; inspect the report.", 1)
			}
		}
		result["submitted"] = true
		result["verified"] = true
		result["updatedAt"] = observed["updatedAt"]
		return result, nil
	})
}

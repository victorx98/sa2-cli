package mockinterviews

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
)

func hasRole(roles []string, role string) bool {
	for _, r := range roles {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}
func hasCounselorRole(roles []string) bool {
	for _, r := range []string{"Counselor", "PlacementCounselor", "PartnerCounselor", "Sales", "SalesAdmin", "Market"} {
		if hasRole(roles, r) {
			return true
		}
	}
	return false
}

func parseInterviewFollowup(args []string) (interviewOptions, error) {
	var o interviewOptions
	o.action = args[0]
	f := flag.NewFlagSet("interviews "+o.action, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.id, "id", "", "")
	if o.action == "wait" {
		f.IntVar(&o.timeout, "timeout", 60, "")
		f.StringVar(&o.waitUntil, "until", "end", "")
	}
	if o.action == "regenerate-questions" || o.action == "reevaluate" {
		f.BoolVar(&o.confirm, "confirm", false, "")
	}
	if err := f.Parse(args[1:]); err != nil {
		return o, err
	}
	if o.id == "" {
		return o, fmt.Errorf("%w: missing --id", errInterview)
	}
	if f.NArg() != 0 || !cliargs.UUID(o.id) || (o.action == "wait" && (o.timeout < 1 || o.timeout > 120 || (o.waitUntil != "end" && o.waitUntil != "report"))) {
		return o, errInterview
	}
	return o, nil
}

type interviewDetail struct {
	ID                  string `json:"id"`
	StudentUserID       string `json:"studentUserId"`
	Title               string `json:"title"`
	Status              string `json:"status"`
	InterviewQuestions  []any  `json:"interviewQuestions"`
	UpdatedAt           string `json:"updatedAt"`
	EvaluationStatus    string `json:"evaluationStatus"`
	EvaluationID        string `json:"evaluationId"`
	EvaluationReportURL string `json:"evaluationReportUrl"`
	RecordingStatus     string `json:"recordingStatus"`
}

func (a client) getInterviewDetail(ctx context.Context, origin string, token []byte, id string) (interviewDetail, error) {
	var d interviewDetail
	err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: "/api/services/mock-interviews/" + id}, &d)
	if err != nil {
		return d, err
	}
	if d.ID != id {
		return d, api.ErrInvalidResponse
	}
	return d, nil
}

func interviewDetailSummary(d interviewDetail) map[string]any {
	result := map[string]any{"id": d.ID, "title": d.Title, "status": d.Status, "questionsGenerated": hasInterviewQuestions(d), "evaluationStatus": d.EvaluationStatus, "recordingStatus": d.RecordingStatus, "reportReady": d.EvaluationStatus == "completed" && (d.EvaluationReportURL != "" || d.EvaluationID != "")}
	if result["reportReady"] == true && d.EvaluationReportURL != "" {
		result["reportUrl"] = d.EvaluationReportURL
	} else if result["reportReady"] == true && d.EvaluationID != "" {
		result["reportUrl"] = "/session/report/" + d.EvaluationID
	}
	return result
}

func hasInterviewQuestions(d interviewDetail) bool {
	for _, question := range d.InterviewQuestions {
		if question != nil {
			return true
		}
	}
	return false
}

func (a client) runInterviewFollowup(ctx context.Context, origin string, token []byte, actor string, roles []string, o interviewOptions, decision app.Decision) (any, error) {
	detail, err := a.getInterviewDetail(ctx, origin, token, o.id)
	if err != nil {
		return nil, err
	}
	if hasRole(roles, "student") && !hasCounselorRole(roles) && detail.StudentUserID != actor {
		return nil, errInterviewRole
	}
	if o.action == "get" {
		return interviewDetailSummary(detail), nil
	}
	if o.action == "questions" {
		return map[string]any{
			"id":                 detail.ID,
			"status":             detail.Status,
			"updatedAt":          detail.UpdatedAt,
			"interviewQuestions": detail.InterviewQuestions,
		}, nil
	}
	if o.action == "wait" {
		deadline := time.Now().Add(time.Duration(o.timeout) * time.Second)
		for time.Now().Before(deadline) {
			if o.waitUntil == "end" && (detail.Status == "completed" || detail.Status == "cancelled" || detail.Status == "failed") {
				break
			}
			if o.waitUntil == "report" && (interviewDetailSummary(detail)["reportReady"] == true || detail.EvaluationStatus == "failed") {
				break
			}
			if detail.Status == "cancelled" || detail.Status == "failed" {
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(5 * time.Second):
			}
			detail, err = a.getInterviewDetail(ctx, origin, token, o.id)
			if err != nil {
				return nil, err
			}
			if hasRole(roles, "student") && !hasCounselorRole(roles) && detail.StudentUserID != actor {
				return nil, errInterviewRole
			}
		}
		summary := interviewDetailSummary(detail)
		summary["timedOut"] = time.Now().After(deadline)
		return summary, nil
	}
	if !hasCounselorRole(roles) {
		return nil, errInterviewRole
	}
	if o.action == "regenerate-questions" && hasInterviewQuestions(detail) {
		return nil, fmt.Errorf("%w: questions already exist; this endpoint is only for missing questions", errInterview)
	}
	preview := interviewDetailSummary(detail)
	preview["action"] = o.action
	preview["submitted"] = false
	return decision.Apply(preview, func() (any, error) {
		path := "/api/services/mock-interviews/" + o.id + "/" + o.action
		err = a.API.Call(ctx, origin, token, api.Call{Method: http.MethodPost, Path: path}, nil)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, errInterviewUnknown
		}
		if err != nil {
			return nil, err
		}
		preview["submitted"] = true
		preview["processing"] = true
		return preview, nil
	})
}

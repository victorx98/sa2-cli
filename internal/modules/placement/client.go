package placement

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// Job and application pages can carry long descriptions.
const maxPageBytes = 16 << 20

var outcomeUnknown = clierr.New("PLACEMENT_OUTCOME_UNKNOWN",
	"The change may have been saved. Read the job or the application history before retrying.", 1)

// These fields are used for focused mutation previews. Read lists return the
// server's complete items so newly added fields remain visible.
var jobFields = []string{"id", "jobId", "title", "companyName", "jobType", "workMode", "level", "jobLocations",
	"countryCode", "postDate", "application_deadline", "status", "h1b", "usCitizenship", "jobLink", "bdJobKind",
	"matchScore", "jobCategories", "normalizedJobTitles", "minimumEducationalRequirement", "experienceRequirement",
	"salaryDetails", "jobApplicationType", "createdAt", "updatedAt"}

var applicationFields = []string{"id", "studentId", "student", "applicationType", "status", "jobId", "recommendedJobId",
	"jobTitle", "companyName", "jobLink", "location", "countryCode", "jobType", "workMode", "bdJobKind",
	"statusChangedAt", "latestStatusChangeOrigin", "submittedAt", "recommendedAt", "createdAt", "updatedAt",
	"assignedMentorId", "mentor", "counselor", "primaryCounselor", "recommendedBy", "recommendedByUser",
	"recommendationSource", "isExternalProxy", "contractId"}

type client struct{ app.Env }

func (o options) bind() app.Invocation {
	return app.BindWrite(o.confirm, "", func(ctx context.Context, env app.Env, decision app.Decision) (any, error) {
		c := client{env}
		if o.group == "jobs" {
			return c.jobs(ctx, o, decision)
		}
		return c.applications(ctx, o, decision)
	})
}

func local(run func() (any, error)) app.Invocation {
	return app.Invocation{Access: app.Local, Run: func(context.Context, app.Env) (any, error) { return run() }}
}

func (c client) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: http.MethodGet, Path: path, Query: query,
		MaxJSONBytes: maxPageBytes, MissingRoute: notDeployed}, out)
}

// write reports a lost response as an uncertain outcome, never as a failure.
func (c client) write(ctx context.Context, method, path string, query url.Values, body, out any) error {
	err := c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: method, Path: path, Query: query, Body: body,
		MaxJSONBytes: maxPageBytes, Safety: api.UnsafeWrite, MissingRoute: notDeployed}, out)
	if errors.Is(err, api.ErrOutcomeUnknown) {
		return outcomeUnknown
	}
	return err
}

type listPage struct {
	Data       []map[string]any `json:"data"`
	Total      *int             `json:"total"`
	Page       int              `json:"page"`
	PageSize   int              `json:"pageSize"`
	TotalPages int              `json:"totalPages"`
}

func (p listPage) output(key string, items []map[string]any) map[string]any {
	out := map[string]any{key: items, "page": p.Page, "pageSize": p.PageSize, "totalPages": p.TotalPages}
	if p.Total != nil {
		out["total"] = *p.Total
	}
	return out
}

func project(items []map[string]any, fields []string, full bool) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if full {
			out = append(out, item)
		} else {
			out = append(out, pick(item, fields))
		}
	}
	return out
}

func pick(item map[string]any, fields []string) map[string]any {
	out := make(map[string]any, len(fields))
	for _, key := range fields {
		if value, ok := item[key]; ok {
			out[key] = value
		}
	}
	return out
}

type object map[string]json.RawMessage

func (o object) fields(key string) map[string]json.RawMessage {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(o[key], &fields)
	return fields
}

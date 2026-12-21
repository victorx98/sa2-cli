package email

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type object = map[string]any
type client struct{ app.Env }

func (c client) call(ctx context.Context, req api.Call) (object, error) {
	req.Path = "/api/email/" + req.Path
	req.MissingRoute = &api.BusinessError{Status: 404, Code: "EMAIL_API_NOT_DEPLOYED"}
	req.MaxJSONBytes = 16 << 20
	var raw any
	err := c.API.Call(ctx, c.Origin, c.Token, req, &raw)
	if err != nil {
		return nil, err
	}
	if items, ok := raw.([]any); ok && strings.HasSuffix(req.Path, "/attachments") {
		return object{"items": items}, nil
	}
	out, ok := raw.(object)
	if !ok && req.Path == "/api/email/operations/commit" {
		return nil, api.ErrOutcomeUnknown
	}
	if raw == nil {
		return nil, &api.BusinessError{Status: 404, Code: "NOT_FOUND"}
	}
	if !ok {
		return nil, api.ErrInvalidResponse
	}
	return out, nil
}
func clean(data any, html bool) {
	switch x := data.(type) {
	case object:
		for k, v := range x {
			lower := strings.ToLower(k)
			if strings.Contains(lower, "password") || strings.Contains(lower, "credential") || strings.Contains(lower, "token") || lower == "fileurl" || (!html && strings.HasSuffix(lower, "html")) {
				delete(x, k)
			} else {
				clean(v, html)
			}
		}
	case []any:
		for _, v := range x {
			clean(v, html)
		}
	}
}
func camel(k string) string {
	parts := strings.Split(k, "-")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}
func (o options) run(ctx context.Context, e app.Env, d app.Decision) (any, error) {
	c := client{e}
	if o.r.method == "PLAN" {
		return o.planned(ctx, c, d)
	}
	v := o.v
	q := url.Values{}
	path := o.r.path
	if strings.Contains(o.r.flags, "view-mode") {
		q.Set("viewMode", "my_students")
	}
	for k, x := range v {
		if strings.Contains(path, ":"+k) {
			path = strings.ReplaceAll(path, ":"+k, x)
			continue
		}
		switch k {
		case "id", "ids", "include-html", "out", "value", "confirm", "application-id":
			continue
		case "category-id":
			if o.name == "inbox categorize" {
				continue
			}
		}
		q.Set(camel(k), x)
	}
	req := api.Call{Method: o.r.method, Path: path, Query: q}
	switch o.name {
	case "categories list":
		q.Set("readOnly", "true")
	case "students":
		if !q.Has("tab") {
			q.Set("tab", "inbox")
		}
	case "drafts list":
		q.Set("status", "draft")
	case "inbox set-read", "inbox set-flag":
		req.Body = object{"value": v["value"] == "true"}
	case "inbox categorize":
		var category any = v["category-id"]
		if category == "null" {
			category = nil
		}
		req.Body = object{"categoryId": category, "emailIds": o.ids}
	case "inbox link":
		req.Body = object{"jobApplicationId": v["application-id"]}
	}
	if req.Method != http.MethodGet && !d {
		ids := o.ids
		if ids == nil && v["id"] != "" {
			ids = []string{v["id"]}
		}
		targets := []object{}
		for _, id := range ids {
			prefix := "emails/"
			if o.name == "delivery reconcile" {
				prefix = "sent-records/"
			}
			row, err := c.call(ctx, api.Call{Method: "GET", Path: prefix + id, Query: q})
			if err != nil {
				return nil, err
			}
			targets = append(targets, object{"id": id, "subject": row["subject"], "accountId": row["accountId"], "isRead": row["isRead"], "isFlagged": row["isFlagged"], "categoryId": row["categoryId"], "match": row["matchedSentRecordId"], "status": row["status"]})
		}
		return object{"preview": true, "operation": o.name, "arguments": v, "targets": targets}, nil
	}
	if strings.HasSuffix(o.name, " wait") {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Minute)
		defer cancel()
	}
	if o.name == "attachments download" {
		return c.download(ctx, req, v["out"])
	}
	var last object
	for {
		out, err := c.call(ctx, req)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) && last != nil {
			last["timedOut"] = true
			return last, nil
		}
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, clierr.New("EMAIL_OUTCOME_UNKNOWN", "Check the mailbox before retrying.", 1)
		}
		if err != nil {
			return nil, err
		}
		if o.name == "inbox get" || o.name == "reply-context" {
			req.Path = strings.TrimSuffix(req.Path, "/reply-context") + "/content"
			content, err := c.call(ctx, req)
			if err != nil {
				return nil, err
			}
			if o.name == "reply-context" {
				out["sourceBodyText"] = content["bodyText"]
				out["sourceBodyHtml"] = content["bodyHtml"]
			} else {
				out["bodyText"] = content["bodyText"]
				out["bodyHtml"] = content["bodyHtml"]
			}
		}
		if o.name == "drafts get" && out["status"] != "draft" {
			return nil, clierr.New("NOT_FOUND", "Draft not found.", 1)
		}
		if strings.HasPrefix(o.name, "analysis ") {
			delete(out, "bodyText")
		}
		clean(out, v["include-html"] == "true")
		pending := o.name == "analysis wait" && (out["analysisStatus"] == "pending" || out["analysisStatus"] == "analyzing") || o.name == "sync wait" && (out["status"] == "pending" || out["status"] == "processing")
		if !pending {
			return out, nil
		}
		last = out
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				out["timedOut"] = true
				return out, nil
			}
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

package mockinterviews

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type interviewOperationOptions struct {
	name, id, promptFileID, bodyFile, file, scope, studentID, title, mimeType, reason string
	queries                                                                           []string
	confirm                                                                           bool
}
type interviewRoute struct {
	method, path    string
	body, fileField string
	empty           bool
}

var errInterviewActionUnknown = clierr.New("INTERVIEW_ACTION_OUTCOME_UNKNOWN", "interview action outcome unknown; inspect the target before retrying", 1)

// The route catalog is deliberately fixed: the command never accepts an arbitrary API path.
var interviewRoutes = map[string]interviewRoute{
	"mock-list":                {"GET", "/api/services/mock-interviews", "", "", false},
	"mock-update":              {"PATCH", "/api/services/mock-interviews/{id}", "json", "", false},
	"mock-cancel":              {"POST", "/api/services/mock-interviews/{id}/cancel", "", "", false},
	"mock-delete":              {"DELETE", "/api/services/mock-interviews/{id}", "", "", true},
	"mock-reset":               {"POST", "/api/services/mock-interviews/{id}/reset", "", "", false},
	"mock-questions":           {"PATCH", "/api/services/mock-interviews/{id}/questions", "json", "", false},
	"mock-retranscribe":        {"POST", "/api/services/mock-interviews/{id}/retranscribe", "", "", true},
	"ai-links":                 {"GET", "/api/counselor/interviews/links", "", "", false},
	"ai-interviews":            {"GET", "/api/counselor/interviews", "", "", false},
	"ai-link-update":           {"PATCH", "/api/counselor/interviews/links/{id}", "json", "", false},
	"ai-invite":                {"POST", "/api/counselor/interviews/links/{id}/invite", "json", "", false},
	"ai-reset":                 {"POST", "/api/counselor/interviews/links/{id}/reset", "", "", false},
	"ai-revoke":                {"POST", "/api/counselor/interviews/links/{id}/revoke", "", "", false},
	"ai-attempts":              {"GET", "/api/counselor/interviews/links/{id}/attempts", "", "", false},
	"ai-material":              {"POST", "/api/counselor/interviews/materials", "file", "file", false},
	"ai-student-bq":            {"POST", "/api/counselor/interviews/student-bq", "json", "", false},
	"types-admin-list":         {"GET", "/api/admin/interview-types", "", "", false},
	"types-generate":           {"POST", "/api/admin/interview-types/generate", "json", "", false},
	"types-update":             {"PATCH", "/api/admin/interview-types/{id}", "json", "", false},
	"types-publish":            {"POST", "/api/admin/interview-types/{id}/publish", "", "", false},
	"types-archive":            {"POST", "/api/admin/interview-types/{id}/archive", "", "", false},
	"types-prompt-files":       {"GET", "/api/admin/interview-types/{id}/prompt-files", "", "", false},
	"types-prompt-upload":      {"POST", "/api/admin/interview-types/{id}/prompt-files", "file", "file", false},
	"types-prompt-replace":     {"POST", "/api/admin/interview-types/{id}/prompt-files/{promptFileId}/replace", "file", "file", false},
	"types-preview-questions":  {"POST", "/api/admin/interview-types/{id}/preview-questions", "json", "", false},
	"types-preview-evaluation": {"POST", "/api/admin/interview-types/{id}/preview-evaluation", "multipart", "audio", false},
	"types-preview-result":     {"GET", "/api/admin/interview-types/preview-evaluation/{jobId}", "", "", false},
	"admin-anomalies":          {"GET", "/api/services/mock-interviews/anomalies", "", "", false},
	"admin-exit-surveys":       {"GET", "/api/services/mock-interviews/exit-surveys/analytics", "", "", false},
	"admin-attempts":           {"GET", "/api/admin/interview-attempts", "", "", false},
}

var interviewOpaqueID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,120}$`)

func parseInterviewOperation(args []string) (interviewOptions, error) {
	var o interviewOptions
	o.action = args[0]
	if o.action == "op" {
		if len(args) < 2 {
			return o, fmt.Errorf("%w: missing ACTION; see sa2 interviews --help", errInterview)
		}
		o.op.name = args[1]
		if _, ok := interviewRoutes[o.op.name]; !ok {
			return o, fmt.Errorf("%w: unknown interview action %q", errInterview, o.op.name)
		}
	}
	start := 1
	if o.action == "op" {
		start = 2
	}
	f := flag.NewFlagSet("interviews "+o.action, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.op.id, "id", "", "")
	f.StringVar(&o.op.promptFileID, "prompt-file-id", "", "")
	f.StringVar(&o.op.bodyFile, "body-file", "", "")
	f.StringVar(&o.op.file, "file", "", "")
	f.StringVar(&o.op.scope, "scope", "", "")
	f.StringVar(&o.op.studentID, "student-id", "", "")
	f.StringVar(&o.op.title, "title", "", "")
	f.StringVar(&o.op.mimeType, "mime-type", "", "")
	f.StringVar(&o.op.reason, "reason", "", "")
	f.BoolVar(&o.op.confirm, "confirm", false, "")
	f.Func("query", "repeatable key=value query parameter", func(s string) error { o.op.queries = append(o.op.queries, s); return nil })
	if err := f.Parse(args[start:]); err != nil {
		return o, err
	}
	if f.NArg() != 0 {
		return o, errInterview
	}
	if o.action == "recording-evaluate" {
		var missing []string
		if o.op.studentID == "" {
			missing = append(missing, "--student-id")
		}
		if o.op.file == "" {
			missing = append(missing, "--file")
		}
		if strings.TrimSpace(o.op.title) == "" {
			missing = append(missing, "--title")
		}
		if len(missing) > 0 {
			return o, fmt.Errorf("%w: missing %s", errInterview, strings.Join(missing, ", "))
		}
		if !cliargs.UUID(o.op.studentID) {
			return o, errInterview
		}
		return o, nil
	}
	route := interviewRoutes[o.op.name]
	if (strings.Contains(route.path, "{id}") || strings.Contains(route.path, "{jobId}")) && !interviewOpaqueID.MatchString(o.op.id) {
		return o, fmt.Errorf("%w: missing or invalid --id", errInterview)
	}
	if strings.Contains(route.path, "{promptFileId}") && !interviewOpaqueID.MatchString(o.op.promptFileID) {
		return o, fmt.Errorf("%w: missing or invalid --prompt-file-id", errInterview)
	}
	if o.op.name == "mock-cancel" && strings.TrimSpace(o.op.reason) == "" {
		return o, fmt.Errorf("%w: missing --reason for mock-cancel", errInterview)
	}
	if route.body == "json" && o.op.bodyFile == "" {
		return o, fmt.Errorf("%w: missing --body-file", errInterview)
	}
	if (route.body == "file" || route.body == "multipart") && o.op.file == "" && route.body == "file" {
		return o, fmt.Errorf("%w: missing --file", errInterview)
	}
	if o.op.name == "types-prompt-upload" && o.op.scope != "question" && o.op.scope != "evaluation" && o.op.scope != "both" {
		return o, fmt.Errorf("%w: --scope must be question, evaluation or both", errInterview)
	}
	return o, nil
}

func operationQuery(items []string) (url.Values, error) {
	q := url.Values{}
	for _, item := range items {
		k, v, ok := strings.Cut(item, "=")
		if !ok || k == "" || strings.ContainsAny(k, "?#&") {
			return nil, errInterview
		}
		q.Add(k, v)
	}
	return q, nil
}
func operationBody(path string) (json.RawMessage, error) {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 1<<20 || !json.Valid(raw) {
		return nil, fmt.Errorf("%w: --body-file must be readable JSON under 1 MiB", errInterview)
	}
	return json.RawMessage(raw), nil
}

func (a client) runInterviewOperation(ctx context.Context, origin string, token []byte, actor string, roles []string, o interviewOptions, decision app.Decision) (any, error) {
	if o.action == "recording-evaluate" {
		return a.evaluateRecording(ctx, origin, token, roles, o.op, decision)
	}
	route := interviewRoutes[o.op.name]
	path := strings.NewReplacer("{id}", url.PathEscape(o.op.id), "{jobId}", url.PathEscape(o.op.id), "{promptFileId}", url.PathEscape(o.op.promptFileID)).Replace(route.path)
	query, err := operationQuery(o.op.queries)
	if err != nil {
		return nil, err
	}
	var body json.RawMessage
	if route.body == "json" || route.body == "multipart" {
		if o.op.bodyFile == "" {
			return nil, fmt.Errorf("%w: missing --body-file", errInterview)
		}
		body, err = operationBody(o.op.bodyFile)
		if err != nil {
			return nil, err
		}
	}
	if route.method == "GET" && (o.op.bodyFile != "" || o.op.file != "" || o.op.confirm) {
		return nil, errInterview
	}
	send := func() (any, error) {
		if route.body == "file" || route.body == "multipart" {
			fields := map[string]string{}
			if route.body == "multipart" {
				if json.Unmarshal(body, &fields) != nil {
					return nil, fmt.Errorf("%w: multipart --body-file must map field names to strings", errInterview)
				}
			}
			if o.op.scope != "" {
				fields["scope"] = o.op.scope
			}
			return a.interviewMultipart(ctx, origin, token, path, route.fileField, o.op.file, fields)
		}
		var response json.RawMessage
		var out any = &response
		if route.empty {
			out = nil
		}
		if o.op.name == "mock-cancel" {
			body, _ = json.Marshal(map[string]string{"reason": strings.TrimSpace(o.op.reason)})
		}
		var input any
		if body != nil {
			input = body
		}
		err = a.API.Call(ctx, origin, token, api.Call{Method: route.method, Path: path, Query: query, Body: input}, out)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, errInterviewActionUnknown
		}
		if err != nil {
			return nil, err
		}
		if route.empty {
			return map[string]any{"submitted": true, "action": o.op.name, "accepted": true}, nil
		}
		return response, nil
	}
	if route.confirmation(o.op.name) == app.Direct {
		return send()
	}
	preview := map[string]any{"submitted": false, "action": o.op.name, "path": path, "bodyFile": o.op.bodyFile, "file": o.op.file, "query": query}
	if o.op.name == "mock-cancel" {
		preview["reason"] = strings.TrimSpace(o.op.reason)
	}
	return decision.Apply(preview, send)
}

func (a client) interviewMultipart(ctx context.Context, origin string, token []byte, path, field, pathToFile string, fields map[string]string) (any, error) {
	if pathToFile == "" && field != "audio" {
		return nil, errInterview
	}
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		var err error
		for k, v := range fields {
			if err = form.WriteField(k, v); err != nil {
				break
			}
		}
		if err == nil && pathToFile != "" {
			var part io.Writer
			part, err = form.CreateFormFile(field, filepath.Base(pathToFile))
			if err == nil {
				var file *os.File
				file, err = os.Open(pathToFile)
				if err == nil {
					_, err = io.Copy(part, file)
					_ = file.Close()
				}
			}
		}
		if err == nil {
			err = form.Close()
		}
		_ = writer.CloseWithError(err)
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+string(token))
	req.Header.Set("X-SA2-Origin", origin)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	req.GetBody = nil
	res, err := a.API.TransferHTTP().Do(req)
	if err != nil {
		return nil, api.ErrOutcomeUnknown
	}
	var response json.RawMessage
	if err = api.DecodeUpload(res, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func recordingMime(path, provided string) string {
	if provided != "" {
		return provided
	}
	if kind := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); kind != "" {
		return kind
	}
	return "application/octet-stream"
}

func (a client) evaluateRecording(ctx context.Context, origin string, token []byte, roles []string, o interviewOperationOptions, decision app.Decision) (any, error) {
	if !hasCounselorRole(roles) {
		return nil, errInterviewRole
	}
	file, err := os.Stat(o.file)
	if err != nil || !file.Mode().IsRegular() || file.Size() == 0 || file.Size() > 100*1024*1024 {
		return nil, fmt.Errorf("%w: --file must be a recording of 1–100 MiB", errInterview)
	}
	mimeType := recordingMime(o.file, o.mimeType)
	extra := map[string]any{}
	if o.bodyFile != "" {
		raw, readErr := operationBody(o.bodyFile)
		if readErr != nil {
			return nil, readErr
		}
		if json.Unmarshal(raw, &extra) != nil {
			return nil, errInterview
		}
		for k := range extra {
			switch k {
			case "language", "companyName", "jobTitle", "jobDescription", "resumeText", "focusAreas":
			default:
				return nil, fmt.Errorf("%w: unsupported completion field %s", errInterview, k)
			}
		}
	}
	preview := map[string]any{"studentId": o.studentID, "title": o.title, "file": o.file, "fileSize": file.Size(), "mimeType": mimeType, "submitted": false}
	return decision.Apply(preview, func() (any, error) {
		intentInput := map[string]any{"studentId": o.studentID, "originalFileName": filepath.Base(o.file), "mimeType": mimeType, "fileSize": file.Size()}
		var intent struct {
			InterviewID      string `json:"interviewId"`
			RoomName         string `json:"roomName"`
			RecordingFileKey string `json:"recordingFileKey"`
		}
		err = a.API.Call(ctx, origin, token, api.Call{Method: http.MethodPost, Path: "/api/services/mock-interviews/upload-intent", Body: intentInput}, &intent)
		if err != nil {
			return nil, err
		}
		if !cliargs.UUID(intent.InterviewID) || intent.RoomName == "" || intent.RecordingFileKey == "" {
			return nil, api.ErrInvalidResponse
		}
		preview["interviewId"] = intent.InterviewID
		fields := map[string]string{"interviewId": intent.InterviewID, "roomName": intent.RoomName, "recordingFileKey": intent.RecordingFileKey}
		_, err = a.interviewMultipart(ctx, origin, token, "/api/services/mock-interviews/upload-file", "file", o.file, fields)
		if err != nil {
			preview["stage"] = "upload-file-uncertain"
			preview["error"] = err.Error()
			return preview, nil
		}
		complete := map[string]any{"interviewId": intent.InterviewID, "roomName": intent.RoomName, "studentId": o.studentID, "title": o.title, "recordingFileKey": intent.RecordingFileKey, "mimeType": mimeType, "fileSize": file.Size()}
		for k, v := range extra {
			complete[k] = v
		}
		var created struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		err = a.API.Call(ctx, origin, token, api.Call{Method: http.MethodPost, Path: "/api/services/mock-interviews/upload-complete", Body: complete}, &created)
		if err != nil {
			preview["stage"] = "upload-complete-uncertain"
			preview["error"] = err.Error()
			return preview, nil
		}
		if created.ID != intent.InterviewID {
			return nil, api.ErrInvalidResponse
		}
		preview["submitted"] = true
		preview["stage"] = "complete"
		preview["status"] = created.Status
		return preview, nil
	})
}

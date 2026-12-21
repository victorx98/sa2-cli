package email

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

type file struct {
	Path string
	SHA  string
}
type plan struct {
	Body      object
	InputPath string
	BodyHash  string
	Files     []file
}

func requiredInput(name string) []string {
	switch name {
	case "compose":
		return []string{"accountId", "toAddress", "subject", "bodyText"}
	case "drafts save":
		return []string{"accountId", "toAddress", "subject"}
	case "reply":
		return []string{"bodyText"}
	}
	return []string{}
}

func inputFields(name string) object {
	switch name {
	case "compose", "reply", "drafts save", "drafts update":
	default:
		return nil
	}
	m := object{"bodyText": "string", "subject": "string", "toAddress": "email", "ccAddress": "comma-separated emails", "jobApplicationId": "UUID", "attachments": []object{{"path": "local file"}}}
	if name == "compose" || name == "drafts save" {
		m["accountId"] = "UUID"
	}
	if name == "compose" || name == "reply" {
		m["scheduledSendAt"] = "RFC3339"
	}
	return m
}
func load(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, clierr.Argument
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, clierr.Argument
	}
	b, err := io.ReadAll(io.LimitReader(f, 10<<20+1))
	if err != nil || len(b) == 0 || len(b) > 10<<20 {
		return nil, clierr.Argument
	}
	return b, nil
}
func (o options) prepare(c client) (plan, error) {
	id := make([]byte, 16)
	rand.Read(id)
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	m := object{"action": o.name, "requestId": fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])}
	p := plan{Body: m}
	if o.name == "delivery retry" {
		m["acknowledgeDuplicateRisk"] = true
	}
	if o.ids != nil {
		m["ids"] = o.ids
	} else if o.v["id"] != "" {
		m["id"] = o.v["id"]
	}
	if x := o.v["scheduled-send-at"]; x != "" {
		m["scheduledSendAt"] = x
	}
	path := o.v["input"]
	if path == "" {
		return p, nil
	}
	var b []byte
	var err error
	if path == "-" {
		b, err = io.ReadAll(io.LimitReader(c.In, 128<<10+1))
	} else {
		b, err = load(path)
	}
	var body object
	if err != nil || len(b) > 128<<10 || json.Unmarshal(b, &body) != nil || len(body) == 0 {
		return p, clierr.Argument
	}
	for _, k := range requiredInput(o.name) {
		if s, _ := body[k].(string); strings.TrimSpace(s) == "" {
			return p, clierr.Argument
		}
	}
	allowed := inputFields(o.name)
	for k, v := range body {
		if allowed[k] == nil {
			return p, clierr.Argument
		}
		if k != "attachments" {
			s, ok := v.(string)
			if !ok {
				return p, clierr.Argument
			}
			m[k] = s
			continue
		}
		files, ok := v.([]any)
		if !ok || len(files) > 25 {
			return p, clierr.Argument
		}
		manifest := []object{}
		total := 0
		for _, entry := range files {
			obj, _ := entry.(object)
			name, _ := obj["path"].(string)
			if len(obj) != 1 || name == "" {
				return p, clierr.Argument
			}
			abs, err := filepath.Abs(name)
			if err != nil {
				return p, clierr.Argument
			}
			data, err := load(abs)
			total += len(data)
			if err != nil || total > 25<<20 {
				return p, clierr.Argument
			}
			sum := fmt.Sprintf("%x", sha256.Sum256(data))
			p.Files = append(p.Files, file{abs, sum})
			manifest = append(manifest, object{"filename": filepath.Base(abs), "fileSize": len(data), "sha256": sum})
		}
		m[k] = manifest
	}
	return p, nil
}
func (o options) planned(ctx context.Context, c client, d app.Decision) (any, error) {
	kind := "email " + o.name + " remote-v1"
	if o.name != "compose" && o.name != "reply" && o.name != "inbox delete" {
		return nil, clierr.New("MAILBOX_REQUIRED", "Use the original mailbox for this operation.", 1)
	}
	if !d {
		if err := session.CheckNewPlanPath(o.v["out"]); err != nil {
			return nil, err
		}
		p, err := o.prepare(c)
		if err != nil {
			return nil, err
		}
		out, err := c.call(ctx, api.Call{Method: "POST", Path: "operations/preview", Body: p.Body, Safety: api.ReadOnly})
		if err != nil {
			return nil, err
		}
		if out["requestId"] != p.Body["requestId"] || out["result"] != nil {
			return nil, api.ErrInvalidResponse
		}
		if text, ok := p.Body["bodyText"].(string); ok {
			if o.v["input"] == "-" {
				return nil, clierr.New("INPUT_FILE_REQUIRED", "Use an input file so the body can be read again at confirmation.", 1)
			}
			p.InputPath, err = filepath.Abs(o.v["input"])
			if err != nil {
				return nil, clierr.Argument
			}
			p.BodyHash = fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
			delete(p.Body, "bodyText")
			if params, ok := out["params"].(object); ok {
				delete(params, "bodyText")
				delete(params, "bodyHtml")
			}
		}
		if _, err = app.PreviewPlan(o.v["out"], kind, c.Origin, c.Identity.ID, 15*time.Minute, p); err != nil {
			return nil, err
		}
		clean(out, true)
		out["preview"] = true
		out["input"] = p.Body
		return out, nil
	}
	var p plan
	if err := app.ConfirmPlan(o.v["plan"], kind, c.Origin, c.Identity.ID, &p); err != nil {
		if errors.Is(err, app.ErrStalePlan) {
			return nil, clierr.New("EMAIL_PLAN_STALE", "Plan expired or does not match this operation, account or API origin. Preview again and obtain confirmation.", 1)
		}
		return nil, err
	}
	id, _ := p.Body["requestId"].(string)
	if p.Body["action"] != o.name || !args.UUID(id) {
		return nil, session.ErrPlanFile
	}
	if o.name == "compose" || o.name == "reply" {
		data, err := load(p.InputPath)
		var input object
		if err != nil || len(data) > 128<<10 || json.Unmarshal(data, &input) != nil {
			return nil, session.ErrPlanFile
		}
		text, ok := input["bodyText"].(string)
		if !ok || fmt.Sprintf("%x", sha256.Sum256([]byte(text))) != p.BodyHash {
			return nil, session.ErrPlanFile
		}
		p.Body["bodyText"] = text
	}
	manifest, _ := p.Body["attachments"].([]any)
	if len(manifest) != len(p.Files) {
		return nil, session.ErrPlanFile
	}
	contents := make([][]byte, len(p.Files))
	for i, f := range p.Files {
		item, _ := manifest[i].(object)
		if item["sha256"] != f.SHA || item["filename"] != filepath.Base(f.Path) {
			return nil, session.ErrPlanFile
		}
		data, err := load(f.Path)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != f.SHA {
			return nil, clierr.New("EMAIL_PLAN_STALE", "Attachment changed. Preview again.", 1)
		}
		contents[i] = data
	}
	for i, data := range contents {
		manifest[i].(object)["contentBase64"] = base64.StdEncoding.EncodeToString(data)
	}
	out, err := c.call(ctx, api.Call{Method: "POST", Path: "operations/commit", Body: p.Body, Headers: map[string]string{"X-Idempotency-Key": id}})
	result, _ := out["result"].(object)
	recordID, _ := result["id"].(string)
	status, _ := result["status"].(string)
	if errors.Is(err, api.ErrOutcomeUnknown) || err == nil && (out["requestId"] != id || strings.TrimSpace(recordID) == "" || strings.TrimSpace(status) == "") {
		unknown := clierr.New("EMAIL_SEND_OUTCOME_UNKNOWN", "Do not resend. Check sa2 email operations get --request-id "+id, 1)
		unknown.RequestID = id
		return nil, unknown
	}
	return out, err
}
func (c client) download(ctx context.Context, req api.Call, path string) (any, error) {
	req.Path = "/api/email/" + req.Path
	req.Headers = map[string]string{"Accept": "application/octet-stream"}
	var n int64
	err := c.API.Stream(ctx, c.Origin, c.Token, req, func(res *http.Response) error {
		if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/octet-stream") {
			return api.ErrInvalidResponse
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return clierr.Argument
		}
		n, err = io.Copy(f, io.LimitReader(res.Body, 50<<20+1))
		closeErr := f.Close()
		if err != nil || closeErr != nil || n > 50<<20 {
			os.Remove(path)
			return api.ErrInvalidResponse
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return object{"path": path, "bytes": n}, nil
}

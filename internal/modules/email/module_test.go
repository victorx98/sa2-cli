package email

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/contracts"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const id = "11111111-1111-4111-8111-111111111111"

func execute(t *testing.T, transport testkit.Transport, argv ...string) (any, error) {
	t.Helper()
	cmd, rest, ok := app.NewRegistry(Module).Lookup(append([]string{"email"}, argv...))
	if !ok {
		t.Fatal("missing route")
	}
	inv, err := cmd.Parse(rest)
	if err != nil {
		return nil, err
	}
	return inv.Run(context.Background(), app.Env{Origin: "https://api.example.org", Token: []byte("test"), Identity: api.Identity{ID: id}, API: api.Client{HTTP: &http.Client{Transport: transport}}})
}
func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}
func TestReadsAndFlags(t *testing.T) {
	calls := 0
	transport := func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 2 && r.URL.Path == "/api/email/emails/"+id+"/content" {
			return response(`{"bodyText":"marker"}`), nil
		}
		if calls < 4 {
			if r.Method != "GET" || r.URL.Path != "/api/email/emails/"+id {
				t.Fatal(r.URL)
			}
			return response(`{"id":"mail","bodyHtml":"sensitive","isRead":false,"token":"secret"}`), nil
		}
		b, _ := io.ReadAll(r.Body)
		if r.Method != "PUT" || string(b) != `{"value":true}` || r.URL.Path != "/api/email/operations/emails/"+id+"/read" {
			t.Fatal(r.URL, string(b))
		}
		return response(`{"isRead":true}`), nil
	}
	out, err := execute(t, transport, "inbox", "get", "--id", id)
	if err != nil || out.(object)["bodyText"] != "marker" {
		t.Fatal(out, err)
	}
	for _, confirm := range [][]string{nil, {"--confirm"}} {
		_, err = execute(t, transport, append([]string{"inbox", "set-read", "--id", id, "--value", "true"}, confirm...)...)
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}
func TestComposePlan(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input")
	plan := filepath.Join(dir, "plan")
	if err := os.WriteFile(input, []byte(`{"accountId":"`+id+`","subject":"hello","toAddress":"to@example.org","bodyText":"text"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var request string
	calls := 0
	transport := func(r *http.Request) (*http.Response, error) {
		calls++
		var m object
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			t.Fatal(err)
		}
		if calls == 1 {
			if r.URL.Path != "/api/email/operations/preview" {
				t.Fatal(r.URL)
			}
			request = m["requestId"].(string)
			return response(fmt.Sprintf(`{"requestId":%q,"params":{}}`, request)), nil
		}
		if r.URL.Path != "/api/email/operations/commit" || m["bodyText"] != "text" || m["requestId"] != request || r.Header.Get("X-Idempotency-Key") != request {
			t.Fatal(r.URL)
		}
		return response(fmt.Sprintf(`{"requestId":%q,"result":{"id":"record","status":"sending"}}`, request)), nil
	}
	if _, err := execute(t, transport, "compose", "--input", input, "--confirm"); err == nil {
		t.Fatal("missing plan accepted")
	}
	if _, err := execute(t, transport, "compose", "--input", input, "--out", plan); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(plan)
	if err != nil || strings.Contains(string(stored), "bodyText") {
		t.Fatal("compose plan contains body")
	}
	if _, err := execute(t, transport, "reply", "--plan", plan, "--confirm"); err == nil {
		t.Fatal("wrong action accepted")
	}
	if _, err := execute(t, transport, "compose", "--plan", plan, "--confirm"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestAttachmentsAndStalePlan(t *testing.T) {
	calls := 0
	transport := func(r *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return response(`[{"filename":"resume.pdf","fileUrl":"secret"}]`), nil
		case 2:
			var m object
			if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
				t.Fatal(err)
			}
			return response(fmt.Sprintf(`{"requestId":%q,"params":{"toAddress":"reply@example.org","subject":"Re: hello","bodyText":"private"}}`, m["requestId"])), nil
		default:
			t.Fatal("unexpected upload or submission")
			return nil, nil
		}
	}
	out, err := execute(t, transport, "attachments", "list", "--id", id)
	if err != nil || strings.Contains(fmt.Sprint(out), "secret") {
		t.Fatal(out, err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "attachment")
	input := filepath.Join(dir, "input")
	plan := filepath.Join(dir, "plan")
	write := func(path, s string) {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, "original")
	write(input, fmt.Sprintf(`{"bodyText":"test","attachments":[{"path":%q}]}`, path))
	preview, err := execute(t, transport, "reply", "--id", id, "--input", input, "--out", plan)
	if err != nil {
		t.Fatal(err)
	}
	params := preview.(object)["params"].(object)
	if params["toAddress"] != "reply@example.org" || params["subject"] != "Re: hello" || params["bodyText"] != nil {
		t.Fatal(params)
	}
	write(path, "changed")
	stored, err := os.ReadFile(plan)
	if err != nil || strings.Contains(string(stored), "bodyText") {
		t.Fatal("compose plan contains body")
	}
	if _, err := execute(t, transport, "reply", "--plan", plan, "--confirm"); err == nil {
		t.Fatal("sent modified file")
	}
}

func TestContractCoverage(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(contracts.EmailOpenAPI, &spec); err != nil {
		t.Fatal(err)
	}
	check := func(method, path string) {
		if spec.Paths["/api/email/"+path][strings.ToLower(method)] == nil {
			t.Errorf("missing %s %s", method, path)
		}
	}
	for _, r := range routes {
		if r.method == "PLAN" || r.method == "LOCAL" {
			continue
		}
		path := strings.NewReplacer("sync/jobs/:id", "sync/jobs/{jobId}", ":id", "{id}", ":attachment-id", "{attachmentId}", ":student-id", "{studentId}", ":request-id", "{requestId}").Replace(r.path)
		if strings.HasPrefix(path, "operations/emails/") {
			path = "operations/emails/{id}/{field}"
		}
		check(r.method, path)
	}
	check("get", "emails/{id}/content")
	for _, name := range []string{"preview", "commit"} {
		check("post", "operations/"+name)
	}
}

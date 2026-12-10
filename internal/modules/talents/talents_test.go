package talents

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestTwoStepStatusChange(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	dir := t.TempDir()
	body := filepath.Join(dir, "status.json")
	plan := filepath.Join(dir, "change.plan")
	if err := os.WriteFile(body, []byte(`{"status":"active"}`), 0600); err != nil {
		t.Fatal(err)
	}
	status := "pending"
	patches := 0
	e := app.Env{Origin: "https://example.test", Identity: api.Identity{ID: id}, Token: []byte("test"), API: api.Client{HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/talents/"+id && r.URL.Path != "/api/talents/"+id+"/status" {
			t.Fatalf("wrong path %s", r.URL.Path)
		}
		if r.Method == "PATCH" {
			patches++
			status = "active"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"` + id + `","status":"` + status + `","basicInfo":{},"educations":[],"workExperiences":[],"highlights":[],"relatives":[],"collaborationPreferences":[]}`)), Header: http.Header{}}, nil
	})}}}
	preview, err := parse([]string{"status", "--id", id, "--data", body, "--out", plan})
	if err != nil {
		t.Fatal(err)
	}
	result, err := run(context.Background(), e, preview, false)
	if err != nil {
		t.Fatal(err)
	}
	changes := result.(map[string]any)["changes"].([]change)
	if len(changes) != 1 || changes[0].Old != "pending" || changes[0].New != "active" || patches != 0 {
		t.Fatalf("wrong preview %#v", changes)
	}
	confirm, err := parse([]string{"status", "--id", id, "--plan", plan, "--confirm"})
	if err != nil {
		t.Fatal(err)
	}
	status = "changed"
	if _, err := run(context.Background(), e, confirm, true); err != errChanged || patches != 0 {
		t.Fatalf("stale plan submitted: %v", err)
	}
	status = "pending"
	result, err = run(context.Background(), e, confirm, true)
	if err != nil {
		t.Fatal(err)
	}
	if patches != 1 || result.(map[string]any)["submitted"] != true {
		t.Fatal("plan was not submitted exactly once")
	}
}

func TestCreateAndDeletePreviewShowEachField(t *testing.T) {
	created := changesFor(options{action: "highlight-add"}, nil, map[string]any{"title": "研究项目", "sortOrder": 2})
	if len(created) != 2 || created[0].Field != "sortOrder" || created[0].Old != "无" || created[1].Field != "title" || created[1].New != "研究项目" {
		t.Fatalf("create preview: %#v", created)
	}
	deleted := changesFor(options{action: "relative-delete"}, map[string]any{"id": "record", "relation": "parent"}, nil)
	if len(deleted) != 1 || deleted[0].Field != "relation" || deleted[0].Old != "parent" || deleted[0].New != "无" {
		t.Fatalf("delete preview: %#v", deleted)
	}
	if table := changeTable(created); !strings.Contains(table, "| title | 无 | 研究项目 |") {
		t.Fatalf("table does not show readable old/new values: %s", table)
	}
}

func TestPreviewResolvesOldAndNewSchoolNames(t *testing.T) {
	const oldID = "11111111-1111-4111-8111-111111111111"
	const nextID = "22222222-2222-4222-8222-222222222222"
	requests := 0
	e := app.Env{Origin: "https://example.test", Token: []byte("test"), API: api.Client{HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Path != "/api/talents/colleges" || r.URL.Query().Get("id") != nextID {
			t.Fatalf("unexpected lookup %s", r.URL.String())
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"id":"` + nextID + `","nameZh":"新学校","nameEn":"New School"}]`)), Header: http.Header{}}, nil
	})}}}
	old := map[string]any{"schoolId": oldID, "schoolNameZh": "旧学校", "schoolNameEn": "Old School"}
	changes := changesFor(options{action: "education-update"}, old, map[string]any{"schoolId": nextID})
	if err := enrichChangeLabels(context.Background(), e, old, changes); err != nil {
		t.Fatal(err)
	}
	if requests != 1 || !strings.Contains(changes[0].OldDisplay, "旧学校") || !strings.Contains(changes[0].OldDisplay, "Old School") || !strings.Contains(changes[0].NewDisplay, "新学校") || !strings.Contains(changes[0].NewDisplay, "New School") {
		t.Fatalf("labels missing: %#v", changes)
	}
	if table := changeTable(changes); !strings.Contains(table, "中文：新学校；English：New School；ID："+nextID) {
		t.Fatalf("bilingual preview missing: %s", table)
	}
}

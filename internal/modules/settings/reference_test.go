package settings

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestReferenceRoutes(t *testing.T) {
	cases := []struct {
		args         []string
		method, path string
	}{
		{[]string{"colleges", "list"}, "GET", "/api/reference/colleges"},
		{[]string{"majors", "update", "--id", "abc", "--body-file", "x"}, "PATCH", "/api/reference/majors/abc"},
		{[]string{"major-categories", "delete", "--id", "abc"}, "DELETE", "/api/reference/major-categories/abc"},
		{[]string{"major-categories", "get", "--id", "abc"}, "GET", "/api/reference/major-categories/abc"},
		{[]string{"schools", "get", "--id", "abc"}, "GET", "/api/reference/schools/abc"},
		{[]string{"companies", "update", "--id", "abc", "--body-file", "x"}, "PUT", "/api/reference/companies/abc"},
		{[]string{"industries", "create", "--body-file", "x"}, "POST", "/api/reference/industries"},
		{[]string{"job-categories", "list"}, "GET", "/api/reference/job-categories"},
		{[]string{"job-titles", "list"}, "GET", "/api/reference/job-titles"},
		{[]string{"dictionaries", "list", "--dict-type", "ethnicity", "--all"}, "GET", "/api/dictionaries/ethnicity/items"},
		{[]string{"dictionaries", "delete", "--dict-type", "ethnicity", "--id", "abc"}, "DELETE", "/api/dictionaries/ethnicity/items/abc"},
		{[]string{"dictionaries", "get", "--dict-type", "ethnicity", "--id", "abc"}, "GET", "/api/dictionaries/ethnicity/items/abc"},
		{[]string{"service-types", "list", "--all"}, "GET", "/api/dictionaries/service-types/all"},
		{[]string{"service-types", "create", "--body-file", "x"}, "POST", "/api/dictionaries/service-types"},
		{[]string{"service-types", "delete", "--id", "abc"}, "DELETE", "/api/dictionaries/service-types/abc"},
	}
	for _, tc := range cases {
		o, err := parseReference(tc.args)
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		method, path := o.route()
		if method != tc.method || path != tc.path {
			t.Errorf("%v => %s %s", tc.args, method, path)
		}
	}
}

func TestReferenceNewResourcesRequireAdmin(t *testing.T) {
	a := client{}
	file := filepath.Join(t.TempDir(), "item.json")
	if err := os.WriteFile(file, []byte(`{"nameZh":"示例"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, resource := range []string{"major-categories", "dictionaries", "service-types"} {
		args := []string{resource, "create", "--body-file", file}
		if resource == "dictionaries" {
			args = append(args, "--dict-type", "ethnicity")
		}
		o, err := parseReference(args)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.runReference(context.Background(), "http://localhost:8080", nil, []string{"SysSettingMgr"}, o, false); err == nil {
			t.Errorf("%s allowed SysSettingMgr write", resource)
		}
		result, err := a.runReference(context.Background(), "http://localhost:8080", nil, []string{"Admin"}, o, false)
		if err != nil || result.(map[string]any)["preview"] != true {
			t.Errorf("%s Admin preview failed: %v", resource, err)
		}
	}
}

func TestReferenceWriteRequiresRoleAndConfirmation(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodPost || r.URL.Path != "/api/reference/companies" || r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"created"}`))
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "company.json")
	if err := os.WriteFile(file, []byte(`{"nameCn":"Example"}`), 0600); err != nil {
		t.Fatal(err)
	}
	a := client{API: api.Client{HTTP: server.Client()}}
	o, err := parseReference([]string{"companies", "create", "--body-file", file})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.runReference(context.Background(), server.URL, []byte("token"), []string{"Counselor"}, o, false); err == nil {
		t.Fatal("counselor may not write")
	}
	preview, err := a.runReference(context.Background(), server.URL, []byte("token"), []string{"SysSettingMgr"}, o, false)
	if err != nil {
		t.Fatal(err)
	}
	if preview.(map[string]any)["preview"] != true || requests != 0 {
		t.Fatal("preview sent a write")
	}
	o.confirm = true
	result, err := a.runReference(context.Background(), server.URL, []byte("token"), []string{"Admin"}, o, true)
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]string
	if json.Unmarshal(result.(json.RawMessage), &row) != nil || row["id"] != "created" || requests != 1 {
		t.Fatalf("unexpected result %v, requests %d", result, requests)
	}
}

func TestReferenceDeleteSendsNoJSONNullBody(t *testing.T) {
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/reference/colleges/record-id" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"id":"record-id","status":"active"}`))
			return
		}
		writes++
		if r.Method != http.MethodDelete {
			t.Errorf("unexpected method %s", r.Method)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) != 0 || r.Header.Get("Content-Type") != "" {
			t.Errorf("DELETE sent a body: %q, content type %q, error %v", body, r.Header.Get("Content-Type"), err)
		}
		_, _ = w.Write([]byte(`{"id":"record-id","status":"inactive"}`))
	}))
	defer server.Close()
	o, err := parseReference([]string{"colleges", "delete", "--id", "record-id"})
	if err != nil {
		t.Fatal(err)
	}
	a := client{API: api.Client{HTTP: server.Client()}}
	preview, err := a.runReference(context.Background(), server.URL, []byte("token"), []string{"Admin"}, o, false)
	if err != nil || writes != 0 {
		t.Fatalf("preview sent a write: %v, writes %d", err, writes)
	}
	if got := preview.(map[string]any)["table"].(string); !strings.Contains(got, "| status | active | inactive |") {
		t.Fatalf("unexpected preview table: %s", got)
	}
	if _, err := a.runReference(context.Background(), server.URL, []byte("token"), []string{"Admin"}, o, true); err != nil || writes != 1 {
		t.Fatalf("delete failed: %v, writes %d", err, writes)
	}
}

func TestReferenceUpdatePreviewShowsOldAndNewValues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/reference/companies/record-id" {
			t.Errorf("preview sent unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"record-id","nameCn":"旧公司","status":"active"}`))
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "company.json")
	if err := os.WriteFile(file, []byte(`{"nameCn":"新公司"}`), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseReference([]string{"companies", "update", "--id", "record-id", "--body-file", file})
	if err != nil {
		t.Fatal(err)
	}
	a := client{API: api.Client{HTTP: server.Client()}}
	preview, err := a.runReference(context.Background(), server.URL, []byte("token"), []string{"Admin"}, o, false)
	if err != nil {
		t.Fatal(err)
	}
	got := preview.(map[string]any)["table"].(string)
	if !strings.Contains(got, "| nameCn | 旧公司 | 新公司 |") || strings.Contains(got, "| status |") {
		t.Fatalf("unexpected preview table: %s", got)
	}
}

func TestIndustryDeletePreviewReadsStatusFromList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/reference/industries" {
			t.Errorf("preview sent unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"target","nameZh":"教育","status":"active"}],"totalPages":1}`))
	}))
	defer server.Close()
	o, err := parseReference([]string{"industries", "delete", "--id", "target"})
	if err != nil {
		t.Fatal(err)
	}
	a := client{API: api.Client{HTTP: server.Client()}}
	preview, err := a.runReference(context.Background(), server.URL, []byte("token"), []string{"Admin"}, o, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := preview.(map[string]any)["table"].(string); !strings.Contains(got, "| status | active | inactive |") {
		t.Fatalf("unexpected preview table: %s", got)
	}
}

func TestReferenceRejectsUnsafeArguments(t *testing.T) {
	for _, args := range [][]string{
		{"dictionaries", "list", "--dict-type", "../foo"},
		{"companies", "delete", "--id", "x/y"},
		{"service-types", "get", "--id", "x", "--all"},
		{"schools", "create", "--body-file", "x", "--id", "other"},
	} {
		if _, err := parseReference(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestReferenceSearchUsesResourceQuery(t *testing.T) {
	for _, tc := range []struct{ resource, key string }{{"schools", "text"}, {"majors", "text"}, {"companies", "search"}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
				t.Errorf("GET %s unexpectedly sent a body", r.URL.Path)
			}
			if r.URL.Query().Get(tc.key) != "Example" || r.URL.Query().Get("page") != "2" && tc.resource != "schools" {
				t.Errorf("unexpected query for %s: %s", tc.resource, r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[]`))
		}))
		args := []string{tc.resource, "list", "--search", "Example"}
		if tc.resource != "schools" {
			args = append(args, "--page", "2")
		}
		o, err := parseReference(args)
		if err != nil {
			t.Fatal(err)
		}
		a := client{API: api.Client{HTTP: server.Client()}}
		if _, err := a.runReference(context.Background(), server.URL, []byte("token"), nil, o, false); err != nil {
			t.Fatal(err)
		}
		server.Close()
	}
}

package rawapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestParseRequest(t *testing.T) {
	o, err := parse([]string{"GET", "/api/students/listOfCounselorView", "--params", `{"scope":"all","page":1,"active":true,"status":["A","B"]}`})
	if err != nil {
		t.Fatal(err)
	}
	if o.params.Get("scope") != "all" || o.params.Get("page") != "1" || o.params.Get("active") != "true" || len(o.params["status"]) != 2 {
		t.Fatalf("unexpected params: %v", o.params)
	}
	for _, args := range [][]string{
		{"GET", "https://other.example/api/students"},
		{"GET", "/api/../auth/refresh"},
		{"GET", "/api/students?scope=all"},
		{"GET", "/api/students", "--confirm"},
		{"GET", "/api/students", "--params", `{"nested":{"x":1}}`},
	} {
		if _, err := parse(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestRunUsesCurrentSessionAndPreviewsWrites(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/api/students/listOfCounselorView" || r.URL.Query().Get("scope") != "all" || r.Header.Get("Authorization") != "Bearer current-token" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"s1"}],"total":1}`))
	}))
	defer server.Close()
	env := app.Env{API: api.Client{HTTP: server.Client()}, Origin: server.URL, Token: []byte("current-token")}
	o, err := parse([]string{"GET", "/api/students/listOfCounselorView", "--params", `{"scope":"all"}`})
	if err != nil {
		t.Fatal(err)
	}
	result, err := run(context.Background(), env, o, true)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(result.(json.RawMessage), &body); err != nil || body.Total != 1 {
		t.Fatalf("unexpected result: %v %v", result, err)
	}
	o, err = parse([]string{"POST", "/api/students"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = run(context.Background(), env, o, false)
	if err != nil || calls != 1 {
		t.Fatalf("preview sent request: calls=%d err=%v", calls, err)
	}
}

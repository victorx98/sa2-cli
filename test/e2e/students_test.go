package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/victorx98/sa2-cli/cmd/sa2/commands"
	"github.com/victorx98/sa2-cli/internal/app"
)

func TestStudentsListRejectsStudentBeforeRosterRequest(t *testing.T) {
	api := new(fixture)
	api.set(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected roster request: %s", r.URL.Path)
		w.WriteHeader(http.StatusForbidden)
	})
	h := startHarness(t, api.serve)
	h.login()
	h.expect(h.command("", "", "students", "list"), 3, "PREFLIGHT_ROLE_FORBIDDEN")
}

func TestStudentsListUsesSignedInScope(t *testing.T) {
	api := new(fixture)
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/refresh" {
			writeJSON(w, 200, map[string]any{
				"accessToken": mockAccess, "refreshToken": mockRefresh,
				"user": map[string]any{"id": boundaryID, "email": "243099926@qq.com", "roles": []map[string]string{{"enName": "counselor"}}},
			})
			return
		}
		api.serve(w, r)
	})
	api.set(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/students/listOfCounselorView" ||
			r.Header.Get("Authorization") != "Bearer "+mockAccess {
			t.Errorf("unexpected roster request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		query := r.URL.Query()
		if len(query) != 3 || query.Get("scope") != "mine" {
			t.Errorf("unexpected roster filters: %v", query)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch query.Get("page") + "/" + query.Get("pageSize") {
		case "1/20":
			_, _ = w.Write([]byte(`{"data":[],"total":0,"page":1,"pageSize":20,"totalPages":0}`))
		case "2/1":
			_, _ = w.Write([]byte(`{"data":[{"id":"11111111-1111-4111-8111-111111111111","nameZh":"示例学生","nameEn":null,"email":"private@example.test"}],"total":2,"page":2,"pageSize":1,"totalPages":2}`))
		default:
			t.Errorf("unexpected pagination: %v", query)
			w.WriteHeader(http.StatusBadRequest)
		}
	})

	h.expect(h.command("", "", "students", "list"), 3, "LOGIN_REQUIRED")
	h.login()
	empty := h.expect(h.command("", "", "students", "list"), 0, "")
	if string(empty) != `{"page":1,"pageSize":20,"students":[],"total":0,"totalPages":0}` {
		t.Fatalf("unexpected empty page: %s", empty)
	}

	data := h.expect(h.command("", "", "students", "list", "--page", "2", "--page-size", "1"), 0, "")
	var result struct {
		Students   []map[string]any `json:"students"`
		Total      int              `json:"total"`
		Page       int              `json:"page"`
		PageSize   int              `json:"pageSize"`
		TotalPages int              `json:"totalPages"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || result.Page != 2 || result.PageSize != 1 || result.TotalPages != 2 || len(result.Students) != 1 {
		t.Fatalf("unexpected roster page: %s", data)
	}
	student := result.Students[0]
	if name, ok := student["nameEn"]; !ok || name != nil || len(student) != 3 || student["id"] != boundaryID || student["nameZh"] != "示例学生" {
		t.Fatalf("unexpected student projection: %s", data)
	}

	api.set(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	h.expect(h.command("", "", "students", "list"), 1, "FORBIDDEN")
}

func TestStudentsListValidatesArgumentsBeforeAuthentication(t *testing.T) {
	for _, args := range [][]string{
		{"students", "list", "--page", "0"},
		{"students", "list", "--page-size", "101"},
		{"students", "list", "--scope", "all"},
		{"students", "list", "--counselor-id", boundaryID},
	} {
		var out bytes.Buffer
		runner := app.App{Registry: commands.Registry(), Out: &out}
		if code := runner.Run(t.Context(), args); code != 2 || !bytes.Contains(out.Bytes(), []byte(`"INVALID_ARGUMENT"`)) {
			t.Fatalf("%v: exit=%d output=%s", args, code, out.String())
		}
	}
}

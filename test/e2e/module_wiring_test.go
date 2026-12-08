package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func TestRegisteredModulesPreviewAndSubmit(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login", "/api/auth/refresh":
			writeJSON(w, 200, map[string]any{"accessToken": mockAccess, "refreshToken": mockRefresh,
				"user": map[string]any{"id": boundaryID, "email": "243099926@qq.com", "roles": []map[string]string{{"enName": "Admin"}, {"enName": "Counselor"}}}})
			return
		}
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+mockAccess {
			t.Errorf("missing command credential")
		}
		switch r.URL.Path {
		case "/api/reference/companies":
			if r.Method != "GET" {
				t.Errorf("unexpected method %s", r.Method)
			}
			writeJSON(w, 200, []map[string]string{{"name": "Example"}})
		case "/api/services/mock-interviews/" + boundaryID + "/cancel":
			body := decodeBody(t, r)
			if r.Method != "POST" || body["reason"] != "rescheduling" {
				t.Errorf("unexpected cancel request %s %v", r.Method, body)
			}
			writeJSON(w, 200, map[string]bool{"cancelled": true})
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	h.login()
	payload := h.expect(h.command("", "", "reference", "companies", "list", "--search", "Example"), 0, "")
	var companies []struct{ Name string }
	if err := json.Unmarshal(payload, &companies); err != nil || len(companies) != 1 || companies[0].Name != "Example" {
		t.Fatalf("company list: %s", payload)
	}
	path := filepath.Join(h.dir, "sample.txt")
	plan := filepath.Join(h.dir, "upload.plan")
	if err := os.WriteFile(path, []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	payload = h.expect(h.command("", "", "files", "upload", "--file", path, "--out", plan), 0, "")
	var file struct {
		Submitted bool
		Plan      string
	}
	if err := json.Unmarshal(payload, &file); err != nil || file.Submitted || file.Plan != plan {
		t.Fatalf("file preview: %s", payload)
	}
	if _, err := os.Stat(plan); err != nil {
		t.Fatal(err)
	}
	cancel := []string{"interviews", "op", "mock-cancel", "--id", boundaryID}
	for _, flags := range [][]string{
		{"--reason", "rescheduling"},
		{"--reason", "rescheduling", "--confirm=false"},
		{"--reason", "--confirm"},
	} {
		payload = h.expect(h.command("", "", append(slices.Clone(cancel), flags...)...), 0, "")
		var preview struct {
			Submitted bool
			Reason    string
		}
		if err := json.Unmarshal(payload, &preview); err != nil || preview.Submitted || preview.Reason != flags[1] {
			t.Fatalf("interview preview for %v: %s", flags, payload)
		}
	}
	h.expect(h.command("", "", append(cancel, "--reason", "rescheduling", "--confirm")...), 0, "")
	mu.Lock()
	defer mu.Unlock()
	want := []string{"GET /api/reference/companies?search=Example", "POST /api/services/mock-interviews/" + boundaryID + "/cancel"}
	if !slices.Equal(requests, want) {
		t.Fatalf("requests=%v want=%v", requests, want)
	}
}

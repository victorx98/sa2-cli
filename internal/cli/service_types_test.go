package cli

import (
	"bytes"
	"net/http"
	"testing"
)

func TestServiceTypesUsesSignedInSession(t *testing.T) {
	backend := new(fixture)
	h := startHarness(t, backend.serve)
	backend.set(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+mockAccess {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/api/dictionaries/service-types":
			_, _ = w.Write([]byte(`{"data":[{"code":"counseling","name":"咨询","description":null}]}`))
		case "/api/dictionaries/service-types/all":
			_, _ = w.Write([]byte(`[{"id":"11111111-1111-4111-8111-111111111111","code":"counseling","name":"咨询","description":null,"status":"INACTIVE"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	h.expect(h.command("", "", "service-types", "list"), 3, "LOGIN_REQUIRED")
	h.login()
	active := h.expect(h.command("", "", "service-types", "list"), 0, "")
	if !bytes.Contains(active, []byte(`"code":"counseling"`)) || bytes.Contains(active, []byte(`"status"`)) {
		t.Fatalf("unexpected active types: %s", active)
	}
	all := h.expect(h.command("", "", "service-types", "list", "--all"), 0, "")
	if !bytes.Contains(all, []byte(`"status":"INACTIVE"`)) {
		t.Fatalf("unexpected all types: %s", all)
	}
}

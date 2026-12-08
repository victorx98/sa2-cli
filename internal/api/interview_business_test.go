package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInterviewReprocessAcceptsEmpty202(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/services/mock-interviews/11111111-1111-4111-8111-111111111111/reevaluate" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client := Client{HTTP: NewHTTPClient()}
	err := client.Business(t.Context(), server.URL, []byte("test"), http.MethodPost, "/api/services/mock-interviews/11111111-1111-4111-8111-111111111111/reevaluate", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
}

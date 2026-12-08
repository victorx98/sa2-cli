package mockinterviews

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

func TestInterviewReprocessAcceptsEmpty202(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	const path = "/api/services/mock-interviews/" + id
	var requests []string
	httpClient := &http.Client{Transport: testkit.Transport(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.URL.Path == path {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"` + id + `"}`))}, nil
		}
		return &http.Response{StatusCode: http.StatusAccepted, Body: http.NoBody}, nil
	})}
	cmd, args, ok := app.NewRegistry(Module).Lookup([]string{"interviews", "reevaluate", "--id", id, "--confirm"})
	if !ok {
		t.Fatal("reevaluate not registered")
	}
	command, err := cmd.Parse(args)
	if err != nil {
		t.Fatal(err)
	}
	result, err := command.Run(t.Context(), app.Env{API: api.Client{HTTP: httpClient}, Origin: "https://fixture.invalid", Token: []byte("test"), Identity: api.Identity{Roles: []string{"Counselor"}}})
	if err != nil {
		t.Fatal(err)
	}
	data := result.(map[string]any)
	if !slices.Equal(requests, []string{"GET " + path, "POST " + path + "/reevaluate"}) || data["submitted"] != true || data["processing"] != true {
		t.Fatalf("requests=%v result=%v", requests, data)
	}
}

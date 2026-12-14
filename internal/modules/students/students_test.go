package students

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestCountStudentsUsesContractStudentMetric(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/admin/measure-views/query" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var request struct {
			Config struct {
				Source  string
				Metrics []struct{ Aggregation string }
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Config.Source != "contracts" ||
			len(request.Config.Metrics) != 1 || request.Config.Metrics[0].Aggregation != "studentCount" {
			t.Errorf("expected distinct students from contracts, got %+v (%v)", request.Config, err)
		}
		fmt.Fprint(w, `{"totals":[42]}`)
	}))
	defer server.Close()
	got, err := (client{api.Client{HTTP: server.Client()}}).countStudents(t.Context(), server.URL, []byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	result := got.(map[string]any)
	if result["total"] != 42 || result["scope"] != "students_with_contracts" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

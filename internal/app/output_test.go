package app

import (
	"encoding/json"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestBusinessErrorIncludesServerDetails(t *testing.T) {
	problem := publicError(&api.BusinessError{Status: 400, Code: "API_ERROR", Message: "nameZh or nameEn is required"})
	raw, err := json.Marshal(problem)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result["code"] != "API_ERROR" || result["message"] != "nameZh or nameEn is required" || result["httpStatus"] != float64(400) {
		t.Fatalf("unexpected output: %s", raw)
	}
}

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

func TestBusinessErrorKeepsStructuredServerDetails(t *testing.T) {
	details := json.RawMessage(`{"candidateCount":1,"duplicates":[{"candidateKey":"k","matchToken":"t"}]}`)
	problem := publicError(&api.BusinessError{Status: 409, Code: "DUPLICATE_JOB_APPLICATION_REVIEW_REQUIRED", Message: "Review matches.", Details: details})
	raw, err := json.Marshal(problem)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Code    string
		Details struct {
			CandidateCount int
			Duplicates     []map[string]string
		}
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Code != "DUPLICATE_JOB_APPLICATION_REVIEW_REQUIRED" ||
		result.Details.CandidateCount != 1 || result.Details.Duplicates[0]["matchToken"] != "t" {
		t.Fatalf("unexpected output: %s", raw)
	}
}

func TestBusinessErrorOutputsRestrictedFields(t *testing.T) {
	problem := publicError(&api.BusinessError{Status: 403, Code: "FIELD_WRITE_FORBIDDEN", RestrictedFields: []string{"/sectionVisibility"}})
	raw, err := json.Marshal(problem)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	paths := result["restrictedFields"].([]any)
	if len(paths) != 1 || paths[0] != "/sectionVisibility" {
		t.Fatalf("restricted fields lost: %s", raw)
	}
}

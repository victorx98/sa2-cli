package catalog

import (
	"errors"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func TestRequestBodyWithPathParametersAndComponentReferences(t *testing.T) {
	const schema = `{"type":"object","properties":{"details":{"$ref":"#/components/schemas/Detail"}}}`
	const doc = `{"paths":{
		"x-catalog-version":"1",
		"/students":{"parameters":[{"in":"query","name":"text"}],"get":{}},
		"/milestone":{"parameters":[],"patch":{"requestBody":{"$ref":"#/components/requestBodies/Patch"}}}},
		"components":{"requestBodies":{
			"Patch":{"$ref":"#/components/requestBodies/Shared~1Body"},
			"Shared/Body":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/DTO"}}}}},
			"schemas":{"DTO":` + schema + `,"Detail":{"type":"string"}}}}`
	got, err := requestBody([]byte(doc), "PATCH", "/milestone")
	if err != nil || string(got) != schema {
		t.Fatalf("schema=%s err=%v", got, err)
	}
}

func TestUnresolvableRequestBody(t *testing.T) {
	for _, ref := range []string{"#/components/requestBodies/Missing", "#/components/requestBodies/Loop", "#/components/schemas/Other", "external.json"} {
		doc := `{"paths":{"/p":{"post":{"requestBody":{"$ref":"` + ref + `"}}}},"components":{"requestBodies":{"Loop":{"$ref":"#/components/requestBodies/Loop"}}}}`
		if _, err := requestBody([]byte(doc), "POST", "/p"); !errors.Is(err, api.ErrInvalidResponse) {
			t.Errorf("reference %s: %v", ref, err)
		}
	}
}

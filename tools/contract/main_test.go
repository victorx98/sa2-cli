package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProjectDependencies(t *testing.T) {
	var doc map[string]any
	raw := `{
		"openapi":"3.0.0", "info":{"title":"SA2","version":"1"},
		"security":[{"bearer":[]}],
		"paths":{"/used":{"post":{"responses":{"200":{"$ref":"#/components/responses/OK"}}},"get":{}}, "/other":{"get":{}}},
		"components":{
			"responses":{"OK":{"schema":{"$ref":"#/components/schemas/User"}}},
			"schemas":{"User":{"properties":{"manager":{"$ref":"#/components/schemas/User"}}},"Unrelated":{}},
			"securitySchemes":{"bearer":{"type":"http","scheme":"bearer"}}
		}
	}`
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	operations := []operation{{Method: "post", Path: "/used"}}
	selected, err := project(doc, operations)
	if err != nil {
		t.Fatal(err)
	}
	paths := object(selected["paths"])
	components := object(selected["components"])
	if len(paths) != 1 || len(object(paths["/used"])) != 1 ||
		len(object(components["schemas"])) != 1 ||
		object(components["schemas"])["User"] == nil ||
		object(components["securitySchemes"])["bearer"] == nil {
		t.Fatal("projection must include only selected operations and their transitive dependencies")
	}
	delete(object(object(doc["components"])["schemas"]), "User")
	if _, err := project(doc, operations); err == nil {
		t.Fatal("projection accepted a missing component")
	}
	if _, err := project(doc, []operation{{Method: "delete", Path: "/used"}}); err == nil {
		t.Fatal("projection accepted a missing operation")
	}
}

func TestRuntimeChecksAllOperationsAndReferencedProperties(t *testing.T) {
	var pinned, live map[string]any
	docs := `{"openapi":"3.0.0","info":{},"paths":{"/book":{"get":{"responses":{"200":{"$ref":"#/components/schemas/Receipt"}}}},"/other":{"post":{}}},"components":{"schemas":{"Receipt":{"description":"old","properties":{"description":{"type":"string"}}}}}}`
	for _, target := range []*map[string]any{&pinned, &live} {
		if err := json.Unmarshal([]byte(docs), target); err != nil {
			t.Fatal(err)
		}
	}
	ops := []operation{{"get", "/book"}, {"post", "/other"}}
	receipt := object(object(object(live["components"])["schemas"])["Receipt"])
	receipt["description"] = "new documentation"
	if err := compareOperations(ops, pinned, live); err != nil {
		t.Fatal(err)
	}
	delete(object(receipt["properties"]), "description")
	delete(object(live["paths"]), "/other")
	err := compareOperations(ops, pinned, live)
	if err == nil || !strings.Contains(err.Error(), "GET /book") || !strings.Contains(err.Error(), "POST /other") {
		t.Fatalf("missing independent differences: %v", err)
	}
}

func TestRuntimeReviewContractWithGeneratedAccess(t *testing.T) {
	const base = `{
		"openapi":"3.0.0","info":{},
		"paths":{"/applications":{"post":{"responses":{"409":{"$ref":"#/components/schemas/Review"}}}}},
		"components":{"schemas":{"Review":{"properties":{
			"code":{"type":"string","enum":["DUPLICATE_JOB_APPLICATION_REVIEW_REQUIRED"]},
			"windowDays":{"type":"number"}
		}}}}
	}`
	var pinned, live map[string]any
	for _, doc := range []*map[string]any{&pinned, &live} {
		if err := json.Unmarshal([]byte(base), doc); err != nil {
			t.Fatal(err)
		}
	}
	op := []operation{{"post", "/applications"}}
	post := func(doc map[string]any) map[string]any {
		return object(object(object(doc["paths"])["/applications"])["post"])
	}
	props := func(doc map[string]any) map[string]any {
		return object(object(object(object(doc["components"])["schemas"])["Review"])["properties"])
	}
	post(pinned)["x-sa2-access"] = map[string]any{"auth": "jwt"}
	object(props(pinned)["windowDays"])["x-sa2-visible-roles"] = []any{"admin"}
	if err := compareOperations(op, pinned, live); err != nil {
		t.Fatal(err)
	}
	if post(pinned)["x-sa2-access"] == nil || object(props(pinned)["windowDays"])["x-sa2-visible-roles"] == nil {
		t.Fatal("comparison mutated the pinned permissions")
	}
	post(live)["x-sa2-access"] = map[string]any{"auth": "public"}
	if compareOperations(op, pinned, live) == nil {
		t.Fatal("missed changed access")
	}
	delete(post(live), "x-sa2-access")
	object(live["paths"])["/other"] = map[string]any{"get": map[string]any{"x-sa2-access": map[string]any{"auth": "jwt"}}}
	if compareOperations(op, pinned, live) == nil {
		t.Fatal("missed missing policy on an API that publishes access rules")
	}
	delete(object(live["paths"]), "/other")
	object(props(live)["windowDays"])["x-sa2-visible-roles"] = []any{"student"}
	if compareOperations(op, pinned, live) == nil {
		t.Fatal("missed changed field visibility")
	}
	delete(object(props(live)["windowDays"]), "x-sa2-visible-roles")
	object(props(live)["code"])["enum"] = []any{"OTHER_CONFLICT"}
	if compareOperations(op, pinned, live) == nil {
		t.Fatal("missed changed review code")
	}
	object(props(live)["code"])["enum"] = object(props(pinned)["code"])["enum"]
	delete(props(live), "windowDays")
	if compareOperations(op, pinned, live) == nil {
		t.Fatal("missed missing review window")
	}
}

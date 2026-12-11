// Package catalog reads operation schemas from the versioned CLI contract.
package catalog

import (
	"encoding/json"
	"strings"

	"github.com/victorx98/sa2-cli/contracts"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func RequestBody(method, path string) (json.RawMessage, error) {
	return requestBody(contracts.OpenAPI, method, path)
}

func StudentContractRequestBody(method, path string) (json.RawMessage, error) {
	return requestBody(contracts.StudentContractsOpenAPI, method, path)
}

func StudentContractSchema(name string) (json.RawMessage, error) {
	var document struct {
		Components struct {
			Schemas map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal(contracts.StudentContractsOpenAPI, &document); err != nil {
		return nil, api.ErrInvalidResponse
	}
	return resolveComponent(document.Components.Schemas[name], "schemas", document.Components.Schemas)
}

func requestBody(raw []byte, method, path string) (json.RawMessage, error) {
	var document struct {
		Paths      map[string]json.RawMessage
		Components struct {
			RequestBodies map[string]json.RawMessage
			Schemas       map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, api.ErrInvalidResponse
	}
	var pathItem map[string]json.RawMessage
	if err := json.Unmarshal(document.Paths[path], &pathItem); err != nil {
		return nil, api.ErrInvalidResponse
	}
	var operation struct{ RequestBody json.RawMessage }
	if err := json.Unmarshal(pathItem[strings.ToLower(method)], &operation); err != nil {
		return nil, api.ErrInvalidResponse
	}
	resolved, err := resolveComponent(operation.RequestBody, "requestBodies", document.Components.RequestBodies)
	if err != nil {
		return nil, err
	}
	var body struct {
		Content map[string]struct{ Schema json.RawMessage }
	}
	if err := json.Unmarshal(resolved, &body); err != nil {
		return nil, api.ErrInvalidResponse
	}
	return resolveComponent(body.Content["application/json"].Schema, "schemas", document.Components.Schemas)
}

// Only follow references to the object itself. References inside a schema are part of its public representation.
func resolveComponent(raw json.RawMessage, group string, components map[string]json.RawMessage) (json.RawMessage, error) {
	seen := make(map[string]bool)
	for {
		var obj *struct {
			Ref string `json:"$ref"`
		}
		if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
			return nil, api.ErrInvalidResponse
		}
		if obj.Ref == "" {
			return raw, nil
		}
		name, ok := strings.CutPrefix(obj.Ref, "#/components/"+group+"/")
		if !ok || name == "" || strings.Contains(name, "/") || seen[name] {
			return nil, api.ErrInvalidResponse
		}
		seen[name] = true
		raw = components[strings.NewReplacer("~1", "/", "~0", "~").Replace(name)]
	}
}

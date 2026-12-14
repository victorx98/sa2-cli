// Package catalog reads operation schemas from the versioned CLI contract.
package catalog

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"github.com/victorx98/sa2-cli/contracts"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func RequestBody(method, path string) (json.RawMessage, error) {
	return requestBody(contracts.OpenAPI, method, path)
}

func StudentContractRequestBody(method, path string) (json.RawMessage, error) {
	return requestBody(contracts.StudentContractsOpenAPI, method, path)
}

// GapRequestBody includes the nested components referenced by the root schema.
func GapRequestBody(method, path string) (map[string]json.RawMessage, error) {
	return requestBodyWithComponents(contracts.GapAnalysisOpenAPI, method, path)
}

// PlacementRequestBody includes the nested components referenced by the root schema.
func PlacementRequestBody(method, path string) (map[string]json.RawMessage, error) {
	return requestBodyWithComponents(contracts.PlacementOpenAPI, method, path)
}

func requestBodyWithComponents(doc []byte, method, path string) (map[string]json.RawMessage, error) {
	raw, err := requestBody(doc, method, path)
	if err != nil {
		return nil, err
	}
	var result map[string]json.RawMessage
	var document struct {
		Components struct {
			Schemas map[string]json.RawMessage
		}
	}
	if json.Unmarshal(raw, &result) != nil || json.Unmarshal(doc, &document) != nil {
		return nil, api.ErrInvalidResponse
	}
	referenced := make(map[string]json.RawMessage)
	var include func(json.RawMessage) error
	include = func(raw json.RawMessage) error {
		var node any
		if json.Unmarshal(raw, &node) != nil {
			return api.ErrInvalidResponse
		}
		return visitRefs(node, func(name string) error {
			if _, seen := referenced[name]; seen {
				return nil
			}
			part, ok := document.Components.Schemas[name]
			if !ok {
				return api.ErrInvalidResponse
			}
			referenced[name] = part
			return include(part)
		})
	}
	if err := include(raw); err != nil {
		return nil, err
	}
	if len(referenced) != 0 {
		components, err := json.Marshal(map[string]any{"schemas": referenced})
		if err != nil {
			return nil, err
		}
		result["components"] = components
	}
	return result, nil
}

func visitRefs(node any, include func(string) error) error {
	switch value := node.(type) {
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok {
			if name, ok := strings.CutPrefix(ref, "#/components/schemas/"); ok {
				if err := include(name); err != nil {
					return err
				}
			}
		}
		for _, child := range value {
			if err := visitRefs(child, include); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := visitRefs(child, include); err != nil {
				return err
			}
		}
	}
	return nil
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

// Parameter is a path or query parameter declared by an operation.
type Parameter struct {
	Name     string          `json:"name"`
	In       string          `json:"in"`
	Required bool            `json:"required"`
	Schema   json.RawMessage `json:"schema"`
}

// PlacementParameters lists the path-level and operation-level parameters.
func PlacementParameters(method, path string) ([]Parameter, error) {
	paths, err := placementPaths()
	if err != nil {
		return nil, err
	}
	return parameters(paths, method, path)
}

// StudentRecordsRequestBody includes the nested components referenced by the root schema.
func StudentRecordsRequestBody(method, path string) (map[string]json.RawMessage, error) {
	return requestBodyWithComponents(contracts.StudentRecordsOpenAPI, method, path)
}

// StudentRecordsParameters lists the path-level and operation-level parameters.
func StudentRecordsParameters(method, path string) ([]Parameter, error) {
	paths, err := studentRecordsPaths()
	if err != nil {
		return nil, err
	}
	return parameters(paths, method, path)
}

// InterviewKnowledgeRequestBody includes the nested components referenced by the root schema.
func InterviewKnowledgeRequestBody(method, path string) (map[string]json.RawMessage, error) {
	return requestBodyWithComponents(contracts.InterviewKnowledgeOpenAPI, method, path)
}

// InterviewKnowledgeParameters lists the path-level and operation-level parameters.
func InterviewKnowledgeParameters(method, path string) ([]Parameter, error) {
	paths, err := interviewKnowledgePaths()
	if err != nil {
		return nil, err
	}
	return parameters(paths, method, path)
}

// The generated commands read many operations when the registry is built, so
// each document is decoded once per process rather than once per operation.
var placementPaths = sync.OnceValues(func() (map[string]map[string]json.RawMessage, error) {
	return decodePaths(contracts.PlacementOpenAPI)
})

var studentRecordsPaths = sync.OnceValues(func() (map[string]map[string]json.RawMessage, error) {
	return decodePaths(contracts.StudentRecordsOpenAPI)
})

var interviewKnowledgePaths = sync.OnceValues(func() (map[string]map[string]json.RawMessage, error) {
	return decodePaths(contracts.InterviewKnowledgeOpenAPI)
})

func decodePaths(raw []byte) (map[string]map[string]json.RawMessage, error) {
	var document struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, api.ErrInvalidResponse
	}
	return document.Paths, nil
}

func parameters(paths map[string]map[string]json.RawMessage, method, path string) ([]Parameter, error) {
	item, ok := paths[path]
	operation, declared := item[strings.ToLower(method)]
	if !ok || !declared {
		return nil, api.ErrInvalidResponse
	}
	var shared []Parameter
	if common, ok := item["parameters"]; ok && json.Unmarshal(common, &shared) != nil {
		return nil, api.ErrInvalidResponse
	}
	var op struct{ Parameters []Parameter }
	if json.Unmarshal(operation, &op) != nil {
		return nil, api.ErrInvalidResponse
	}
	result := append([]Parameter(nil), op.Parameters...)
	for _, p := range shared {
		if !slices.ContainsFunc(op.Parameters, func(o Parameter) bool { return o.Name == p.Name && o.In == p.In }) {
			result = append(result, p)
		}
	}
	return result, nil
}

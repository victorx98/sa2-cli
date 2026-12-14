package catalog

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/victorx98/sa2-cli/contracts"
)

type AccessOperation struct {
	ID      string                 `json:"id"`
	Key     string                 `json:"key"`
	Service string                 `json:"service"`
	Method  string                 `json:"method"`
	Path    string                 `json:"path"`
	Access  json.RawMessage        `json:"access,omitempty"`
	Fields  map[string]FieldAccess `json:"fields,omitempty"`
}

type FieldAccess struct {
	VisibleRoles  []string `json:"visibleRoles,omitempty"`
	MaskedRoles   []string `json:"maskedRoles,omitempty"`
	WritableRoles []string `json:"writableRoles,omitempty"`
}

// AccessOperations describes the API operations pinned in this CLI build.
func AccessOperations(service string) ([]AccessOperation, error) {
	selected := make(map[string]AccessOperation)
	for _, raw := range [][]byte{contracts.OpenAPI, contracts.StudentContractsOpenAPI,
		contracts.GapAnalysisOpenAPI, contracts.PlacementOpenAPI, contracts.StudentDocumentsOpenAPI,
		contracts.StudentRecordsOpenAPI, contracts.EmailOpenAPI, contracts.FinancialOpenAPI, contracts.MonthlyReportsOpenAPI} {
		var doc struct {
			Components struct {
				Schemas map[string]json.RawMessage `json:"schemas"`
			} `json:"components"`
			Paths map[string]map[string]struct {
				OperationID string          `json:"operationId"`
				Access      json.RawMessage `json:"x-sa2-access"`
				Responses   map[string]struct {
					Content map[string]struct {
						Schema struct {
							Ref string `json:"$ref"`
						} `json:"schema"`
					} `json:"content"`
				} `json:"responses"`
				RequestBody struct {
					Content map[string]struct {
						Schema struct {
							Ref string `json:"$ref"`
						} `json:"schema"`
					} `json:"content"`
				} `json:"requestBody"`
			} `json:"paths"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
		for path, methods := range doc.Paths {
			parts := strings.Split(strings.TrimPrefix(path, "/api/"), "/")
			name := parts[0]
			if name == "" {
				continue
			}
			for method, operation := range methods {
				if operation.OperationID == "" {
					continue
				}
				if service != "" && service != name {
					continue
				}
				key := operation.OperationID
				if path == "/api/reports/students/{studentId}/monthly-service-reports" && method == "get" {
					key = "reports.monthly.get"
				}
				selected[method+" "+path] = AccessOperation{ID: operation.OperationID, Key: key, Service: name,
					Method: strings.ToUpper(method), Path: path, Access: operation.Access,
					Fields: collectFieldAccess(doc.Components.Schemas, operation.Responses["200"].Content["application/json"].Schema.Ref, operation.RequestBody.Content["application/json"].Schema.Ref)}
			}
		}
	}
	all := make([]AccessOperation, 0, len(selected))
	for _, operation := range selected {
		all = append(all, operation)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Path != all[j].Path {
			return all[i].Path < all[j].Path
		}
		return all[i].Method < all[j].Method
	})
	return all, nil
}

func collectFieldAccess(schemas map[string]json.RawMessage, refs ...string) map[string]FieldAccess {
	fields := make(map[string]FieldAccess)
	for _, ref := range refs {
		name, ok := strings.CutPrefix(ref, "#/components/schemas/")
		if !ok {
			continue
		}
		var schema struct {
			Properties map[string]struct {
				VisibleRoles  []string `json:"x-sa2-visible-roles"`
				MaskedRoles   []string `json:"x-sa2-masked-roles"`
				WritableRoles []string `json:"x-sa2-writable-roles"`
			} `json:"properties"`
		}
		if json.Unmarshal(schemas[name], &schema) != nil {
			continue
		}
		for key, value := range schema.Properties {
			if len(value.VisibleRoles)+len(value.MaskedRoles)+len(value.WritableRoles) > 0 {
				fields["/"+key] = FieldAccess{VisibleRoles: value.VisibleRoles, MaskedRoles: value.MaskedRoles, WritableRoles: value.WritableRoles}
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

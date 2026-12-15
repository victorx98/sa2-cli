package catalog

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/victorx98/sa2-cli/contracts"
)

type AccessOperation struct {
	ID          string                 `json:"id"`
	Key         string                 `json:"key"`
	Service     string                 `json:"service"`
	Method      string                 `json:"method"`
	Path        string                 `json:"path"`
	Summary     string                 `json:"summary,omitempty"`
	Description string                 `json:"description,omitempty"`
	Access      json.RawMessage        `json:"access,omitempty"`
	Fields      map[string]FieldAccess `json:"fields,omitempty"`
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
		contracts.StudentRecordsOpenAPI, contracts.EmailOpenAPI, contracts.FinancialOpenAPI,
		contracts.MonthlyReportsOpenAPI, contracts.PermissionsOpenAPI} {
		var doc struct {
			Components struct {
				Schemas map[string]json.RawMessage `json:"schemas"`
			} `json:"components"`
			Paths map[string]map[string]struct {
				OperationID string          `json:"operationId"`
				Summary     string          `json:"summary"`
				Description string          `json:"description"`
				Access      json.RawMessage `json:"x-sa2-access"`
				Responses   map[string]struct {
					Content map[string]struct {
						Schema struct {
							Ref   string `json:"$ref"`
							Items struct {
								Ref string `json:"$ref"`
							} `json:"items"`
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
					Method: strings.ToUpper(method), Path: path, Summary: operation.Summary, Description: operation.Description, Access: operation.Access,
					Fields: collectFieldAccess(doc.Components.Schemas,
						operation.Responses["200"].Content["application/json"].Schema.Ref,
						operation.Responses["200"].Content["application/json"].Schema.Items.Ref,
						operation.RequestBody.Content["application/json"].Schema.Ref)}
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
	var visit func(ref, prefix string, stack map[string]bool)
	visit = func(ref, prefix string, stack map[string]bool) {
		name, ok := strings.CutPrefix(ref, "#/components/schemas/")
		if !ok || stack[name] {
			return
		}
		var schema struct {
			Properties map[string]struct {
				Ref   string `json:"$ref"`
				Items struct {
					Ref string `json:"$ref"`
				} `json:"items"`
				VisibleRoles  []string `json:"x-sa2-visible-roles"`
				MaskedRoles   []string `json:"x-sa2-masked-roles"`
				WritableRoles []string `json:"x-sa2-writable-roles"`
			} `json:"properties"`
		}
		if json.Unmarshal(schemas[name], &schema) != nil {
			return
		}
		stack[name] = true
		for key, value := range schema.Properties {
			path := prefix + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
			if len(value.VisibleRoles)+len(value.MaskedRoles)+len(value.WritableRoles) > 0 {
				current := fields[path]
				if len(value.VisibleRoles) > 0 {
					current.VisibleRoles = value.VisibleRoles
				}
				if len(value.MaskedRoles) > 0 {
					current.MaskedRoles = value.MaskedRoles
				}
				if len(value.WritableRoles) > 0 {
					current.WritableRoles = value.WritableRoles
				}
				fields[path] = current
			}
			visit(value.Ref, path, stack)
			visit(value.Items.Ref, path+"/*", stack)
		}
		delete(stack, name)
	}
	for _, ref := range refs {
		visit(ref, "", make(map[string]bool))
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

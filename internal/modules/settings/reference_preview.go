package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

type referenceChange struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

func (a client) referencePreview(ctx context.Context, origin string, token []byte, o referenceOptions, method, path string, body map[string]any) (any, error) {
	current := map[string]any{}
	if o.action != "create" {
		var err error
		current, err = a.referenceCurrent(ctx, origin, token, o, path)
		if err != nil {
			return nil, err
		}
	}
	changes := make([]referenceChange, 0, len(body)+1)
	switch o.action {
	case "create", "update":
		keys := make([]string, 0, len(body))
		for key := range body {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			old := "无"
			if o.action == "update" {
				value, ok := current[key]
				old = displayReferenceValue(value, ok)
			}
			changes = append(changes, referenceChange{Field: key, Old: old, New: displayReferenceValue(body[key], true)})
		}
	case "delete":
		field, target := referenceDeleteState(o.resource)
		if field == "" {
			return nil, &api.BusinessError{Status: http.StatusBadRequest, Code: "UNSUPPORTED_REFERENCE_DELETE", Message: "Delete preview requires a known status field."}
		}
		value, ok := current[field]
		changes = append(changes, referenceChange{Field: field, Old: displayReferenceValue(value, ok), New: target})
	}
	var table strings.Builder
	table.WriteString("| 字段 | 旧值 | 新值 |\n| --- | --- | --- |")
	for _, change := range changes {
		fmt.Fprintf(&table, "\n| %s | %s | %s |", escapeReferenceCell(change.Field), escapeReferenceCell(change.Old), escapeReferenceCell(change.New))
	}
	return map[string]any{
		"preview": true, "method": method, "path": path, "resource": o.resource,
		"id": o.id, "changes": changes, "table": table.String(),
	}, nil
}

func (a client) referenceCurrent(ctx context.Context, origin string, token []byte, o referenceOptions, path string) (map[string]any, error) {
	if o.resource == "industries" {
		return a.referenceIndustryCurrent(ctx, origin, token, o.id)
	}
	raw, err := a.callReference(ctx, origin, token, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	return decodeReferenceObject(raw.(json.RawMessage))
}

func (a client) referenceIndustryCurrent(ctx context.Context, origin string, token []byte, id string) (map[string]any, error) {
	for page := 1; ; page++ {
		query := url.Values{"page": {fmt.Sprint(page)}, "pageSize": {"100"}}
		raw, err := a.callReference(ctx, origin, token, http.MethodGet, "/api/reference/industries", query, nil)
		if err != nil {
			return nil, err
		}
		var result struct {
			Data       []map[string]any `json:"data"`
			TotalPages int              `json:"totalPages"`
		}
		if json.Unmarshal(raw.(json.RawMessage), &result) != nil || result.Data == nil {
			return nil, api.ErrInvalidResponse
		}
		for _, row := range result.Data {
			if row["id"] == id {
				return row, nil
			}
		}
		if page >= result.TotalPages || len(result.Data) == 0 {
			return nil, &api.BusinessError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Industry not found."}
		}
	}
}

func decodeReferenceObject(raw json.RawMessage) (map[string]any, error) {
	var row map[string]any
	if json.Unmarshal(raw, &row) != nil || row == nil {
		return nil, api.ErrInvalidResponse
	}
	if wrapped, ok := row["data"].(map[string]any); ok {
		return wrapped, nil
	}
	return row, nil
}

func referenceDeleteState(resource string) (string, string) {
	switch resource {
	case "companies":
		return "status", "deleted"
	case "dictionaries":
		return "isActive", "false"
	case "service-types":
		return "status", "INACTIVE"
	case "colleges", "majors", "major-categories", "industries", "job-categories", "job-titles":
		return "status", "inactive"
	default:
		return "", ""
	}
}

func displayReferenceValue(value any, present bool) string {
	if !present {
		return "未返回"
	}
	if value == nil {
		return "无"
	}
	switch v := value.(type) {
	case string:
		if v == "" {
			return "无"
		}
		return v
	case bool:
		return fmt.Sprint(v)
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return "未返回"
		}
		return string(encoded)
	}
}

func escapeReferenceCell(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(value, "|", "\\|"), "\r", " "), "\n", " ")
}

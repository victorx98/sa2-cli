package contracts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const (
	contractSchemaPath = "/api/students/{studentId}/service-records/contracts/{contractId}"
	catalogProducts    = "/api/products"
	adminProducts      = "/api/admin/product-management/products"
	adminTemplates     = "/api/admin/product-management/sop-templates"
)

type client struct {
	env   app.Env
	admin bool
}

func authorized(e app.Env, action string) (client, error) {
	roles := e.Identity.Roles
	admin := slices.ContainsFunc(roles, func(s string) bool { return strings.EqualFold(s, "admin") })
	counselor := slices.ContainsFunc(roles, func(s string) bool { return strings.EqualFold(s, "counselor") })
	if !admin && strings.HasPrefix(action, "products sop-") {
		return client{}, forbidden("Product SOP management requires an SA2 administrator.")
	}
	if !admin && !counselor {
		return client{}, forbidden("This command requires an authorized SA2 counselor or administrator.")
	}
	return client{env: e, admin: admin}, nil
}

func forbidden(message string) error {
	return &api.BusinessError{Code: "FORBIDDEN", Status: http.StatusForbidden, Message: message}
}

func missing(message string) error {
	return &api.BusinessError{Code: "NOT_FOUND", Status: http.StatusNotFound, Message: message}
}

type object map[string]json.RawMessage

func (r object) text(key string) string {
	var value string
	_ = json.Unmarshal(r[key], &value)
	return value
}

func readSchema(context.Context, app.Env) (any, error) {
	schema, err := catalog.StudentContractRequestBody(http.MethodPatch, contractSchemaPath)
	if err != nil {
		return nil, err
	}
	closingSurvey, err := catalog.StudentContractSchema("ClosingSurveyDecisionDto")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"requestBody": schema, "method": http.MethodPatch, "path": contractSchemaPath,
		"components": map[string]any{"schemas": map[string]any{"ClosingSurveyDecisionDto": closingSurvey}},
	}, nil
}

func (c client) call(ctx context.Context, method, path string, query url.Values, body any, output any) error {
	return c.env.API.Call(ctx, c.env.Origin, c.env.Token, api.Call{
		Method: method, Path: path, Query: query, Body: body,
		MissingRoute: clierr.New("CONTRACTS_API_NOT_DEPLOYED", "The selected environment lacks this contract, entitlement or product operation.", 1),
	}, output)
}

func (c client) read(ctx context.Context, o options) (any, error) {
	t := o.target
	query := o.query
	var path string
	switch o.action {
	case "contracts list":
		path = "/api/contracts/students/" + t.StudentID + "/with-stats"
	case "contracts get":
		return c.contract(ctx, t)
	case "entitlements balance":
		var rows []object
		err := c.call(ctx, http.MethodGet, "/api/students/"+t.StudentID+"/contracts", query, nil, &rows)
		if err == nil && rows == nil {
			return nil, api.ErrInvalidResponse
		}
		return map[string]any{"balances": rows}, err
	case "entitlements ledger":
		query.Set("studentId", t.StudentID)
		query.Set("includeBookingDetails", "false")
		var page struct {
			Data       []object `json:"data"`
			Total      int      `json:"total"`
			Page       int      `json:"page"`
			PageSize   int      `json:"pageSize"`
			TotalPages int      `json:"totalPages"`
		}
		if err := c.call(ctx, http.MethodGet, "/api/contracts/service-ledgers", query, nil, &page); err != nil {
			return nil, err
		}
		if page.Data == nil {
			return nil, api.ErrInvalidResponse
		}
		for i, row := range page.Data {
			page.Data[i] = project(row, "ledgerId", "studentId", "serviceType",
				"serviceTypeName", "quantity", "type", "source", "balanceAfter", "createdAt")
		}
		return page, nil
	case "products list":
		path = catalogProducts
	case "products get":
		path = catalogProducts + "/" + t.ProductID
	case "products sop-mappings list":
		path = adminProducts
	case "products sop-templates list":
		rows, err := c.templates(ctx)
		return map[string]any{"templates": rows}, err
	default:
		return nil, clierr.Argument
	}
	var result object
	err := c.call(ctx, http.MethodGet, path, query, nil, &result)
	if err == nil && result == nil {
		return nil, api.ErrInvalidResponse
	}
	return result, err
}

func project(row object, keys ...string) object {
	result := make(object, len(keys))
	for _, key := range keys {
		if value, ok := row[key]; ok {
			result[key] = value
		}
	}
	return result
}

func selectID(rows []object, key, id string) (object, bool) {
	for _, row := range rows {
		if strings.EqualFold(row.text(key), id) {
			return row, true
		}
	}
	return nil, false
}

func serviceRecordsPath(studentID string) string {
	return "/api/students/" + studentID + "/service-records"
}

type serviceRecords struct {
	Contracts []object `json:"contracts"`
}

func (r serviceRecords) contract(id string) (object, error) {
	if r.Contracts == nil {
		return nil, api.ErrInvalidResponse
	}
	row, ok := selectID(r.Contracts, "contractId", id)
	if !ok {
		return nil, missing("No such contract for the selected student.")
	}
	return row, nil
}

func (c client) contract(ctx context.Context, t target) (object, error) {
	var records serviceRecords
	if err := c.call(ctx, http.MethodGet, serviceRecordsPath(t.StudentID), nil, nil, &records); err != nil {
		return nil, err
	}
	return records.contract(t.ContractID)
}

func (c client) templates(ctx context.Context) ([]object, error) {
	var rows []object
	err := c.call(ctx, http.MethodGet, adminTemplates, nil, nil, &rows)
	if err == nil && rows == nil {
		return nil, api.ErrInvalidResponse
	}
	return rows, err
}

func (c client) mappingRows(ctx context.Context, name string) ([]object, error) {
	keyword := []rune(name)
	if len(keyword) > 100 {
		keyword = keyword[:100]
	}
	query := url.Values{"keyword": {string(keyword)}, "pageSize": {"100"}}
	matching := []object{}
	for page := 1; ; page++ {
		query.Set("page", fmt.Sprint(page))
		var result struct {
			Items    []object `json:"items"`
			Total    int      `json:"total"`
			PageSize int      `json:"pageSize"`
		}
		if err := c.call(ctx, http.MethodGet, adminProducts, query, nil, &result); err != nil {
			return nil, err
		}
		if result.Items == nil || result.PageSize <= 0 {
			return nil, api.ErrInvalidResponse
		}
		for _, row := range result.Items {
			if trimServerSpace(row.text("name")) == name {
				matching = append(matching, project(row, "id", "code", "name", "sopPending", "sopTemplate"))
			}
		}
		if len(result.Items) == 0 || page > (result.Total-1)/result.PageSize {
			break
		}
	}
	slices.SortFunc(matching, func(a, b object) int { return strings.Compare(a.text("id"), b.text("id")) })
	return matching, nil
}

func trimServerSpace(value string) string {
	return strings.TrimFunc(value, func(r rune) bool {
		return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff'
	})
}

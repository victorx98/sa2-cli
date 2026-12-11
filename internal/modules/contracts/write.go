package contracts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const planTTL = 15 * time.Minute

type writePlan struct {
	Target target          `json:"target"`
	Body   object          `json:"body"`
	Before json.RawMessage `json:"before"`
}

func (c client) write(ctx context.Context, o options, decision app.Decision) (any, error) {
	kind := o.action
	if decision {
		return c.confirm(ctx, kind, o.plan)
	}

	p, err := o.draft()
	if err != nil {
		return nil, err
	}
	state, err := c.current(ctx, kind, p)
	if err != nil {
		return nil, err
	}
	p.Before = jsonValue(state)
	if kind == "contracts team replace" && p.Target.Role == "daitou" {
		p.Body["expectedUserIds"] = jsonValue(state.(teamState).UserIDs)
	}
	stored, err := app.PreviewPlan(o.out, kind, c.env.Origin, c.env.Identity.ID, planTTL, p)
	if err != nil {
		return nil, err
	}
	output := map[string]any{
		"preview": true, "planFile": o.out, "expiresAt": stored.ExpiresAt,
		"target": p.Target, "before": p.Before, "proposed": p.Body,
	}
	if team, ok := state.(teamState); ok {
		var wanted []string
		_ = json.Unmarshal(p.Body["userIds"], &wanted)
		output["addedUserIds"] = difference(wanted, team.UserIDs)
		output["removedUserIds"] = difference(team.UserIDs, wanted)
	}
	return output, nil
}

func (c client) confirm(ctx context.Context, action, file string) (any, error) {
	var p writePlan
	err := app.ConfirmPlan(file, action, c.env.Origin, c.env.Identity.ID, &p)
	if errors.Is(err, app.ErrStalePlan) {
		return nil, clierr.New("INVALID_PLAN_FILE", "Use an unexpired plan for this account, origin and command.", 2)
	}
	if err != nil {
		return nil, err
	}
	state, err := c.current(ctx, action, p)
	if err != nil {
		return nil, err
	}
	if !sameJSON(jsonValue(state), p.Before) {
		return nil, clierr.New("STALE_CONTRACT_PLAN", "The target has changed. Preview the operation again.", 1)
	}
	if team, ok := state.(teamState); ok && p.Target.Role == "daitou" {
		p.Body["expectedUserIds"] = jsonValue(team.UserIDs)
	}
	if group, ok := state.(sopGroup); ok {
		ids, valid := productIDs(group.Products)
		if !valid {
			return nil, api.ErrInvalidResponse
		}
		p.Body["expectedProductName"] = jsonValue(group.Name)
		p.Body["expectedProductIds"] = jsonValue(ids)
	}
	result, err := c.submit(ctx, action, p)
	if errors.Is(err, api.ErrOutcomeUnknown) {
		problem := clierr.New("OUTCOME_UNKNOWN", "The write may have applied. Read the same target before retrying.", 1)
		problem.Details = map[string]any{"action": action, "target": p.Target}
		if code := p.Body.text("code"); code != "" {
			problem.Details["templateCode"] = code
		}
		return nil, problem
	}
	return result, err
}

func sameJSON(a, b json.RawMessage) bool {
	var first, second any
	return json.Unmarshal(a, &first) == nil && json.Unmarshal(b, &second) == nil && reflect.DeepEqual(first, second)
}

func difference(first, second []string) []string {
	ids := []string{}
	for _, id := range first {
		if !slices.Contains(second, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (p writePlan) route(action string) (string, string, error) {
	t := p.Target
	if !t.valid() || len(p.Body) == 0 {
		return "", "", clierr.Argument
	}
	switch action {
	case "contracts update", "contracts team replace", "entitlements set-total":
		if t.StudentID == "" || t.ContractID == "" {
			return "", "", clierr.Argument
		}
		path := serviceRecordsPath(t.StudentID) + "/contracts/" + t.ContractID
		switch action {
		case "contracts update":
			return http.MethodPatch, path, nil
		case "contracts team replace":
			if t.Role != "" {
				return http.MethodPut, path + "/team/" + t.Role, nil
			}
		case "entitlements set-total":
			if t.ServiceType != "" {
				return http.MethodPut, path + "/entitlements/" + url.PathEscape(t.ServiceType), nil
			}
		}
	case "products sop-mappings set":
		if t.ProductID != "" && t.TemplateID != "" && p.Body.text("sopTemplateId") == t.TemplateID {
			return http.MethodPatch, adminProducts + "/" + t.ProductID + "/sop-template/confirmed", nil
		}
	case "products sop-templates create":
		return http.MethodPost, adminTemplates, nil
	case "products sop-templates update":
		if t.TemplateID != "" {
			return http.MethodPatch, adminTemplates + "/" + t.TemplateID, nil
		}
	case "products sop-templates set-active":
		if t.TemplateID != "" {
			return http.MethodPatch, adminTemplates + "/" + t.TemplateID + "/status", nil
		}
	}
	return "", "", clierr.Argument
}

type teamState struct {
	UserIDs []string `json:"userIds"`
}

func contractTeam(record object, role string) (teamState, error) {
	var team map[string][]object
	if json.Unmarshal(record["team"], &team) != nil || team[role] == nil {
		return teamState{}, api.ErrInvalidResponse
	}
	current := teamState{UserIDs: make([]string, 0, len(team[role]))}
	for _, member := range team[role] {
		id := member.text("id")
		if !args.UUID(id) {
			return teamState{}, api.ErrInvalidResponse
		}
		current.UserIDs = append(current.UserIDs, strings.ToLower(id))
	}
	slices.Sort(current.UserIDs)
	return current, nil
}

func updateState(record, patch object) object {
	before := project(record, "contractId", "contractTitle")
	for key := range patch {
		if key != "closingSurvey" {
			before[key] = contractField(record, key)
		}
	}
	if _, changesStatus := patch["studentStatus"]; changesStatus {
		before["actualEndDate"] = record["actualEndDate"]
	}
	return before
}

func contractField(record object, key string) json.RawMessage {
	switch key {
	case "sopTemplateId":
		raw := record["sopTemplate"]
		if string(raw) == "null" {
			return raw
		}
		var sop object
		_ = json.Unmarshal(raw, &sop)
		return sop["id"]
	case "repurchaseLikelihood", "logoService", "mentorSigningPromotion",
		"internalSigningAssist", "signingCommitments", "bonusClasses":
		var agreement object
		_ = json.Unmarshal(record["signingAgreement"], &agreement)
		return agreement[key]
	default:
		return record[key]
	}
}

func verifyContractPatch(record, patch object) bool {
	for key, requested := range patch {
		if key == "closingSurvey" {
			// The server uses the decision only when the status transition requires it.
			continue
		}
		expected := requested
		var value string
		if len(requested) > 0 && requested[0] == '"' && json.Unmarshal(requested, &value) == nil {
			value = trimServerSpace(value)
			switch {
			case value == "":
				expected = jsonValue(nil)
			case key == "sopTemplateId":
				expected = jsonValue(strings.ToLower(value))
			case key == "contractEndDate":
				want, parseErr := time.Parse(time.DateOnly, value)
				got, readErr := time.Parse(time.RFC3339, record.text(key))
				if parseErr != nil || readErr != nil || !want.Equal(got) {
					return false
				}
				continue
			default:
				expected = jsonValue(value)
			}
		}
		if key == "bonusClasses" {
			var classes []string
			if json.Unmarshal(requested, &classes) != nil {
				return false
			}
			normalized := []string{}
			for _, name := range classes {
				name = trimServerSpace(name)
				if name != "" && !slices.Contains(normalized, name) {
					normalized = append(normalized, name)
				}
			}
			expected = jsonValue(normalized)
		}
		if !sameJSON(contractField(record, key), expected) {
			return false
		}
	}
	return true
}

type balanceState struct {
	Exists    bool    `json:"exists"`
	Total     float64 `json:"totalQuantity"`
	Used      float64 `json:"consumedQuantity"`
	Held      float64 `json:"heldQuantity"`
	Available float64 `json:"availableQuantity"`
}

func (c client) balance(ctx context.Context, t target) (balanceState, error) {
	var rows []balanceState
	path := "/api/students/" + t.StudentID + "/contracts/" + t.ContractID +
		"/entitlements/" + url.PathEscape(t.ServiceType) + "/balance"
	if err := c.call(ctx, http.MethodGet, path, nil, nil, &rows); err != nil {
		return balanceState{}, err
	}
	switch len(rows) {
	case 0:
		if rows == nil {
			return balanceState{}, api.ErrInvalidResponse
		}
		return balanceState{}, nil
	case 1:
		rows[0].Exists = true
		return rows[0], nil
	default:
		return balanceState{}, &api.BusinessError{Code: "ENTITLEMENT_AMBIGUOUS", Status: 409, Message: "Several balances matched the selected contract and service type."}
	}
}

type sopGroup struct {
	Name     string   `json:"productName"`
	Products []object `json:"products"`
	Template object   `json:"template"`
}

func productIDs(products []object) ([]string, bool) {
	ids := make([]string, 0, len(products))
	for _, row := range products {
		id := strings.ToLower(row.text("id"))
		if !args.UUID(id) {
			return nil, false
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, len(ids) > 0 && len(ids) == len(slices.Compact(slices.Clone(ids)))
}

func (c client) current(ctx context.Context, action string, p writePlan) (any, error) {
	if _, _, err := p.route(action); err != nil {
		return nil, err
	}
	t := p.Target
	switch action {
	case "contracts update":
		if !c.admin && (p.Body["mentorSigningPromotion"] != nil || p.Body["internalSigningAssist"] != nil) {
			return nil, forbidden("Only administrators can change these signing fields.")
		}
		if err := validatePatch(p.Body); err != nil {
			return nil, err
		}
		record, err := c.contract(ctx, t)
		if err != nil {
			return nil, err
		}
		return updateState(record, p.Body), nil
	case "contracts team replace":
		record, err := c.contract(ctx, t)
		if err != nil {
			return nil, err
		}
		return contractTeam(record, t.Role)
	case "entitlements set-total":
		var total float64
		if !quantityPattern.Match(p.Body["totalQuantity"]) || json.Unmarshal(p.Body["totalQuantity"], &total) != nil {
			return nil, clierr.Argument
		}
		balance, err := c.balance(ctx, t)
		if err == nil && total < balance.Used+balance.Held-1e-9 {
			return nil, &api.BusinessError{Code: "ENTITLEMENT_BELOW_USAGE", Status: http.StatusConflict, Message: "The total cannot be below what has been used plus what is held."}
		}
		return balance, err
	case "products sop-mappings set":
		var product object
		if err := c.call(ctx, http.MethodGet, catalogProducts+"/"+t.ProductID, nil, nil, &product); err != nil {
			return nil, err
		}
		name := trimServerSpace(product.text("name"))
		if name == "" || !strings.EqualFold(product.text("id"), t.ProductID) {
			return nil, api.ErrInvalidResponse
		}
		templates, err := c.templates(ctx)
		if err != nil {
			return nil, err
		}
		template, ok := selectID(templates, "id", t.TemplateID)
		if !ok || string(template["isActive"]) != "true" {
			return nil, clierr.New("INVALID_SOP_TEMPLATE", "Choose an active SOP template.", 1)
		}
		rows, err := c.mappingRows(ctx, name)
		if err != nil {
			return nil, err
		}
		if _, ok := selectID(rows, "id", t.ProductID); !ok {
			return nil, missing("The target product is absent from the matching SOP mappings.")
		}
		if _, valid := productIDs(rows); !valid {
			return nil, api.ErrInvalidResponse
		}
		return sopGroup{Name: name, Products: rows, Template: project(template, "id", "name", "isActive")}, nil
	default:
		rows, err := c.templates(ctx)
		if err != nil {
			return nil, err
		}
		if action == "products sop-templates create" {
			for _, row := range rows {
				if row.text("code") == p.Body.text("code") {
					return nil, &api.BusinessError{Code: "CONFLICT", Status: 409, Message: "An SOP template already uses this code."}
				}
			}
			return object{}, nil
		}
		row, ok := selectID(rows, "id", t.TemplateID)
		if !ok {
			return nil, missing("SOP template not found.")
		}
		return project(row, "id", "code", "name", "defaultMonthlyReportRequired", "isActive", "isFallback", "productCount"), nil
	}
}

func (c client) submit(ctx context.Context, action string, p writePlan) (any, error) {
	method, path, err := p.route(action)
	if err != nil {
		return nil, err
	}
	t := p.Target
	if t.ContractID != "" {
		var records serviceRecords
		if err := c.call(ctx, method, path, nil, p.Body, &records); err != nil {
			return nil, err
		}
		record, err := records.contract(t.ContractID)
		if err != nil {
			return nil, api.ErrOutcomeUnknown
		}
		switch action {
		case "contracts update":
			if !verifyContractPatch(record, p.Body) {
				return nil, api.ErrOutcomeUnknown
			}
		case "contracts team replace":
			team, err := contractTeam(record, t.Role)
			var users []string
			if err != nil || json.Unmarshal(p.Body["userIds"], &users) != nil || !slices.Equal(team.UserIDs, users) {
				return nil, api.ErrOutcomeUnknown
			}
		case "entitlements set-total":
			readback, err := c.balance(ctx, t)
			var wanted float64
			if err != nil || !readback.Exists || json.Unmarshal(p.Body["totalQuantity"], &wanted) != nil || readback.Total != wanted {
				return nil, api.ErrOutcomeUnknown
			}
		}
		return record, nil
	}
	var result object
	if err := c.call(ctx, method, path, nil, p.Body, &result); err != nil {
		return nil, err
	}
	if action == "products sop-mappings set" {
		name := p.Body.text("expectedProductName")
		var expectedIDs []string
		if result.text("productName") != name ||
			json.Unmarshal(p.Body["expectedProductIds"], &expectedIDs) != nil ||
			!sameJSON(result["updatedCount"], jsonValue(len(expectedIDs))) {
			return nil, api.ErrOutcomeUnknown
		}
		rows, err := c.mappingRows(ctx, name)
		currentIDs, valid := productIDs(rows)
		if err != nil || !valid || !slices.Equal(currentIDs, expectedIDs) {
			return nil, api.ErrOutcomeUnknown
		}
		for _, row := range rows {
			var sop object
			if json.Unmarshal(row["sopTemplate"], &sop) != nil ||
				!strings.EqualFold(sop.text("id"), t.TemplateID) || string(row["sopPending"]) != "false" {
				return nil, api.ErrOutcomeUnknown
			}
		}
		return result, nil
	}
	id := result.text("id")
	if !args.UUID(id) || (t.TemplateID != "" && !strings.EqualFold(id, t.TemplateID)) {
		return nil, api.ErrOutcomeUnknown
	}
	rows, err := c.templates(ctx)
	template, ok := selectID(rows, "id", id)
	if err != nil || !ok {
		return nil, api.ErrOutcomeUnknown
	}
	for key, wanted := range p.Body {
		if !sameJSON(template[key], wanted) {
			return nil, api.ErrOutcomeUnknown
		}
	}
	return template, nil
}

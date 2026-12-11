package contracts

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type target struct {
	StudentID   string `json:"studentId,omitempty"`
	ContractID  string `json:"contractId,omitempty"`
	ProductID   string `json:"productId,omitempty"`
	TemplateID  string `json:"sopTemplateId,omitempty"`
	ServiceType string `json:"serviceType,omitempty"`
	Role        string `json:"role,omitempty"`
}

var (
	quantityPattern = regexp.MustCompile(`^(0|[1-9]\d{0,7})(\.\d{1,2})?$`)
	serviceCode     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,49}$`)
	sopCode         = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)
)

func optionalChoice(value string, choices ...string) bool {
	return value == "" || slices.Contains(choices, value)
}

func (t target) valid() bool {
	for _, id := range []string{t.StudentID, t.ContractID, t.ProductID, t.TemplateID} {
		if id != "" && !args.UUID(id) {
			return false
		}
	}
	return (t.ServiceType == "" || serviceCode.MatchString(t.ServiceType)) &&
		optionalChoice(t.Role, "counselor", "counselorAssistant", "salesRep", "bd", "daitou", "supportCounselor")
}

func validDateRange(start, end string) bool {
	var times [2]time.Time
	for i, value := range []string{start, end} {
		if value == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return false
		}
		times[i] = parsed
	}
	return times[0].IsZero() || times[1].IsZero() || !times[1].Before(times[0])
}

func (o options) validateWriteOptions() error {
	switch o.action {
	case "contracts update":
		if o.input != "" {
			return nil
		}
	case "contracts team replace":
		if o.target.Role != "" && (o.users != "") != o.clear {
			_, err := o.teamUsers()
			return err
		}
	case "entitlements set-total":
		if o.target.ServiceType != "" && quantityPattern.MatchString(o.quantity) {
			return nil
		}
	case "products sop-templates create":
		if sopCode.MatchString(o.code) && strings.TrimSpace(o.name) != "" &&
			optionalChoice(o.monthly, "true", "false") {
			return nil
		}
	case "products sop-templates update":
		if (strings.TrimSpace(o.name) != "" || o.monthly != "") &&
			(o.name == "" || strings.TrimSpace(o.name) != "") &&
			optionalChoice(o.monthly, "true", "false") {
			return nil
		}
	case "products sop-templates set-active":
		if o.active == "true" || o.active == "false" {
			return nil
		}
	default:
		return nil
	}
	return clierr.Argument
}

func (o options) teamUsers() ([]string, error) {
	users := []string{}
	if o.clear {
		return users, nil
	}
	for _, id := range strings.Split(o.users, ",") {
		id = strings.ToLower(strings.TrimSpace(id))
		if !args.UUID(id) || slices.Contains(users, id) {
			return nil, clierr.Argument
		}
		users = append(users, id)
	}
	if len(users) > 20 || (len(users) > 1 &&
		slices.Contains([]string{"counselor", "bd", "supportCounselor"}, o.target.Role)) {
		return nil, clierr.Argument
	}
	slices.Sort(users)
	return users, nil
}

func jsonValue(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
}

func (o options) draft() (writePlan, error) {
	p := writePlan{Target: o.target, Body: object{}}
	switch o.action {
	case "contracts update":
		body, err := loadPatch(o.input)
		if err != nil {
			return p, err
		}
		p.Body = body
	case "contracts team replace":
		users, err := o.teamUsers()
		if err != nil {
			return p, err
		}
		p.Body["userIds"] = jsonValue(users)
	case "entitlements set-total":
		p.Body["totalQuantity"] = jsonValue(json.Number(o.quantity))
	case "products sop-mappings set":
		p.Body["sopTemplateId"] = jsonValue(o.target.TemplateID)
	case "products sop-templates create", "products sop-templates update":
		if o.code != "" {
			p.Body["code"] = jsonValue(o.code)
		}
		if o.name != "" {
			p.Body["name"] = jsonValue(strings.TrimSpace(o.name))
		}
		if o.monthly != "" {
			p.Body["defaultMonthlyReportRequired"] = jsonValue(o.monthly == "true")
		}
	case "products sop-templates set-active":
		p.Body["isActive"] = jsonValue(o.active == "true")
	}
	return p, nil
}

func loadPatch(path string) (object, error) {
	const limit = 512 << 10
	file, err := os.Open(path)
	if err != nil {
		return nil, clierr.New("INVALID_INPUT_FILE", "Cannot read the contract update JSON file.", 2)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, clierr.New("INVALID_INPUT_FILE", "Use a regular JSON file smaller than 512 KiB.", 2)
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	var body object
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &body) != nil || len(body) == 0 {
		return nil, clierr.New("INVALID_INPUT_FILE", "Expected a nonempty JSON object for the contract update.", 2)
	}
	return body, nil
}

type property struct {
	Type     string            `json:"type"`
	Enum     []json.RawMessage `json:"enum"`
	Nullable bool              `json:"nullable"`
	Ref      string            `json:"$ref"`
	AllOf    []json.RawMessage `json:"allOf"`
	Items    *property         `json:"items"`
}

func validatePatch(body object) error {
	raw, err := catalog.StudentContractRequestBody("PATCH", contractSchemaPath)
	if err != nil {
		return err
	}
	if err := validatePatchSchema(raw, body); err != nil {
		return err
	}
	if survey := body["closingSurvey"]; survey != nil && string(survey) != "null" {
		if body.text("studentStatus") != "Completed - ended" {
			return clierr.New("INVALID_ARGUMENT", "A closing survey decision requires the Completed - ended status.", 2)
		}
		nested, err := catalog.StudentContractSchema("ClosingSurveyDecisionDto")
		if err != nil {
			return err
		}
		var decision object
		if json.Unmarshal(survey, &decision) != nil {
			return clierr.Argument
		}
		return validatePatchSchema(nested, decision)
	}
	return nil
}

func validatePatchSchema(raw json.RawMessage, body object) error {
	var schema struct {
		Properties map[string]property `json:"properties"`
		Required   []string            `json:"required"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil || schema.Properties == nil {
		return clierr.New("INVALID_API_RESPONSE", "The embedded contract update schema is invalid.", 1)
	}
	for _, key := range schema.Required {
		if _, ok := body[key]; !ok {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("The update requires %s.", key), 2)
		}
	}
	for key, value := range body {
		field, found := schema.Properties[key]
		if !found {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("Unknown contract update field %q.", key), 2)
		}
		if !field.accepts(value) {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("Invalid value for %s.", key), 2)
		}
	}
	return nil
}

func (p property) accepts(raw json.RawMessage) bool {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	if value == nil {
		return p.Nullable
	}
	if len(p.Enum) > 0 {
		return slices.ContainsFunc(p.Enum, func(option json.RawMessage) bool {
			var decoded any
			return json.Unmarshal(option, &decoded) == nil && decoded == value
		})
	}
	switch p.Type {
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "array":
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return false
		}
		for _, item := range items {
			if p.Items != nil && !p.Items.accepts(item) {
				return false
			}
		}
		return true
	}
	if p.Ref != "" || len(p.AllOf) > 0 {
		_, ok := value.(map[string]any)
		return ok
	}
	return true
}

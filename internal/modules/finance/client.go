package finance

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type object = map[string]any
type client struct {
	ctx  context.Context
	e    app.Env
	root string
	op   operation
}

func obj(v any) object { m, _ := v.(object); return m }

func list(v any) []any { a, _ := v.([]any); return a }

func number(s string) float64 { n, _ := strconv.ParseFloat(s, 64); return n }

func digest(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }

func pick(m object, fields string) object {
	out := object{}
	for _, k := range strings.Fields(fields) {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	return out
}

// Never expose the raw payment information, including legacy free-form strings.
func redact(v any) {
	switch m := v.(type) {
	case []any:
		for _, row := range m {
			redact(row)
		}
	case object:
		for k, x := range m {
			switch strings.ToLower(k) {
			case "paymentinfo":
				safe := object{}
				for _, field := range []string{"paymentMethod", "paymentCurrency"} {
					if value, ok := obj(x)[field].(string); ok {
						safe[field] = value
					}
				}
				m[k] = safe
			case "paymentinformation", "cardnumber", "bank", "idcard", "phone", "telephone", "gustoemail", "email", "legalname", "lasterror", "url", "joblink", "message":
				delete(m, k)
			default:
				redact(x)
			}
		}
	}
}

func (c client) has(roles ...string) bool {
	for _, r := range c.e.Identity.Roles {
		if slices.Contains(roles, strings.ToLower(strings.TrimSpace(r))) {
			return true
		}
	}
	return false
}

var forbidden = clierr.New("FORBIDDEN", "This role or assignment does not allow the requested operation.", 1)
var invalid = clierr.New("INVALID_RESPONSE", "Could not verify the financial API response.", 1)
var conflict = clierr.New("CONFLICT", "Check the current status, assignment and financial parameters before proceeding.", 1)

func (c client) call(method, path string, q url.Values, body any) (object, error) {
	r := api.Call{MaxJSONBytes: 16 << 20, Method: method, Path: "/api/financial/" + path, Query: q, Body: body, MissingRoute: clierr.New("FINANCIAL_API_NOT_DEPLOYED", "Financial operation unavailable.", 1)}
	if strings.HasSuffix(path, "/approval-preview") {
		r.Safety = api.ReadOnly
	}
	var out object
	var target any = &out
	if method == "PUT" || method == "PATCH" && strings.HasSuffix(path, "/withdraw-confirmation") {
		target = nil
	}
	err := c.e.API.Call(c.ctx, c.e.Origin, c.e.Token, r, target)
	var be *api.BusinessError
	if errors.As(err, &be) {
		code := be.Code
		if be.Status == 403 {
			return nil, forbidden
		}
		if strings.Contains(be.Message, "already settled") {
			code = "APPEAL_ALREADY_SETTLED"
		}
		return nil, &api.BusinessError{Status: be.Status, Code: code, Message: "Financial request rejected. Check record status and parameters."}
	}
	if err == nil && target != nil && out == nil {
		if method != "GET" && r.Safety != api.ReadOnly {
			return nil, api.ErrOutcomeUnknown
		}
		return nil, invalid
	}
	return out, err
}

func (c client) read(action string, o options) (object, error) {
	q := url.Values{}
	for k, key := range map[string]string{"month": "settlementMonth", "mentor-id": "mentorId", "page": "page", "page-size": "pageSize", "status": "status", "student-id": "studentId", "payable-type": "payableType", "sort-by": "sortBy", "sort-direction": "sortDirection"} {
		if o[k] != "" {
			q.Set(key, o[k])
		}
	}
	path := action
	switch action {
	case "summary":
		path = "settlement-summary"
	case "settlements waiting", "settlements details":
		path = "wait-mentor-confirm"
		if action == "settlements details" {
			path = "mentor-confirm/details"
		}
		if o["mentor-id"] != "" {
			q.Del("mentorId")
			q.Set("providerUserId", o["mentor-id"])
		}
	case "settlements ready":
		path = "ready-to-pay"
	case "settlements paid":
		path = "paid"
	case "billing-blocked list":
		path = "billing-blocked-records"
	case "payment-params get":
		path = paramsPath(o)
		q = nil
	case "list":
		path = "mentor-appeals"
		if o["month"] != "" {
			q.Del("settlementMonth")
			q.Set("paymentMonth", o["month"])
		}
		if o["scope"] != "mine" && c.has("admin", "mentormanager", "financeadmin") {
			q.Set("allCounselors", "true")
		} else if o["scope"] == "all" {
			return nil, forbidden
		}
	case "get":
		path = "mentor-appeals/" + o["id"]
	default:
		return nil, clierr.Argument
	}
	res, err := c.call("GET", path, q, nil)
	if err != nil {
		return nil, err
	}
	if month, ok := res["month"].(string); ok && o["month"] != "" && month != o["month"] {
		return nil, invalid
	}
	if action == "billing-blocked list" {
		rows, ok := res["data"].([]any)
		if !ok {
			return nil, invalid
		}
		for i, row := range rows {
			rec := obj(row)
			if rec["id"] == nil || rec["status"] == nil {
				return nil, invalid
			}
			rows[i] = rec
		}
	}
	if action == "list" && !q.Has("allCounselors") {
		for _, row := range list(res["data"]) {
			if obj(obj(row)["counselor"])["id"] != c.e.Identity.ID {
				return nil, forbidden
			}
		}
	}
	if action == "get" {
		a := obj(res["appeal"])
		if a["id"] != o["id"] {
			return nil, invalid
		}
		global := c.has("admin", "mentormanager") || c.op.name == "get" && c.has("financeadmin")
		if !global && (!c.has("counselor") || obj(a["counselor"])["id"] != c.e.Identity.ID) {
			return nil, forbidden
		}
	}
	return res, nil
}

type plan struct {
	Request     options
	Fingerprint string
}
type inspection struct {
	state  any
	view   object
	body   object
	submit func() (object, error)
}

func (c client) run(o options, apply bool) (any, error) {
	if c.root == "finance" && !c.has("admin", "financeadmin") || c.root == "appeals" && !c.has("admin", "mentormanager", "counselor") && !(c.has("financeadmin") && (c.op.name == "list" || c.op.name == "get")) {
		return nil, forbidden
	}
	if !c.op.write && c.op.name != "preview" {
		v, err := c.read(c.op.name, o)
		redact(v)
		return v, err
	}
	if !apply && o["input"] != "" {
		b, err := os.ReadFile(o["input"])
		if err != nil {
			return nil, clierr.Argument
		}
		o["input"] = string(b)
		if !c.op.valid(o, true) {
			return nil, clierr.Argument
		}
		canonical, _ := json.Marshal(object{"settlementIds": o.ids()})
		o["input"] = string(canonical)
	}
	kind := c.root + " " + c.op.name
	var p plan
	if apply {
		err := app.ConfirmPlan(o["plan"], kind, c.e.Origin, c.e.Identity.ID, &p)
		if err != nil || !c.op.valid(p.Request, true) {
			return nil, clierr.New("INVALID_PLAN_FILE", "Use a current plan for this actor, origin and operation.", 2)
		}
		o = p.Request
	}
	var x inspection
	var err error
	switch {
	case c.root == "appeals":
		x, err = c.appeal(o)
	case c.op.name == "payment-params set":
		x, err = c.params(o)
	case c.op.name == "billing-blocked retry":
		x, err = c.retry(o)
	case c.op.name == "settlements withdraw-confirmation":
		x, err = c.withdraw(o)
	default:
		x, err = c.payment(o)
	}
	if err != nil {
		return nil, err
	}
	fp := digest([]any{o, x.state, x.body})
	if !apply {
		redact(x.view)
		if !c.op.write {
			return x.view, nil
		}
		saved, err := app.PreviewPlan(o["out"], kind, c.e.Origin, c.e.Identity.ID, 15*time.Minute, plan{o, fp})
		if err != nil {
			return nil, err
		}
		return object{"preview": x.view, "plan": o["out"], "expiresAt": saved.ExpiresAt}, nil
	}
	if p.Fingerprint != fp {
		return nil, clierr.New("STALE_FINANCIAL_PLAN", "Records changed. Preview again.", 1)
	}
	result, err := x.submit()
	if errors.Is(err, api.ErrOutcomeUnknown) {
		return nil, &clierr.Error{Code: "FINANCIAL_OUTCOME_UNKNOWN", Exit: 1, Message: "Read current records before retrying.", Details: object{"target": pickOptions(o)}}
	}
	redact(result)
	return result, err
}

func pickOptions(o options) object {
	m := object{}
	for _, k := range []string{"id", "month", "currency"} {
		if o[k] != "" {
			m[k] = o[k]
		}
	}
	if o["input"] != "" || o["settlement-id"] != "" {
		m["settlementIds"] = o.ids()
	}
	return m
}

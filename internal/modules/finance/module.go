// Package finance implements staff-only settlement and appeal workflows.
package finance

import (
	"context"
	"encoding/json"
	"flag"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type options map[string]string
type operation struct {
	name, required, optional string
	write                    bool
}

const filters = "mentor-id page page-size"

var Module = app.Module{Commands: []app.Command{
	group("finance", "Manage settlements and blocked billing", []operation{
		{"summary", "month", "mentor-id", false},
		{"settlements waiting", "month", filters, false},
		{"settlements ready", "month", filters, false},
		{"settlements paid", "month", filters, false},
		{"settlements details", "month mentor-id", "", false},
		{"settlements withdraw-confirmation", "month settlement-id", "", true},
		{"settlements mark-paid", "month settlement-id", "paid-at", true},
		{"settlements batch-mark-paid", "month input", "paid-at", true},
		{"payment-params get", "month currency", "", false},
		{"payment-params set", "month currency", "exchange-rate deduction-rate", true},
		{"billing-blocked list", "", filters + " status payable-type", false},
		{"billing-blocked retry", "id", "", true},
	}),
	group("appeals", "Review mentor appeals", []operation{
		{"list", "", filters + " month status student-id scope payable-type sort-by sort-direction", false},
		{"get", "id", "", false},
		{"preview", "id amount", "", false},
		{"approve", "id amount", "comments", true},
		{"reject", "id reason", "", true},
		{"reopen", "id", "", true},
		{"reprocess", "id decision", "amount comments reason", true},
	}),
}}

func group(root, title string, ops []operation) app.Command {
	c := app.Command{Path: root, Overview: "  " + root + "                              " + title, Operations: map[string]app.Confirmation{}}
	for _, op := range ops {
		c.Operations[op.name] = app.Direct
		c.Help += "sa2 " + root + " " + op.name
		for _, k := range strings.Fields(op.required) {
			c.Help += " --" + k + " " + strings.ToUpper(k)
		}
		for _, k := range strings.Fields(op.optional) {
			c.Help += " [--" + k + " " + strings.ToUpper(k) + "]"
		}
		if op.write {
			c.Operations[op.name] = app.PlanConfirmation
			c.Help += " --out FILE\nsa2 " + root + " " + op.name + " --plan FILE --confirm"
		}
		c.Help += "\n"
	}
	c.Help += "Use YYYY-MM for months. Preview writes with --out FILE, submit the same operation with --plan FILE --confirm within 15 minutes.\n"
	if root == "finance" {
		c.Help += "Only ready settlements can be withdrawn. Payment requires mentor reconfirmation.\nBatch input is JSON with settlementIds. Marking paid records an existing payment. Rates allow up to four decimal places. Deduction rates are fractions.\n"
	} else {
		c.Help += "Scope: mine or all. Decision: approve (--amount USD adjustment) or reject (--reason TEXT). Approval comments allow 495 characters, rejection reasons 1000.\n"
	}
	c.Parser = app.ConfirmationParser(func(argv []string) (app.Invocation, error) {
		if slices.Contains(argv, "--help") || slices.Contains(argv, "-h") {
			return app.Invocation{}, flag.ErrHelp
		}
		i := 0
		for i < len(argv) && !strings.HasPrefix(argv[i], "-") {
			i++
		}
		for _, op := range ops {
			if op.name == strings.Join(argv[:i], " ") {
				o := options{}
				for i < len(argv) {
					k, ok := strings.CutPrefix(argv[i], "--")
					i++
					if !ok || o[k] != "" {
						return app.Invocation{}, clierr.Argument
					}
					if k == "confirm" {
						o[k] = "yes"
						continue
					}
					if i == len(argv) || strings.HasPrefix(argv[i], "--") || strings.TrimSpace(argv[i]) == "" {
						return app.Invocation{}, clierr.Argument
					}
					o[k] = argv[i]
					i++
				}
				apply := o["confirm"] != ""
				if apply || o["plan"] != "" {
					if !op.write || !apply || o["plan"] == "" || len(o) != 2 {
						return app.Invocation{}, clierr.Argument
					}
				} else {
					if op.write && o["out"] == "" {
						return app.Invocation{}, clierr.Argument
					}
					if !op.valid(o, false) {
						return app.Invocation{}, clierr.Argument
					}
				}
				return app.BindWrite(apply, o["plan"], func(ctx context.Context, e app.Env, d app.Decision) (any, error) {
					return (&client{ctx, e, root, op}).run(o, bool(d))
				}), nil
			}
		}
		return app.Invocation{}, clierr.Argument
	})
	return c
}

var ratePattern = regexp.MustCompile(`^[0-9]+(\.[0-9]{1,4})?$`)
var amountPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]{1,2})?$`)
var idPattern = regexp.MustCompile("^[a-zA-Z0-9_-]+$")
var currencyPattern = regexp.MustCompile("^[A-Z]{3}$")

func (o options) ids() []string {
	if o["input"] == "" {
		return []string{o["settlement-id"]}
	}
	var batch struct {
		IDs []string `json:"settlementIds"`
	}
	var obj map[string]any
	if json.Unmarshal([]byte(o["input"]), &obj) != nil || len(obj) != 1 || obj["settlementIds"] == nil || json.Unmarshal([]byte(o["input"]), &batch) != nil {
		return nil
	}
	return batch.IDs
}

func (op operation) valid(o options, loaded bool) bool {
	allowed := strings.Fields(op.required + " " + op.optional)
	if op.write {
		allowed = append(allowed, "out")
	}
	for _, k := range strings.Fields(op.required) {
		if o[k] == "" {
			return false
		}
	}
	for k, v := range o {
		if !slices.Contains(allowed, k) || strings.TrimSpace(v) == "" {
			return false
		}
		switch k {
		case "id", "mentor-id", "student-id", "settlement-id":
			if !idPattern.MatchString(v) {
				return false
			}
		case "month":
			if _, err := time.Parse("2006-01", v); err != nil {
				return false
			}
		case "currency":
			if !currencyPattern.MatchString(v) {
				return false
			}
		case "paid-at":
			if _, err := time.Parse(time.RFC3339, v); err != nil {
				return false
			}
		case "amount", "exchange-rate", "deduction-rate":
			if (k == "exchange-rate" || k == "deduction-rate") && !ratePattern.MatchString(v) {
				return false
			}
			if k == "amount" && !amountPattern.MatchString(v) {
				return false
			}
			n, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || k == "exchange-rate" && n <= 0 || k == "deduction-rate" && (n < 0 || n > 1) {
				return false
			}
		case "page", "page-size":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || k == "page-size" && n > 100 {
				return false
			}
		case "scope":
			if v != "all" && v != "mine" {
				return false
			}
		case "comments":
			// The ledger stores the five-character prefix 申诉批准： in varchar(500).
			if len([]rune(v)) > 495 {
				return false
			}
		case "reason":
			if len([]rune(v)) > 1000 {
				return false
			}
		case "sort-by":
			if !slices.Contains([]string{"createdAt", "appealAmount", "status"}, v) {
				return false
			}
		case "status":
			if op.name == "list" && !slices.Contains([]string{"PENDING", "APPROVED", "REJECTED", "WITHDRAWN"}, v) {
				return false
			}
			if op.name == "billing-blocked list" && !slices.Contains([]string{"Pending", "Failed", "Resolved"}, v) {
				return false
			}
		case "payable-type":
			if op.name == "list" && !slices.Contains(strings.Fields("session class_session resume paper_recomm_letter paper_recomm_letter_package online_recomm_letter online_recomm_letter_package job_referral"), v) {
				return false
			}
		case "sort-direction":
			if v != "asc" && v != "desc" {
				return false
			}
		case "input":
			if !loaded {
				continue
			}
			ids := o.ids()
			seen := map[string]bool{}
			for _, id := range ids {
				if !idPattern.MatchString(id) || seen[id] {
					return false
				}
				seen[id] = true
			}
			if len(ids) == 0 {
				return false
			}
		}
	}
	switch op.name {
	case "payment-params set":
		return o["exchange-rate"] != "" || o["deduction-rate"] != ""
	case "reprocess":
		return o["decision"] == "approve" && o["amount"] != "" && o["reason"] == "" || o["decision"] == "reject" && o["reason"] != "" && o["amount"] == "" && o["comments"] == ""
	}
	return true
}

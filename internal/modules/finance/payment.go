package finance

import (
	"math/big"
	"strconv"
	"time"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

func (c client) payment(o options) (inspection, error) {
	var x inspection
	ids := o.ids()
	rows, err := c.find("settlements ready", o, "settlementId", ids)
	if err != nil {
		return x, err
	}
	batch := c.op.name == "settlements batch-mark-paid"
	var params, view []object
	rates := map[string]object{}
	for _, id := range ids {
		row := rows[id]
		currency, _ := obj(row["paymentInfo"])["paymentCurrency"].(string)
		mentor, _ := row["mentorId"].(string)
		total, ok := row["totalAmount"].(float64)
		if !ok || mentor == "" || !currencyPattern.MatchString(currency) {
			return x, conflict
		}
		rate, deduction := 1.0, 0.0
		if currency != "USD" {
			var set bool
			rate, ok = row["exchangeRate"].(float64)
			deduction, set = row["deductionRate"].(float64)
			if !ok || !set || rate <= 0 || !ratePattern.MatchString(strconv.FormatFloat(rate, 'f', -1, 64)) || deduction < 0 || deduction > 1 {
				return x, conflict
			}
		}
		p := object{"paymentCurrency": currency, "exchangeRate": rate, "deductionRate": deduction}
		if rates[currency] == nil {
			rates[currency] = p
			params = append(params, p)
		} else if digest(rates[currency]) != digest(p) {
			return x, conflict
		}
		preview := pick(row, "settlementId mentorId mentorName totalAmount")
		preview["parameters"] = p
		// Match the service's Number.toFixed(2) on the unrounded binary value.
		converted := total * rate
		amount := new(big.Rat).SetFloat64(converted - converted*deduction)
		if amount == nil {
			return x, invalid
		}
		preview["actualAmount"] = number(amount.FloatString(2))
		view = append(view, preview)
	}
	path := "settlements/" + ids[0] + "/paid"
	x.body = pick(params[0], "paymentCurrency exchangeRate deductionRate")
	if batch {
		path = "settlements/batch/paid"
		x.body = object{"settlementIds": ids, "paymentParams": params}
	}
	if o["paid-at"] != "" {
		t, _ := time.Parse(time.RFC3339, o["paid-at"])
		x.body["paidAt"] = t.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	x.state = rows
	x.view = object{"month": o["month"], "payments": view, "request": x.body, "impact": "Records payments already made and may notify mentors. No bank transfer."}
	x.submit = func() (object, error) {
		receipt, err := c.call("PATCH", path, nil, x.body)
		if err != nil {
			return nil, err
		}
		if !batch {
			if receipt["settlementId"] != ids[0] || !c.verifyPaid(o, view[0], receipt) {
				return nil, api.ErrOutcomeUnknown
			}
			return receipt, nil
		}
		results := list(receipt["results"])
		if len(results) != len(ids) {
			return nil, api.ErrOutcomeUnknown
		}
		failures, unknown := 0, 0
		for i, v := range results {
			row := obj(v)
			if row["settlementId"] != ids[i] {
				return nil, api.ErrOutcomeUnknown
			}
			if row["success"] == false {
				failures++
				continue
			}
			if row["success"] != true || !c.verifyPaid(o, view[i], obj(row["data"])) {
				row["verified"] = false
				unknown++
			} else {
				row["verified"] = true
			}
		}
		if failures+unknown > 0 {
			redact(receipt)
			code := "FINANCIAL_BATCH_INCOMPLETE"
			if unknown > 0 {
				code = "FINANCIAL_OUTCOME_UNKNOWN"
			}
			return nil, &clierr.Error{Code: code, Exit: 1, Message: "Check individual settlements. Do not replay the batch.", Details: object{"receipt": receipt}}
		}
		return receipt, nil
	}
	return x, nil
}

// Paid rows omit settlementId. Require a unique match against the payment receipt.
func (c client) verifyPaid(o options, expected, receipt object) bool {
	p := obj(expected["parameters"])
	if receipt["status"] != "PAID" || receipt["paymentCurrency"] != p["paymentCurrency"] || receipt["actualAmount"] != expected["actualAmount"] || receipt["paidAt"] == nil {
		return false
	}
	mentor := expected["mentorId"].(string)
	paid, err := c.read("settlements paid", options{"month": o["month"], "mentor-id": mentor})
	if err != nil || len(list(paid["data"])) != 1 || obj(paid["pagination"])["total"] != float64(1) {
		return false
	}
	row := obj(list(paid["data"])[0])
	return row["mentorId"] == mentor && row["totalAmount"] == expected["totalAmount"] && row["paidCurrency"] == receipt["paymentCurrency"] && row["actualAmount"] == receipt["actualAmount"] && row["paidAt"] == receipt["paidAt"]
}

// Withdrawal does not require a payment method or exchange rate.
func (c client) withdraw(o options) (inspection, error) {
	var x inspection
	id := o["settlement-id"]
	rows, err := c.find("settlements ready", o, "settlementId", []string{id})
	if err != nil {
		return x, err
	}
	row := rows[id]
	mentor, _ := row["mentorId"].(string)
	if _, ok := row["totalAmount"].(float64); !ok || mentor == "" || row["paidAt"] != nil {
		return x, conflict
	}
	x.state = pick(row, "settlementId mentorId mentorName totalAmount")
	x.view = object{"month": o["month"], "settlement": x.state, "impact": "Returns this month to awaiting mentor confirmation. Counselors can review appeals again. Payment requires a new confirmation."}
	x.submit = func() (object, error) {
		if _, err := c.call("PATCH", "settlements/"+id+"/withdraw-confirmation", nil, nil); err != nil {
			return nil, err
		}
		details, err := c.read("settlements details", options{"mentor-id": mentor, "month": o["month"]})
		summary := obj(details["summary"])
		if err != nil || summary["settlementMonth"] != o["month"] || summary["settlementStatus"] != "UNCONFIRMED" {
			return nil, api.ErrOutcomeUnknown
		}
		return object{"settlementId": id, "mentorId": mentor, "month": o["month"], "settlementStatus": "UNCONFIRMED"}, nil
	}
	return x, nil
}

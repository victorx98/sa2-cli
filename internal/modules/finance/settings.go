package finance

import (
	"errors"
	"strconv"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func paramsPath(o options) string { return "payment-params/" + o["currency"] + "/" + o["month"] }

func (c client) params(o options) (inspection, error) {
	var x inspection
	before, err := c.read("payment-params get", o)
	var be *api.BusinessError
	if err != nil && (!errors.As(err, &be) || be.Status != 404) {
		return x, err
	}
	x.body = object{}
	for flag, key := range map[string]string{"exchange-rate": "defaultExchangeRate", "deduction-rate": "defaultDeductionRate"} {
		if o[flag] != "" {
			x.body[key] = number(o[flag])
		} else if before[key] == nil {
			return x, conflict
		}
	}
	x.state = before
	x.view = object{"target": pickOptions(o), "before": before, "changes": x.body, "impact": "Changes defaults for pending payments."}
	x.submit = func() (object, error) {
		if _, err := c.call("PUT", paramsPath(o), nil, x.body); err != nil {
			return nil, err
		}
		after, err := c.read("payment-params get", o)
		if err != nil {
			return nil, api.ErrOutcomeUnknown
		}
		for k, v := range x.body {
			if after[k] != v {
				return nil, api.ErrOutcomeUnknown
			}
		}
		return after, nil
	}
	return x, nil
}

// No individual GET exists for blocked records or ready settlements.
func (c client) find(action string, filters options, key string, ids []string) (map[string]object, error) {
	found := map[string]object{}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	q := options{"month": filters["month"], "mentor-id": filters["mentor-id"], "page-size": "100"}
	for page := 1; ; page++ {
		q["page"] = strconv.Itoa(page)
		res, err := c.read(action, q)
		if err != nil {
			return nil, err
		}
		for _, item := range list(res["data"]) {
			row := obj(item)
			id, _ := row[key].(string)
			if wanted[id] {
				if found[id] != nil {
					return nil, conflict
				}
				found[id] = row
			}
		}
		if len(found) == len(ids) {
			return found, nil
		}
		total, ok := obj(res["pagination"])["totalPages"].(float64)
		if !ok || float64(page) >= total || len(list(res["data"])) == 0 {
			return nil, conflict
		}
	}
}

func (c client) retry(o options) (inspection, error) {
	var x inspection
	id := o["id"]
	lookup := func() (object, error) {
		rows, err := c.find("billing-blocked list", nil, "id", []string{id})
		return rows[id], err
	}
	row, err := lookup()
	if err != nil {
		return x, err
	}
	if row["status"] != "Pending" && row["status"] != "Failed" {
		return x, conflict
	}
	x.state = row
	x.view = object{"record": row, "impact": "May create a payable ledger and publish billing events."}
	x.submit = func() (object, error) {
		result, err := c.call("POST", "billing-blocked-records/"+id+"/retry", nil, nil)
		if err != nil {
			return nil, err
		}
		after, err := lookup()
		if err != nil || after["status"] != "Resolved" || result["billingBlockedRecordId"] != id || result["success"] != true {
			return nil, api.ErrOutcomeUnknown
		}
		return pick(result, "billingBlockedRecordId serviceReferenceId status success mentorPayableId"), nil
	}
	return x, nil
}

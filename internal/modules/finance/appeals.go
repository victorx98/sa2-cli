package finance

import (
	"fmt"
	"strconv"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// Reopening reverses the linked payable, which may differ from the latest
// adjustment used to estimate the reversal in the original preview.
func sameApprovalImpact(planned, fresh object) bool {
	before, after := obj(planned["amounts"]), obj(fresh["amounts"])
	base := before["revertedTotalAmount"]
	if base == nil {
		base = before["currentTotalAmount"]
	}
	if value, ok := base.(string); !ok || value == "" || value != after["currentTotalAmount"] {
		return false
	}
	for _, key := range []string{"currency", "currentAdjustmentAmount", "nextTotalAmount"} {
		if value, ok := before[key].(string); !ok || value == "" || value != after[key] {
			return false
		}
	}
	return true
}

func incompleteReview(id, reason string) error {
	return &clierr.Error{Code: "APPEAL_REPROCESS_INCOMPLETE", Exit: 1,
		Message: reason + " Verify with sa2 appeals get --id " + id + " before a new decision. Do not reopen again.",
		Details: object{"lastVerifiedStatus": "PENDING", "appealId": id}}
}

func (c client) appeal(o options) (inspection, error) {
	var x inspection
	detail, err := c.read("get", o)
	if err != nil {
		return x, err
	}
	a := obj(detail["appeal"])
	action := c.op.name
	reprocess := action == "reprocess"
	if reprocess {
		action = o["decision"]
	}
	pending := a["status"] == "PENDING"
	decided := a["status"] == "APPROVED" || a["status"] == "REJECTED"
	reopen := reprocess || action == "reopen"
	if action == "preview" {
		reprocess = decided
		reopen = decided
		action = "approve"
	}
	if reopen && !decided || !reopen && !pending {
		return x, conflict
	}
	// Only the list endpoint exposes settlementLocked. Recheck on plan submission.
	month, _ := a["paymentMonth"].(string)
	mentor, _ := obj(a["mentor"])["id"].(string)
	if month == "" || mentor == "" {
		return x, invalid
	}
	rows, err := c.find("list", options{"month": month, "mentor-id": mentor}, "id", []string{o["id"]})
	if err != nil {
		return x, err
	}
	row := rows[o["id"]]
	locked, ok := row["settlementLocked"].(bool)
	if !ok || row["paymentMonth"] != month || obj(row["mentor"])["id"] != mentor || row["status"] != a["status"] {
		return x, invalid
	}
	if locked {
		return x, clierr.New("APPEAL_ALREADY_SETTLED", "This month is confirmed or paid. Appeals can only be processed while awaiting mentor confirmation.", 1)
	}
	path := "mentor-appeals/" + o["id"] + "/"
	x.body = object{}
	x.view = object{"action": action, "appeal": a, "reopen": reopen, "impact": "Approval may adjust USD payables and entitlements. Reopening may reverse them. Decisions may notify the mentor."}
	approvalPreview := func(reprocessing bool) (object, error) {
		return c.call("POST", path+"approval-preview", nil, object{"appealAmount": number(o["amount"]), "isReprocess": reprocessing})
	}
	if action == "approve" {
		x.body["appealAmount"] = number(o["amount"])
		if o["comments"] != "" {
			x.body["comments"] = o["comments"]
		}
		preview, err := approvalPreview(reprocess)
		if err != nil {
			return x, err
		}
		if preview["appealId"] != o["id"] || obj(preview["amounts"])["nextTotalAmount"] == nil {
			return x, invalid
		}
		x.view["approval"] = preview
	} else if action == "reject" {
		x.body["rejectionReason"] = o["reason"]
	}
	x.view["changes"] = x.body
	x.state = x.view
	x.submit = func() (object, error) {
		if reopen {
			if _, err := c.call("PATCH", path+"reopen", nil, object{}); err != nil {
				return nil, err
			}
			current, err := c.read("get", o)
			if err != nil || obj(current["appeal"])["status"] != "PENDING" {
				return nil, api.ErrOutcomeUnknown
			}
			if !reprocess {
				return current, nil
			}
			if action == "approve" {
				fresh, err := approvalPreview(false)
				if err != nil || fresh["appealId"] != o["id"] || !sameApprovalImpact(obj(x.view["approval"]), fresh) {
					return nil, incompleteReview(o["id"], "Reopened, but the financial impact changed or could not be verified. Approval was not submitted.")
				}
			}
		}
		_, err := c.call("PATCH", path+action, nil, x.body)
		if err != nil {
			if reprocess {
				return nil, incompleteReview(o["id"], "Reopened, but the new decision could not be confirmed.")
			}
			return nil, err
		}
		current, err := c.read("get", o)
		if err != nil {
			return nil, api.ErrOutcomeUnknown
		}
		after := obj(current["appeal"])
		if action == "approve" {
			amount, e := strconv.ParseFloat(fmt.Sprint(after["approvedAmount"]), 64)
			if after["status"] != "APPROVED" || e != nil || amount != number(o["amount"]) {
				return nil, api.ErrOutcomeUnknown
			}
		} else if after["status"] != "REJECTED" || after["rejectionReason"] != o["reason"] {
			return nil, api.ErrOutcomeUnknown
		}
		return current, nil
	}
	return x, nil
}

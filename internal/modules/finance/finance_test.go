package finance

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type mock func(*http.Request) (int, string)

func (f mock) RoundTrip(r *http.Request) (*http.Response, error) {
	status, b := f(r)
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(b)), Header: http.Header{}}, nil
}

func run(t *testing.T, roles string, f mock, line, want string) string {
	t.Helper()
	cmd, args, ok := app.NewRegistry(Module).Lookup(strings.Fields(line))
	if !ok {
		t.Fatal(line)
	}
	inv, err := cmd.Parse(args)
	var out any
	if err == nil {
		out, err = inv.Run(context.Background(), app.Env{API: api.Client{HTTP: &http.Client{Transport: f}}, Token: []byte("mock"), Origin: "https://example.test", Identity: api.Identity{ID: "me", Roles: strings.Fields(roles)}})
	}
	if want != "" {
		if e, ok := err.(*clierr.Error); !ok || e.Code != want {
			t.Fatalf("%s: want %s, got %#v", line, want, err)
		}
	} else if err != nil {
		t.Fatal(line, err)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func TestStaffScopes(t *testing.T) {
	for _, role := range []string{"Mentor", "Student", "Counselor", "MentorManager"} {
		run(t, role, nil, "finance summary --month 2026-11", "FORBIDDEN")
	}
	for _, role := range []string{"Mentor", "Student", "FinanceAdmin"} {
		run(t, role, nil, "appeals preview --id A --amount 1", "FORBIDDEN")
	}
	run(t, "Counselor", nil, "appeals list --scope all", "FORBIDDEN")
	for _, role := range []string{"Counselor", "Admin", "FinanceAdmin", "mentormanager", "FinanceAdmin Counselor"} {
		run(t, role, func(r *http.Request) (int, string) {
			if r.URL.Query().Get("paymentMonth") != "2026-11" || r.URL.Query().Has("allCounselors") != (role != "Counselor") {
				t.Fatal(role, r.URL)
			}
			return 200, `{"data":[]}`
		}, "appeals list --month 2026-11", "")
	}
	other := func(*http.Request) (int, string) {
		return 200, `{"appeal":{"id":"A","status":"PENDING","counselor":{"id":"other"}}}`
	}
	run(t, "Counselor", other, "appeals get --id A", "FORBIDDEN")
	run(t, "FinanceAdmin Counselor", other, "appeals get --id A", "")
	run(t, "FinanceAdmin Counselor", other, "appeals preview --id A --amount 1", "FORBIDDEN")
}

func TestDecisions(t *testing.T) {
	for _, decision := range []string{"approve", "reject", "reprocess"} {
		status := "PENDING"
		args := "--amount -5"
		if decision == "reject" {
			args = "--reason no"
		}
		if decision == "reprocess" {
			status = "APPROVED"
			args = "--decision reject --reason no"
		}
		writes := 0
		f := func(r *http.Request) (int, string) {
			path := r.URL.Path
			if path == "/api/financial/mentor-appeals" {
				return 200, appealPage(status, "false")
			}
			if r.Method == "GET" {
				return 200, `{"appeal":{"id":"A","mentor":{"id":"M"},"paymentMonth":"2026-11","counselor":{"id":"me"},"approvedAmount":"-5","rejectionReason":"no","status":"` + status + `"}}`
			}
			var body object
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Fatal("body")
			}
			if strings.HasSuffix(path, "/approval-preview") {
				return 200, `{"appealId":"A","amounts":{"nextTotalAmount":"15.00"}}`
			}
			writes++
			switch {
			case strings.HasSuffix(path, "/reopen"):
				status = "PENDING"
			case strings.HasSuffix(path, "/approve"):
				if body["appealAmount"] != float64(-5) {
					t.Fatal(body)
				}
				status = "APPROVED"
			case strings.HasSuffix(path, "/reject"):
				if decision == "reprocess" {
					return 500, "{}"
				}
				status = "REJECTED"
			default:
				t.Fatal(path)
			}
			return 200, "{}"
		}
		plan := filepath.Join(t.TempDir(), "p")
		cmd := "appeals " + decision
		run(t, "Counselor", f, cmd+" --id A "+args+" --out "+plan, "")
		if writes != 0 {
			t.Fatal("preview mutated")
		}
		want := ""
		count := 1
		if decision == "reprocess" {
			want = "APPEAL_REPROCESS_INCOMPLETE"
			count = 2
		}
		run(t, "Counselor", f, cmd+" --plan "+plan+" --confirm", want)
		if writes != count {
			t.Fatal(writes)
		}
	}
}

func TestBatch(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "ids")
	plan := filepath.Join(dir, "plan")
	if err := os.WriteFile(input, []byte(`{"settlementIds":["A","B"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	changed := false
	writes := 0
	f := func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/api/financial/ready-to-pay":
			if r.URL.Query().Get("page") == "1" {
				return 200, `{"pagination":{"totalPages":2},"data":[{"settlementId":"A","mentorId":"M","totalAmount":100,"paymentInfo":{"paymentCurrency":"CNY","phone":"secret"},"exchangeRate":7,"deductionRate":0.1}]}`
			}
			card := "secret"
			if changed {
				card = "different"
			}
			return 200, `{"data":[{"settlementId":"B","mentorId":"N","totalAmount":10,"paymentInfo":{"paymentCurrency":"USD","cardNumber":"` + card + `"}}]}`
		case "/api/financial/settlements/batch/paid":
			writes++
			var b object
			if json.NewDecoder(r.Body).Decode(&b) != nil || len(list(b["paymentParams"])) != 2 {
				t.Fatal(b)
			}
			return 200, `{"results":[{"settlementId":"A","success":true,"data":{"status":"PAID","actualAmount":630,"paidAt":"now","paymentCurrency":"CNY"}},{"settlementId":"B","success":false,"error":{"code":"INVALID_STATUS","message":"secret"}}]}`
		case "/api/financial/paid":
			return 200, `{"pagination":{"total":1},"data":[{"mentorId":"M","totalAmount":100,"paidCurrency":"CNY","actualAmount":630,"paidAt":"now"}]}`
		}
		t.Fatal(r.URL)
		return 500, ""
	}
	cmd := "finance settlements batch-mark-paid"
	raw := run(t, "Admin", f, cmd+" --month 2026-11 --input "+input+" --out "+plan, "")
	b, err := os.ReadFile(plan)
	if err != nil || strings.Contains(raw+string(b), "secret") {
		t.Fatal("private information")
	}
	changed = true
	run(t, "Admin", f, cmd+" --plan "+plan+" --confirm", "STALE_FINANCIAL_PLAN")
	changed = false
	run(t, "Admin", f, cmd+" --plan "+plan+" --confirm", "FINANCIAL_BATCH_INCOMPLETE")
	if writes != 1 {
		t.Fatal(writes)
	}
}

func TestSettingsAndBilling(t *testing.T) {
	rate := "7"
	status := "Failed"
	f := func(r *http.Request) (int, string) {
		if r.Method == "PUT" {
			rate = "8"
			return 200, ""
		}
		if r.Method == "POST" {
			status = "Resolved"
			return 201, `{"success":true,"billingBlockedRecordId":"B","status":"Resolved"}`
		}
		if strings.Contains(r.URL.Path, "payment-params") {
			return 200, `{"defaultExchangeRate":` + rate + `,"defaultDeductionRate":0.05}`
		}
		return 200, `{"data":[{"id":"B","status":"` + status + `"}]}`
	}
	for cmd, args := range map[string]string{"finance payment-params set": "--currency CNY --month 2026-11 --exchange-rate 8", "finance billing-blocked retry": "--id B"} {
		plan := filepath.Join(t.TempDir(), "p")
		run(t, "FinanceAdmin", f, cmd+" "+args+" --out "+plan, "")
		run(t, "FinanceAdmin", f, cmd+" --plan "+plan+" --confirm", "")
	}
	run(t, "Admin", f, "finance billing-blocked retry --id B --out unused", "CONFLICT")
}

func TestNoUnsafeSubmission(t *testing.T) {
	r := app.NewRegistry(Module)
	for _, line := range []string{
		"appeals approve --id A --amount 1 --confirm",
		"appeals approve --plan file --confirm --amount 2",
		"appeals reject --id A --out file",
		"appeals reprocess --decision approve --id A --reason no --out file",
		"finance payment-params set --month 2026-11 --currency CNY --exchange-rate 1.23456 --out file",
		"finance settlements mark-paid --month 2026-13 --settlement-id S --out file",
		"finance settlements mark-paid --month 2026-11 --settlement-id S --paid-at yesterday --out file",
		"finance settlements confirm --mentor-id M",
		"appeals withdraw --id A",
	} {
		if r.Validate(strings.Fields(line)) == nil {
			t.Error(line)
		}
	}
	file := filepath.Join(t.TempDir(), "batch")
	if err := os.WriteFile(file, []byte(`{"settlementIds":["S","S"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	run(t, "Admin", nil, "finance settlements batch-mark-paid --month 2026-11 --input "+file+" --out unused", "INVALID_ARGUMENT")
}
func TestReadPrivacyAndScope(t *testing.T) {
	for _, cmd := range []string{"waiting", "details"} {
		out := run(t, "financeadmin", func(r *http.Request) (int, string) {
			if r.URL.Query().Get("providerUserId") != "M" || r.URL.Query().Has("mentorId") {
				t.Fatal(r.URL)
			}
			return 200, `{"data":[{"paymentInfo":"secret"},{"paymentInfo":{"idCard":"secret","newField":"secret","gustoEmail":"secret","paymentMethod":"bank"}}]}`
		}, "finance settlements "+cmd+" --month 2026-11 --mentor-id M", "")
		if strings.Contains(out, "secret") || !strings.Contains(out, "bank") {
			t.Fatal("unsafe projection")
		}
	}
}
func TestUnknownRetryAndPlanBinding(t *testing.T) {
	plan := filepath.Join(t.TempDir(), "p")
	writes := 0
	f := func(r *http.Request) (int, string) {
		if r.Method == "POST" {
			writes++
			return 500, `{"message":"secret"}`
		}
		return 200, `{"data":[{"id":"B","status":"Pending"}]}`
	}
	run(t, "Admin", f, "finance billing-blocked retry --id B --out "+plan, "")
	run(t, "Admin", f, "appeals reopen --plan "+plan+" --confirm", "INVALID_PLAN_FILE")
	run(t, "Admin", f, "finance billing-blocked retry --plan "+plan+" --confirm", "FINANCIAL_OUTCOME_UNKNOWN")
	if writes != 1 {
		t.Fatal(writes)
	}
}

func TestReprocessApprovalImpact(t *testing.T) {
	for _, tc := range []struct {
		name, base, total, currency string
		unavailable                 bool
	}{
		{"unchanged", "90.00", "95.00", "USD", false},
		{"different reversal", "80.00", "85.00", "USD", false},
		{"different total", "90.00", "96.00", "USD", false},
		{"different currency", "90.00", "95.00", "CNY", false},
		{"unavailable", "", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status := "APPROVED"
			reopens, checks, approvals := 0, 0, 0
			f := func(r *http.Request) (int, string) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/financial/mentor-appeals":
					return 200, appealPage(status, "false")
				case "GET /api/financial/mentor-appeals/A":
					return 200, `{"appeal":{"id":"A","mentor":{"id":"M"},"paymentMonth":"2026-11","status":"` + status + `","approvedAmount":"5.00"}}`
				case "POST /api/financial/mentor-appeals/A/approval-preview":
					var b object
					if json.NewDecoder(r.Body).Decode(&b) != nil || b["appealAmount"] != float64(5) || b["isReprocess"] != (status == "APPROVED") {
						t.Fatalf("unexpected preview %v", b)
					}
					if status == "APPROVED" {
						return 200, `{"appealId":"A","amounts":{"currentTotalAmount":"100.00","revertedTotalAmount":"90.00","nextTotalAmount":"95.00","currentAdjustmentAmount":"5.00","currency":"USD"}}`
					}
					checks++
					if tc.unavailable {
						return 500, "{}"
					}
					return 200, `{"appealId":"A","amounts":{"currentTotalAmount":"` + tc.base + `","nextTotalAmount":"` + tc.total + `","currentAdjustmentAmount":"5.00","currency":"` + tc.currency + `"}}`
				case "PATCH /api/financial/mentor-appeals/A/reopen":
					reopens++
					status = "PENDING"
				case "PATCH /api/financial/mentor-appeals/A/approve":
					if checks != 1 {
						t.Fatal("approval before verification")
					}
					approvals++
					status = "APPROVED"
				default:
					t.Fatal(r.URL)
				}
				return 200, "{}"
			}
			plan := filepath.Join(t.TempDir(), "review.plan")
			run(t, "Admin", f, "appeals reprocess --id A --decision approve --amount 5 --out "+plan, "")
			want, count := "APPEAL_REPROCESS_INCOMPLETE", 0
			if tc.name == "unchanged" {
				want, count = "", 1
			}
			run(t, "Admin", f, "appeals reprocess --plan "+plan+" --confirm", want)
			if reopens != 1 || checks != 1 || approvals != count {
				t.Fatalf("reopens=%d checks=%d approvals=%d", reopens, checks, approvals)
			}
		})
	}
}

func TestFinancialInputLimits(t *testing.T) {
	registry := app.NewRegistry(Module)
	for _, tc := range []struct{ args, valid, invalid string }{
		{"finance payment-params set --month 2026-11 --currency CNY --deduction-rate", "0.1234", "0.12345"},
		{"appeals approve --id A --amount 1 --comments", strings.Repeat("批", 495), strings.Repeat("批", 496)},
		{"appeals reprocess --id A --decision approve --amount 1 --comments", strings.Repeat("评", 495), strings.Repeat("评", 496)},
		{"appeals reject --id A --reason", strings.Repeat("驳", 1000), strings.Repeat("驳", 1001)},
	} {
		validate := func(value string) error {
			return registry.Validate(strings.Fields(tc.args + " " + value + " --out preview.plan"))
		}
		if validate(tc.valid) != nil || validate(tc.invalid) == nil {
			t.Errorf("invalid boundary for %s", tc.args)
		}
	}
}

func appealPage(status, locked string) string {
	return `{"data":[{"id":"A","mentor":{"id":"M"},"paymentMonth":"2026-11","counselor":{"id":"me"},"status":"` + status + `","settlementLocked":` + locked + `}]}`
}

func TestAppealSettlementLock(t *testing.T) {
	locked := "true"
	status := "PENDING"
	f := func(r *http.Request) (int, string) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/financial/mentor-appeals/A":
			return 200, `{"appeal":{"id":"A","mentor":{"id":"M"},"paymentMonth":"2026-11","counselor":{"id":"me"},"status":"` + status + `"}}`
		case "GET /api/financial/mentor-appeals":
			q := r.URL.Query()
			if q.Get("mentorId") != "M" || q.Get("paymentMonth") != "2026-11" || q.Has("allCounselors") {
				t.Fatal(q)
			}
			return 200, appealPage(status, locked)
		default:
			t.Fatal(r.Method, r.URL)
			return 500, ""
		}
	}
	plan := filepath.Join(t.TempDir(), "review.plan")
	for _, args := range []string{"preview --amount 1", "approve --amount 1 --out " + plan, "reject --reason no --out " + plan} {
		run(t, "Counselor", f, "appeals "+args+" --id A", "APPEAL_ALREADY_SETTLED")
	}
	status = "APPROVED"
	for _, args := range []string{"reopen --out " + plan, "reprocess --decision reject --reason no --out " + plan} {
		run(t, "Counselor", f, "appeals "+args+" --id A", "APPEAL_ALREADY_SETTLED")
	}
	locked = "null"
	run(t, "Counselor", f, "appeals reopen --id A --out "+plan, "INVALID_RESPONSE")
	locked = "false"
	run(t, "Counselor", f, "appeals reopen --id A --out "+plan, "")
	locked = "true"
	run(t, "Counselor", f, "appeals reopen --plan "+plan+" --confirm", "APPEAL_ALREADY_SETTLED")
}

func TestWithdrawConfirmation(t *testing.T) {
	cmd := "finance settlements withdraw-confirmation"
	plan := filepath.Join(t.TempDir(), "withdraw.plan")
	preview := cmd + " --month 2026-11 --settlement-id S --out " + plan
	apply := cmd + " --plan " + plan + " --confirm"
	for _, role := range []string{"Counselor", "MentorManager", "Mentor", "Student"} {
		run(t, role, nil, preview, "FORBIDDEN")
	}
	const ready = `{"data":[{"settlementId":"S","mentorId":"M","totalAmount":10,"paymentInfo":null}]}`
	data := ready
	after := "UNCONFIRMED"
	writes := 0
	f := func(r *http.Request) (int, string) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/financial/ready-to-pay":
			if r.URL.Query().Get("settlementMonth") != "2026-11" {
				t.Fatal(r.URL)
			}
			return 200, data
		case "PATCH /api/financial/settlements/S/withdraw-confirmation":
			if r.Body != nil {
				t.Fatal("unexpected body")
			}
			writes++
			return 204, ""
		case "GET /api/financial/mentor-confirm/details":
			if r.URL.Query().Get("providerUserId") != "M" || r.URL.Query().Get("settlementMonth") != "2026-11" {
				t.Fatal(r.URL)
			}
			return 200, `{"summary":{"settlementMonth":"2026-11","settlementStatus":"` + after + `"}}`
		}
		t.Fatal(r.URL)
		return 500, ""
	}
	run(t, "FinanceAdmin", f, preview, "")
	data = `{"data":[]}`
	run(t, "FinanceAdmin", f, apply, "CONFLICT")
	data = strings.Replace(ready, "10", "12", 1)
	run(t, "FinanceAdmin", f, apply, "STALE_FINANCIAL_PLAN")
	if writes != 0 {
		t.Fatal(writes)
	}
	data = ready
	result := run(t, "FinanceAdmin", f, apply, "")
	if writes != 1 || !strings.Contains(result, "UNCONFIRMED") {
		t.Fatal(writes, result)
	}
	after = "PAID"
	preview += ".second"
	apply = cmd + " --plan " + plan + ".second --confirm"
	run(t, "Admin", f, preview, "")
	run(t, "Admin", f, apply, "FINANCIAL_OUTCOME_UNKNOWN")
	if writes != 2 {
		t.Fatal(writes)
	}
}

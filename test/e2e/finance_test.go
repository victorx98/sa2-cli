package e2e

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestFinancialPayment(t *testing.T) {
	var paid atomic.Bool
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login", "/api/auth/refresh":
			writeJSON(w, 200, map[string]any{"accessToken": mockAccess, "refreshToken": mockRefresh, "user": map[string]any{"id": boundaryID, "email": "243099926@qq.com", "roles": []map[string]string{{"enName": "FinanceAdmin"}}}})
		case "/api/financial/ready-to-pay":
			if r.URL.Query().Get("settlementMonth") != "2026-11" {
				t.Error("wrong month")
			}
			w.Write([]byte(`{"data":[{"settlementId":"S","mentorId":"M","totalAmount":100,"paymentInfo":{"paymentCurrency":"USD","cardNumber":"private-value"}}]}`))
		case "/api/financial/settlements/S/paid":
			body := decodeBody(t, r)
			if r.Method != "PATCH" || body["paymentCurrency"] != "USD" || body["exchangeRate"] != 1.0 || body["deductionRate"] != 0.0 || paid.Swap(true) {
				t.Errorf("unexpected payment %v", body)
			}
			w.Write([]byte(`{"settlementId":"S","status":"PAID","paidAt":"2026-12-01T00:00:00.000Z","paymentCurrency":"USD","actualAmount":100}`))
		case "/api/financial/paid":
			if r.URL.Query().Get("mentorId") != "M" || !paid.Load() {
				t.Error("wrong verification")
			}
			w.Write([]byte(`{"pagination":{"total":1},"data":[{"mentorId":"M","totalAmount":100,"paidCurrency":"USD","actualAmount":100,"paidAt":"2026-12-01T00:00:00.000Z"}]}`))
		default:
			t.Errorf("unexpected endpoint %s", r.URL)
			w.WriteHeader(404)
		}
	})
	h.login()
	h.expect(h.command("", "", "appeals", "reject", "--id", "A", "--reason", "no", "--out", "unused.plan"), 1, "FORBIDDEN")
	plan := filepath.Join(t.TempDir(), "payment.plan")
	raw := h.expect(h.command("", "", "finance", "settlements", "mark-paid", "--month", "2026-11", "--settlement-id", "S", "--out", plan), 0, "")
	b, err := os.ReadFile(plan)
	if err != nil || bytes.Contains(append(raw, b...), []byte("private-value")) || paid.Load() {
		t.Fatal("unsafe preview", err)
	}
	h.expect(h.command("", "", "finance", "settlements", "mark-paid", "--plan", plan, "--confirm"), 0, "")
	if !paid.Load() {
		t.Fatal("missing payment")
	}
}

func TestFinancialWithdrawalPaymentRace(t *testing.T) {
	var attempts atomic.Int32
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login", "/api/auth/refresh":
			writeJSON(w, 200, map[string]any{"accessToken": mockAccess, "refreshToken": mockRefresh, "user": map[string]any{"id": boundaryID, "email": "243099926@qq.com", "roles": []map[string]string{{"enName": "FinanceAdmin"}}}})
		case "/api/financial/ready-to-pay":
			w.Write([]byte(`{"data":[{"settlementId":"S","mentorId":"M","totalAmount":100,"paymentInfo":{"cardNumber":"private-value"}}]}`))
		case "/api/financial/settlements/S/withdraw-confirmation":
			if r.Method != "PATCH" || attempts.Add(1) != 1 {
				t.Error("unexpected withdrawal")
			}
			writeJSON(w, 409, map[string]string{"message": "Settlement already paid"})
		default:
			t.Errorf("unexpected endpoint %s", r.URL)
			w.WriteHeader(404)
		}
	})
	h.login()
	plan := filepath.Join(t.TempDir(), "withdraw.plan")
	raw := h.expect(h.command("", "", "finance", "settlements", "withdraw-confirmation", "--month", "2026-11", "--settlement-id", "S", "--out", plan), 0, "")
	if bytes.Contains(raw, []byte("private-value")) || attempts.Load() != 0 {
		t.Fatal("unsafe withdrawal preview")
	}
	h.expect(h.command("", "", "finance", "settlements", "withdraw-confirmation", "--plan", plan, "--confirm"), 1, "CONFLICT")
	if attempts.Load() != 1 {
		t.Fatal("expected exactly one withdrawal attempt")
	}
}

package contracts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const (
	studentID        = "11111111-1111-4111-8111-111111111111"
	contractID       = "22222222-2222-4222-8222-222222222222"
	userID           = "33333333-3333-4333-8333-333333333333"
	otherID          = "44444444-4444-4444-8444-444444444444"
	pathPrefix       = "/api/students/" + studentID + "/service-records"
	exactBalancePath = "/api/students/" + studentID + "/contracts/" + contractID + "/entitlements/External/balance"
	recordsDTO       = `{"identityDocument":{"passportNumber":"private"},"basicInfo":{"email":"private"},"offers":[{"id":"private"}],"contracts":[%s,{"contractId":"` + otherID + `","contractTitle":"other contract"}]}`
)

var targetFlags = []string{"--student-id", studentID, "--contract-id", contractID}

func fixtureEnv(roles []string, transport testkit.Transport) app.Env {
	return app.Env{
		Origin: "https://example.test", Identity: api.Identity{ID: userID, Roles: roles},
		Token: []byte("mock-access"), API: api.Client{HTTP: &http.Client{Transport: transport}},
	}
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func invoke(t *testing.T, env app.Env, command string, args ...string) (any, error) {
	t.Helper()
	registry := app.NewRegistry(Module)
	group, remaining, ok := registry.Lookup(append(strings.Fields(command), args...))
	if !ok {
		t.Fatalf("unknown command %q", command)
	}
	call, err := group.Parse(remaining)
	if err != nil {
		t.Fatalf("parse %q: %v", command, err)
	}
	return call.Run(context.Background(), env)
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var business *api.BusinessError
	var local *clierr.Error
	if errors.As(err, &business) && business.Code == code || errors.As(err, &local) && local.Code == code {
		return
	}
	t.Fatalf("error = %v, want %s", err, code)
}

func requestBody(t *testing.T, request *http.Request) object {
	t.Helper()
	var body object
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestRoleGate(t *testing.T) {
	for _, role := range []string{"student", "mentor", "PartnerCounselor", "ProxyPartner", "PlacementCounselor", "PlacementCounselorManager", "SupportCounselor", "Sales", "Market", "BD", "TalentAdmin", "FinanceAdmin"} {
		t.Run(role, func(t *testing.T) {
			env := fixtureEnv([]string{role}, func(r *http.Request) (*http.Response, error) {
				t.Fatalf("unexpected business request: %s", r.URL)
				return nil, nil
			})
			_, err := invoke(t, env, "contracts list", "--student-id", studentID)
			assertCode(t, err, "FORBIDDEN")
		})
	}
	env := fixtureEnv([]string{"Counselor"}, func(r *http.Request) (*http.Response, error) {
		t.Fatalf("SOP management request from counselor: %s", r.URL)
		return nil, nil
	})
	_, err := invoke(t, env, "products sop-templates list")
	assertCode(t, err, "FORBIDDEN")
	if _, err := invoke(t, app.Env{}, "contracts schema"); err != nil {
		t.Fatal(err)
	}
}

func TestReadContractAndLedger(t *testing.T) {
	env := fixtureEnv([]string{"Student", "CoUnSeLoR"}, func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer mock-access" {
			t.Fatalf("unexpected request %v", r)
		}
		switch r.URL.Path {
		case pathPrefix:
			return response(200, fmt.Sprintf(recordsDTO, `{"contractId":"`+contractID+`","contractTitle":"Selected contract"}`)), nil
		case "/api/contracts/service-ledgers":
			q := r.URL.Query()
			if q.Get("studentId") != studentID || q.Get("page") != "2" || q.Get("pageSize") != "20" ||
				q.Get("type") != "adjustment" || q.Get("includeBookingDetails") != "false" {
				t.Fatalf("unexpected query: %v", q)
			}
			return response(200, `{"data":[{"type":"adjustment","quantity":1.25,"bookingDetails":{"private":"value"},"studentNameCn":"private"}],"page":2,"pageSize":20,"totalPages":2,"total":21}`), nil
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
			return nil, nil
		}
	})
	get, err := invoke(t, env, "contracts get", targetFlags...)
	if err != nil || !strings.Contains(string(jsonValue(get)), "Selected contract") ||
		strings.Contains(string(jsonValue(get)), "private") || strings.Contains(string(jsonValue(get)), "other contract") {
		t.Fatalf("contract = %#v, error = %v", get, err)
	}
	ledger, err := invoke(t, env, "entitlements ledger", "--student-id", studentID, "--page", "2", "--type", "adjustment")
	if err != nil || !strings.Contains(string(jsonValue(ledger)), "1.25") || strings.Contains(string(jsonValue(ledger)), "private") {
		t.Fatalf("ledger = %#v, error = %v", ledger, err)
	}
}

func TestTeamPreviewConfirmAndStalePlan(t *testing.T) {
	members := `[{"id":"` + userID + `"}]`
	writes := 0
	env := fixtureEnv([]string{"counselor"}, func(r *http.Request) (*http.Response, error) {
		switch r.Method + " " + r.URL.Path {
		case http.MethodGet + " " + pathPrefix:
		case http.MethodPut + " " + pathPrefix + "/contracts/" + contractID + "/team/daitou":
			writes++
			body := requestBody(t, r)
			if string(body["userIds"]) != "[]" || string(body["expectedUserIds"]) != `["`+userID+`"]` {
				t.Fatalf("unexpected team write %s", jsonValue(body))
			}
			members = "[]"
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		return response(200, fmt.Sprintf(recordsDTO, `{"contractId":"`+contractID+`","team":{"daitou":`+members+`}}`)), nil
	})
	file := filepath.Join(t.TempDir(), "team.plan")
	flags := append(append([]string{}, targetFlags...), "--role", "daitou", "--clear", "--out", file)
	preview, err := invoke(t, env, "contracts team replace", flags...)
	if err != nil || writes != 0 || !strings.Contains(string(jsonValue(preview)), `"removedUserIds":["`+userID+`"]`) {
		t.Fatalf("preview = %#v, writes = %d, error = %v", preview, writes, err)
	}
	wrongActor := env
	wrongActor.Identity.ID = otherID
	_, err = invoke(t, wrongActor, "contracts team replace", "--confirm", "--plan", file)
	assertCode(t, err, "INVALID_PLAN_FILE")
	if _, err := invoke(t, env, "contracts team replace", "--confirm", "--plan", file); err != nil || writes != 1 {
		t.Fatalf("writes = %d, error = %v", writes, err)
	}
	_, err = invoke(t, env, "contracts team replace", "--confirm", "--plan", file)
	assertCode(t, err, "STALE_CONTRACT_PLAN")
	if writes != 1 {
		t.Fatalf("writes = %d, want 1", writes)
	}
}

func TestEntitlementPreviewAndUnknownOutcome(t *testing.T) {
	writes := 0
	env := fixtureEnv([]string{"admin"}, func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == exactBalancePath {
			return response(200, `[{"totalQuantity":8,"consumedQuantity":3,"heldQuantity":2,"availableQuantity":3}]`), nil
		}
		if r.Method != http.MethodPut || r.URL.Path != pathPrefix+"/contracts/"+contractID+"/entitlements/External" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		writes++
		if body := requestBody(t, r); string(body["totalQuantity"]) != "5.25" {
			t.Fatalf("unexpected total payload: %s", jsonValue(body))
		}
		return nil, errors.New("fixture connection lost")
	})
	file := filepath.Join(t.TempDir(), "total.plan")
	flags := append(append([]string{}, targetFlags...), "--out", file, "--service-type", "External", "--total", "4.25")
	_, err := invoke(t, env, "entitlements set-total", flags...)
	assertCode(t, err, "ENTITLEMENT_BELOW_USAGE")
	if writes != 0 {
		t.Fatalf("preview wrote %d times", writes)
	}
	flags[len(flags)-1] = "5.25"
	if _, err := invoke(t, env, "entitlements set-total", flags...); err != nil {
		t.Fatal(err)
	}
	_, err = invoke(t, env, "entitlements set-total", "--confirm", "--plan", file)
	assertCode(t, err, "OUTCOME_UNKNOWN")
	if writes != 1 {
		t.Fatalf("writes = %d, want 1", writes)
	}
}

func TestContractClosureAndSigningFields(t *testing.T) {
	writes := 0
	env := fixtureEnv([]string{"counselor"}, func(r *http.Request) (*http.Response, error) {
		record := `{"contractId":"` + contractID + `","studentStatus":"In progress","actualEndDate":null}`
		if r.Method == http.MethodGet && r.URL.Path == pathPrefix {
			return response(200, fmt.Sprintf(recordsDTO, record)), nil
		}
		if r.Method != http.MethodPatch || r.URL.Path != pathPrefix+"/contracts/"+contractID {
			t.Fatalf("unexpected request %v", r)
		}
		writes++
		body := requestBody(t, r)
		if body.text("studentStatus") != "Completed - ended" {
			t.Fatalf("unexpected patch: %s", jsonValue(body))
		}
		if body["closingSurvey"] == nil {
			return response(409, `{"code":"CLOSING_SURVEY_DECISION_REQUIRED","message":"Say whether the student gets the closing survey"}`), nil
		}
		if string(body["closingSurvey"]) != `{"send":false,"skipReason":"declined"}` {
			t.Fatalf("unexpected survey decision %s", body["closingSurvey"])
		}
		return response(200, fmt.Sprintf(recordsDTO, `{"contractId":"`+contractID+`","studentStatus":"Completed - ended"}`)), nil
	})
	dir := t.TempDir()
	patch := filepath.Join(dir, "patch.json")
	preview := func(body, name string) (string, error) {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.WriteFile(patch, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := invoke(t, env, "contracts update", append(append([]string{}, targetFlags...), "--input", patch, "--out", file)...)
		return file, err
	}
	_, err := preview(`{"mentorSigningPromotion":"restricted"}`, "signing.plan")
	assertCode(t, err, "FORBIDDEN")
	file, err := preview(`{"studentStatus":"Completed - ended"}`, "ending.plan")
	if err != nil {
		t.Fatal(err)
	}
	_, err = invoke(t, env, "contracts update", "--confirm", "--plan", file)
	assertCode(t, err, "CLOSING_SURVEY_DECISION_REQUIRED")
	file, err = preview(`{"studentStatus":"Completed - ended","closingSurvey":{"send":false,"skipReason":"declined"}}`, "survey.plan")
	if err != nil {
		t.Fatal(err)
	}
	result, err := invoke(t, env, "contracts update", "--confirm", "--plan", file)
	if err != nil || writes != 2 || !strings.Contains(string(jsonValue(result)), "Completed - ended") {
		t.Fatalf("result = %#v, writes = %d, error = %v", result, writes, err)
	}
}

func TestProductSopMatchesAllExactNamesAndReadsBack(t *testing.T) {
	writes := 0
	env := fixtureEnv([]string{"Admin"}, func(r *http.Request) (*http.Response, error) {
		switch r.Method + " " + r.URL.Path {
		case "GET " + catalogProducts + "/" + contractID:
			return response(200, `{"id":"`+contractID+`","name":"Plan"}`), nil
		case "GET " + adminTemplates:
			return response(200, `[{"id":"`+userID+`","name":"Standard","isActive":true}]`), nil
		case "GET " + adminProducts:
			q := r.URL.Query()
			if q.Get("keyword") != "Plan" {
				t.Fatalf("unexpected mapping query %v", q)
			}
			sop := `"sopPending":true,"sopTemplate":null`
			if writes > 0 {
				sop = `"sopPending":false,"sopTemplate":{"id":"` + userID + `"}`
			}
			switch q.Get("page") {
			case "1":
				return response(200, `{"pageSize":2,"total":3,"items":[{"id":"`+contractID+`","name":"Plan",`+sop+`},{"id":"`+studentID+`","name":"Plan Plus"}]}`), nil
			case "2":
				return response(200, `{"pageSize":2,"total":3,"items":[{"id":"`+otherID+`","name":" Plan ",`+sop+`}]}`), nil
			}
		case "PATCH " + adminProducts + "/" + contractID + "/sop-template/confirmed":
			writes++
			body := requestBody(t, r)
			if body.text("sopTemplateId") != userID || body.text("expectedProductName") != "Plan" ||
				!sameJSON(body["expectedProductIds"], jsonValue([]string{contractID, otherID})) {
				t.Fatalf("unexpected mapping write %s", jsonValue(body))
			}
			return response(200, `{"productName":"Plan","updatedCount":2}`), nil
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		return nil, nil
	})
	file := filepath.Join(t.TempDir(), "mapping.plan")
	preview, err := invoke(t, env, "products sop-mappings set", "--product-id", contractID, "--sop-template-id", userID, "--out", file)
	raw := string(jsonValue(preview))
	if err != nil || writes != 0 || !strings.Contains(raw, otherID) || strings.Contains(raw, "Plan Plus") {
		t.Fatalf("preview = %s, writes = %d, error = %v", raw, writes, err)
	}
	if _, err := invoke(t, env, "products sop-mappings set", "--confirm", "--plan", file); err != nil || writes != 1 {
		t.Fatalf("writes = %d, error = %v", writes, err)
	}
}

func TestSopTemplateLifecycle(t *testing.T) {
	var writes []string
	name, monthly, active := "", true, true
	env := fixtureEnv([]string{"admin"}, func(r *http.Request) (*http.Response, error) {
		switch r.Method + " " + r.URL.Path {
		case "GET " + adminTemplates:
			if name == "" {
				return response(200, "[]"), nil
			}
			return response(200, fmt.Sprintf(`[{"id":%q,"code":"standard","name":%q,"defaultMonthlyReportRequired":%t,"isActive":%t}]`, userID, name, monthly, active)), nil
		case "POST " + adminTemplates:
			body := requestBody(t, r)
			if body.text("code") != "standard" || body.text("name") != "Standard" {
				t.Fatalf("unexpected create body %s", jsonValue(body))
			}
			name, monthly = body.text("name"), false
		case "PATCH " + adminTemplates + "/" + userID:
			body := requestBody(t, r)
			if body.text("name") != "Standard <Updated>" || string(body["defaultMonthlyReportRequired"]) != "true" {
				t.Fatalf("unexpected update body %s", jsonValue(body))
			}
			name, monthly = body.text("name"), true
		case "PATCH " + adminTemplates + "/" + userID + "/status":
			body := requestBody(t, r)
			if string(body["isActive"]) != "false" {
				t.Fatalf("unexpected status body %s", jsonValue(body))
			}
			active = false
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		writes = append(writes, r.URL.Path)
		return response(200, `{"id":"`+userID+`"}`), nil
	})
	for i, tc := range []struct {
		action string
		flags  []string
	}{
		{"create", []string{"--code", "standard", "--name", "Standard"}},
		{"update", []string{"--sop-template-id", userID, "--name", "Standard <Updated>", "--monthly-report-required", "true"}},
		{"set-active", []string{"--sop-template-id", userID, "--active", "false"}},
	} {
		file := filepath.Join(t.TempDir(), "sop.plan")
		command := "products sop-templates " + tc.action
		if _, err := invoke(t, env, command, append(tc.flags, "--out", file)...); err != nil || len(writes) != i {
			t.Fatalf("%s preview error = %v, writes = %v", tc.action, err, writes)
		}
		if _, err := invoke(t, env, command, "--confirm", "--plan", file); err != nil || len(writes) != i+1 {
			t.Fatalf("%s error = %v, writes = %v", tc.action, err, writes)
		}
	}
}

func TestEntitlementCreatesMissingExactRow(t *testing.T) {
	var written bool
	env := fixtureEnv([]string{"counselor"}, func(r *http.Request) (*http.Response, error) {
		switch r.Method + " " + r.URL.Path {
		case "GET " + exactBalancePath:
			if !written {
				return response(200, "[]"), nil
			}
			return response(200, `[{"totalQuantity":1,"consumedQuantity":0,"heldQuantity":0,"availableQuantity":1}]`), nil
		case "GET /api/students/" + studentID + "/contracts":
			t.Error("a write preview or read-back used the shared balance endpoint")
			return response(200, `[{"totalQuantity":8,"consumedQuantity":3,"heldQuantity":0,"availableQuantity":5}]`), nil
		case "PUT " + pathPrefix + "/contracts/" + contractID + "/entitlements/External":
			if body := requestBody(t, r); written || string(body["totalQuantity"]) != "1" {
				t.Fatalf("unexpected entitlement write: %s", jsonValue(body))
			}
			written = true
			return response(200, fmt.Sprintf(recordsDTO, `{"contractId":"`+contractID+`"}`)), nil
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
			return nil, nil
		}
	})
	file := filepath.Join(t.TempDir(), "new-entitlement.plan")
	flags := append(append([]string{}, targetFlags...), "--out", file, "--service-type", "External", "--total", "1")
	preview, err := invoke(t, env, "entitlements set-total", flags...)
	if err != nil || written || !strings.Contains(string(jsonValue(preview)), `"exists":false`) {
		t.Fatalf("preview=%#v written=%t error=%v", preview, written, err)
	}
	if _, err := invoke(t, env, "entitlements set-total", "--confirm", "--plan", file); err != nil || !written {
		t.Fatalf("written=%t error=%v", written, err)
	}
}

func TestSopMappingLongNameAndGroupChanges(t *testing.T) {
	prefix := strings.Repeat("课", 100)
	name := prefix + "-full product name"
	for _, test := range []struct {
		change string
		want   string
	}{
		{"none", ""},
		{"at write", "STALE_CONTRACT_PLAN"},
		{"during read-back", "OUTCOME_UNKNOWN"},
	} {
		t.Run(test.change, func(t *testing.T) {
			var writes int
			env := fixtureEnv([]string{"admin"}, func(r *http.Request) (*http.Response, error) {
				switch r.Method + " " + r.URL.Path {
				case "GET " + catalogProducts + "/" + contractID:
					return response(200, fmt.Sprintf(`{"id":%q,"name":%q}`, contractID, name)), nil
				case "GET " + adminTemplates:
					return response(200, `[{"id":"`+userID+`","isActive":true}]`), nil
				case "GET " + adminProducts:
					if keyword := r.URL.Query().Get("keyword"); keyword != prefix {
						t.Fatalf("expected bounded keyword, got %q", keyword)
					}
					product := func(id, fullName string) object {
						row := object{"id": jsonValue(id), "name": jsonValue(fullName)}
						if writes > 0 {
							row["sopTemplate"] = jsonValue(map[string]string{"id": userID})
							row["sopPending"] = jsonValue(false)
						}
						return row
					}
					products := []object{product(contractID, name), product(studentID, prefix+"-different product")}
					if writes > 0 && test.change == "during read-back" {
						products = append(products, product(otherID, name))
					}
					return response(200, string(jsonValue(map[string]any{
						"items": products, "pageSize": 100, "total": len(products),
					}))), nil
				case "PATCH " + adminProducts + "/" + contractID + "/sop-template/confirmed":
					writes++
					body := requestBody(t, r)
					if body.text("expectedProductName") != name ||
						!sameJSON(body["expectedProductIds"], jsonValue([]string{contractID})) {
						t.Fatalf("unexpected confirmed group %s", jsonValue(body))
					}
					if test.change == "at write" {
						return response(409, `{"code":"STALE_CONTRACT_PLAN","message":"The product group changed"}`), nil
					}
					return response(200, fmt.Sprintf(`{"productName":%q,"updatedCount":1}`, name)), nil
				}
				t.Fatalf("unexpected request %s %s", r.Method, r.URL)
				return nil, nil
			})
			file := filepath.Join(t.TempDir(), "mapping.plan")
			preview, err := invoke(t, env, "products sop-mappings set", "--product-id", contractID, "--sop-template-id", userID, "--out", file)
			if err != nil || writes != 0 || strings.Contains(string(jsonValue(preview)), "different product") {
				t.Fatalf("unexpected preview: %v, %v", preview, err)
			}
			_, err = invoke(t, env, "products sop-mappings set", "--confirm", "--plan", file)
			if test.want != "" {
				assertCode(t, err, test.want)
			} else if err != nil {
				t.Fatal(err)
			}
			if writes != 1 {
				t.Fatalf("writes=%d, want 1", writes)
			}
		})
	}
}

func TestVerifyContractPatchNormalizesStoredFields(t *testing.T) {
	var record, patch object
	if err := json.Unmarshal([]byte(`{
		"mainCounselorRemark":"trimmed","deputyCounselorRemark":null,"monthlyReportRequired":false,
		"contractEndDate":"2027-11-08T00:00:00.000Z","sopTemplate":{"id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"},
		"signingAgreement":{"bonusClasses":["A","B"],"mentorSigningPromotion":"yes"}
	}`), &record); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{
		"mainCounselorRemark":"  trimmed ","deputyCounselorRemark":" ","monthlyReportRequired":false,
		"contractEndDate":"2027-11-08","sopTemplateId":"AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA",
		"bonusClasses":[" A ","A",""," B"],"mentorSigningPromotion":" yes "
	}`), &patch); err != nil {
		t.Fatal(err)
	}
	if !verifyContractPatch(record, patch) {
		t.Fatal("the server-normalized record must match the patch")
	}
	patch["sopTemplateId"] = jsonValue(nil)
	record["sopTemplate"] = jsonValue(nil)
	if !verifyContractPatch(record, patch) {
		t.Fatal("an explicitly cleared SOP must match")
	}
	delete(record, "deputyCounselorRemark")
	if verifyContractPatch(record, patch) {
		t.Fatal("a missing field is not proof a remark was cleared")
	}
}

func TestContractUpdateReportsOverwrittenFields(t *testing.T) {
	for key, value := range map[string]any{"mainCounselorRemark": "New remark", "monthlyReportRequired": true} {
		t.Run(key, func(t *testing.T) {
			var writes int
			env := fixtureEnv([]string{"counselor"}, func(r *http.Request) (*http.Response, error) {
				switch r.Method + " " + r.URL.Path {
				case "GET " + pathPrefix:
				case "PATCH " + pathPrefix + "/contracts/" + contractID:
					writes++
					if !sameJSON(requestBody(t, r)[key], jsonValue(value)) {
						t.Fatal("wrong patch")
					}
				default:
					t.Fatalf("unexpected request %s %s", r.Method, r.URL)
				}
				return response(200, fmt.Sprintf(recordsDTO, `{"contractId":"`+contractID+`","mainCounselorRemark":"Original","monthlyReportRequired":false}`)), nil
			})
			dir := t.TempDir()
			file, input := filepath.Join(dir, "contract.plan"), filepath.Join(dir, "patch.json")
			if err := os.WriteFile(input, jsonValue(map[string]any{key: value}), 0600); err != nil {
				t.Fatal(err)
			}
			flags := append(append([]string{}, targetFlags...), "--input", input, "--out", file)
			if _, err := invoke(t, env, "contracts update", flags...); err != nil || writes != 0 {
				t.Fatalf("preview writes=%d error=%v", writes, err)
			}
			_, err := invoke(t, env, "contracts update", "--confirm", "--plan", file)
			assertCode(t, err, "OUTCOME_UNKNOWN")
			if writes != 1 {
				t.Fatalf("writes=%d, want 1", writes)
			}
		})
	}
}

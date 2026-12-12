package placement

import (
	"encoding/json"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const companyID = "77777777-7777-4777-8777-777777777777"

func TestGeneratedOptionsFollowTheContract(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: referralCompanies + "?keyword=acme&page=2&status=active"})
	if _, err := invoke(t, env, "referrals", "companies", "list", "--keyword", "acme", "--status", "active", "--page", "2"); err != nil {
		t.Fatal(err)
	}
	env = fixture(t, exchange{method: "GET", path: "/api/query/placement/referrals/recommendations/precheck?jobIds=" + jobID +
		"&studentIds=" + studentID + "&studentIds=" + appID, body: `[]`})
	if _, err := invokeRaw(t, env, "referrals", "precheck", "--student-ids", studentID+","+appID, "--job-ids", jobID); err != nil {
		t.Fatal(err)
	}
	registry := app.NewRegistry(Module)
	for _, argv := range [][]string{
		{"referrals", "companies", "list", "--status", "archived"},
		{"referrals", "companies", "list", "--page", "two"},
		{"referrals", "companies", "get"},
		{"referrals", "companies", "get", "--id", "../x"},
		{"referrals", "precheck", "--student-ids", studentID},
		{"referrals", "manual"},
		{"bd", "analyze"},
		{"bd", "parse-jd", "--file", "/nonexistent/jd.pdf"},
		{"proxy", "permissions", "reset-password", "--user-ids", studentID},
		{"job-archive", "download", "--id", "1", "--part", "1"},
		{"referrals", "schema", "--operation", "companies list"},
	} {
		if err := registry.Validate(argv); err == nil {
			t.Errorf("%v was accepted", argv)
		} else if public, ok := clierr.Public(err); !ok || public.Exit != 2 {
			t.Errorf("%v: %v", argv, err)
		}
	}
}

func TestGeneratedWritePreviewsWithTheCurrentRecord(t *testing.T) {
	input := writeFile(t, `{"website":"https://acme.example"}`)
	current := exchange{method: "GET", path: referralCompanies + "/" + companyID, body: `{"id":"` + companyID + `","website":"old"}`}
	out, err := invoke(t, fixture(t, current), "referrals", "companies", "update", "--id", companyID, "--input", input)
	if err != nil || out["submitted"] != false || out["current"].(map[string]any)["website"] != "old" {
		t.Fatalf("preview %v %v", out, err)
	}
	commit := exchange{method: "PATCH", path: referralCompanies + "/" + companyID, body: `{"id":"` + companyID + `","website":"https://acme.example"}`,
		check: func(t *testing.T, _ *http.Request, body []byte) {
			if string(body) != `{"website":"https://acme.example"}` {
				t.Fatalf("sent %s", body)
			}
		}}
	out, err = invoke(t, fixture(t, current, commit), "referrals", "companies", "update", "--id", companyID, "--input", input, "--confirm")
	if err != nil || out["submitted"] != true {
		t.Fatalf("commit %v %v", out, err)
	}
}

func TestGeneratedBodiesAreChecked(t *testing.T) {
	for _, body := range []string{`{"studentId":"x"}`, `{"unknown":1}`} {
		_, err := invoke(t, fixture(t), "referrals", "manual", "--input", writeFile(t, body))
		if code(err) != "INVALID_ARGUMENT" {
			t.Errorf("%s: %v", body, err)
		}
	}
	_, err := invoke(t, fixture(t), "proxy", "permissions", "account-update", "--user-id", studentID, "--input", writeFile(t, `{"zohoPassword":"x"}`))
	if code(err) != "INVALID_ARGUMENT" {
		t.Fatalf("password field: %v", err)
	}
}

func TestEmptyDeleteResponseAndUnknownOutcome(t *testing.T) {
	path := proxyApplications + "/" + appID
	history := exchange{method: "GET", path: applicationsQuery + "/" + appID + "/history", body: `[]`}
	out, err := invoke(t, fixture(t, history, exchange{method: "DELETE", path: path, status: 204}), "proxy", "applications", "delete",
		"--application-id", appID, "--confirm")
	if err != nil || out["submitted"] != true || out["result"] != nil {
		t.Fatalf("delete %v %v", out, err)
	}
	_, err = invoke(t, fixture(t, history, exchange{method: "DELETE", path: path, status: 503}), "proxy", "applications", "delete",
		"--application-id", appID, "--confirm")
	if code(err) != "PLACEMENT_OUTCOME_UNKNOWN" {
		t.Fatalf("got %v", err)
	}
}

func TestPasswordsNeverReachTheOutput(t *testing.T) {
	env := fixture(t, exchange{method: "GET", path: permission + "/accounts",
		body: `[{"userId":"u","zohoEmail":"a@example.invalid","zohoPassword":"zoho-secret","saPassword":"sa-secret"}]`})
	out, err := invokeRaw(t, env, "proxy", "permissions", "accounts")
	if err != nil || strings.Contains(out, "secret") || !strings.Contains(out, "[hidden]") || !strings.Contains(out, "a@example.invalid") {
		t.Fatalf("accounts %s %v", out, err)
	}

	preview, err := invokeRaw(t, fixture(t), "proxy", "permissions", "reset-password", "--user-ids", studentID, "--password-stdin")
	if err != nil || !strings.Contains(preview, "standard input") {
		t.Fatalf("preview %s %v", preview, err)
	}
	stdin := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(stdin, []byte("New-Secret-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(stdin)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	env = fixture(t, exchange{method: "POST", path: permission + "/reset-password", body: `{"reset":1,"failed":[]}`,
		check: func(t *testing.T, _ *http.Request, body []byte) {
			if string(body) != `{"password":"New-Secret-1","userIds":["`+studentID+`"]}` {
				t.Fatalf("sent %s", body)
			}
		}})
	env.In = in
	out, err = invokeRaw(t, env, "proxy", "permissions", "reset-password", "--user-ids", studentID, "--password-stdin", "--confirm")
	if err != nil || strings.Contains(out, "New-Secret-1") {
		t.Fatalf("commit %s %v", out, err)
	}
}

func TestUploadsAndDownloads(t *testing.T) {
	jd := filepath.Join(t.TempDir(), "jd.txt")
	if err := os.WriteFile(jd, []byte("Data analyst"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := fixture(t, exchange{method: "POST", path: bdJobs + "/parse-jd", body: `{"text":"Data analyst"}`,
		check: func(t *testing.T, r *http.Request, body []byte) {
			_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil {
				t.Fatal(err)
			}
			form, err := multipart.NewReader(strings.NewReader(string(body)), params["boundary"]).ReadForm(1 << 20)
			if err != nil || len(form.File["file"]) != 1 || form.File["file"][0].Filename != "jd.txt" {
				t.Fatalf("form %v %v", form, err)
			}
		}})
	if out, err := invoke(t, env, "bd", "parse-jd", "--file", jd); err != nil || out["text"] != "Data analyst" {
		t.Fatalf("parse %v %v", out, err)
	}

	target := filepath.Join(t.TempDir(), "part-1.csv.gz")
	env = fixture(t, exchange{method: "GET", path: archive + "/exports/9/parts/1", body: "gzip-bytes"})
	out, err := invoke(t, env, "job-archive", "download", "--id", "9", "--part", "1", "--out", target)
	saved, _ := os.ReadFile(target)
	if err != nil || out["bytes"] != float64(10) || string(saved) != "gzip-bytes" {
		t.Fatalf("download %v %v %q", out, err, saved)
	}
	if err := app.NewRegistry(Module).Validate([]string{"job-archive", "download", "--id", "9", "--part", "1", "--out", target}); err == nil {
		t.Fatal("download overwrote an existing file")
	}
}

func TestOptionalBodyAndSchemas(t *testing.T) {
	env := fixture(t, exchange{method: "POST", path: grid + "/query", body: `{"rows":[]}`,
		check: func(t *testing.T, _ *http.Request, body []byte) {
			if string(body) != `{}` {
				t.Fatalf("sent %s", body)
			}
		}})
	if _, err := invoke(t, env, "proxy", "grid", "query"); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"referrals", "schema", "--operation", "manual"},
		{"bd", "schema", "--operation", "assign"},
		{"proxy", "schema", "--operation", "applications create"},
		{"job-archive", "schema", "--operation", "export"},
	} {
		if out, err := invoke(t, app.Env{}, argv...); err != nil || out["properties"] == nil {
			t.Errorf("%v: %v", argv, err)
		}
	}
}

func invokeRaw(t *testing.T, env app.Env, argv ...string) (string, error) {
	t.Helper()
	cmd, rest, ok := app.NewRegistry(Module).Lookup(argv)
	if !ok {
		t.Fatalf("no command for %v", argv)
	}
	inv, err := cmd.Parse(rest)
	if err != nil {
		return "", err
	}
	out, err := inv.Run(t.Context(), env)
	raw, _ := json.Marshal(out)
	return string(raw), err
}

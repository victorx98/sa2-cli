package app

import "testing"

func TestPreflightUsesPinnedRoles(t *testing.T) {
	check, err := newPreflight([]string{"student"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/reports/students/11111111-1111-1111-1111-111111111111/monthly-service-reports"
	if err := check("GET", path); err != nil {
		t.Fatalf("student should be allowed: %v", err)
	}
	blocked, err := newPreflight([]string{"viewer"})
	if err != nil {
		t.Fatal(err)
	}
	if err := blocked("GET", path); err == nil {
		t.Fatal("unlisted role should be rejected before the request")
	}
	if err := blocked("GET", "/api/not-in-snapshot"); err != nil {
		t.Fatalf("unknown routes should defer to server: %v", err)
	}
}

func TestSkipPreflightFlag(t *testing.T) {
	opts, rest, err := parseGlobal([]string{"--skip-preflight", "schema"})
	if err != nil || !opts.skipPreflight || len(rest) != 1 || rest[0] != "schema" {
		t.Fatalf("global preflight option lost: opts=%#v rest=%#v err=%v", opts, rest, err)
	}
}

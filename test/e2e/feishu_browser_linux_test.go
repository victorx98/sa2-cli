package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run as the fake xdg-open process. Only call back to the local test listener.
func TestFeishuBrowserHelper(t *testing.T) {
	if os.Getenv("SA2_TEST_BROWSER") != "1" {
		return
	}
	link, err := url.Parse(os.Args[len(os.Args)-1])
	if err != nil || link.Scheme+"://"+link.Host != os.Getenv("SA2_API_URL") || link.Path != "/auth/cli" {
		t.Fatal("unexpected login page")
	}
	port, proof, ok := strings.Cut(strings.TrimPrefix(link.Fragment, "sa2-cli="), ".")
	if !ok || len(proof) != 43 {
		t.Fatal("invalid callback")
	}
	origin := "http://127.0.0.1:" + port
	data, _ := json.Marshal(map[string]string{"code": "synthetic-browser-code", "proof": proof})
	req, err := http.NewRequest(http.MethodPost, origin+"/feishu", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatal(resp.StatusCode)
	}
}

func TestAgentFeishuBrowser(t *testing.T) {
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if r.URL.Path != "/api/auth/feishu/login" || json.NewDecoder(r.Body).Decode(&body) != nil || body["tempAuthCode"] != "synthetic-browser-code" {
			t.Error("unexpected authorization exchange")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply(w, mockRefresh+"browser")
	})
	for _, tc := range []struct {
		name, display, script string
		exit                  int
		code                  string
	}{
		{"headless", "", "", 1, "BROWSER_UNAVAILABLE"},
		{"missing", ":1", "", 1, "BROWSER_UNAVAILABLE"},
		{"failed", ":1", `echo "$1" >&2; exit 1`, 1, "BROWSER_UNAVAILABLE"},
		{"success", ":1", `exec "$TEST_BIN" -test.run=^TestFeishuBrowserHelper$ -- "$1"`, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.script != "" {
				if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			cmd := h.command("", "", "login", "--feishu", "--open-browser")
			cmd.Env = append(cmd.Env, "PATH="+dir, "DISPLAY="+tc.display, "WAYLAND_DISPLAY=", "TEST_BIN="+os.Args[0], "SA2_TEST_BROWSER=1")
			got := observe(cmd)
			if got.err != nil || got.exit != tc.exit || got.code != tc.code {
				t.Fatalf("exit %d, code %s, err %v", got.exit, got.code, got.err)
			}
			if strings.Contains(got.stderr, "sa2-cli=") || strings.Contains(got.stderr, h.origin) || bytes.Contains(got.data, []byte("sa2-cli=")) {
				t.Fatal("login URL leaked")
			}
			if tc.exit == 0 && (!strings.Contains(got.stderr, "QR code") || !bytes.Contains(got.data, []byte("user-id"))) {
				t.Fatal("missing prompt or identity")
			}
		})
	}
}

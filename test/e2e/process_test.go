package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victorx98/sa2-cli/cmd/sa2/commands"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/config"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

const (
	mockPassword = " synthetic-password "
	mockAccess   = "synthetic-access"
	mockRefresh  = "synthetic-refresh-"
)

// The fake vault keeps synthetic fixtures outside the application's lock directory.
type fixtureVault struct {
	dir   string
	fault string
}

func (v fixtureVault) Read(_ context.Context, key string) ([]byte, error) {
	if v.fault == "read" {
		return nil, session.ErrUnavailable
	}
	raw, err := os.ReadFile(filepath.Join(v.dir, key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, session.ErrNotFound
	}
	return raw, err
}

func (v fixtureVault) Write(_ context.Context, key string, value []byte) error {
	fault := "save"
	if bytes.Equal(value, []byte{1, 0}) {
		fault = "pending"
	}
	if v.fault == fault {
		return session.ErrUnavailable
	}
	return os.WriteFile(filepath.Join(v.dir, key), value, 0600)
}

func (v fixtureVault) Delete(_ context.Context, key string) error {
	err := os.Remove(filepath.Join(v.dir, key))
	if errors.Is(err, os.ErrNotExist) {
		return session.ErrNotFound
	}
	return err
}

func (fixtureVault) Close() {}

func TestChildProcess(t *testing.T) {
	if os.Getenv("SA2_TEST_CHILD") != "1" {
		return
	}
	certificate, err := os.ReadFile(os.Getenv("SA2_TEST_ROOT_CA"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certificate) {
		t.Fatal("invalid test CA")
	}
	client := api.NewHTTPClient()
	transport := client.Transport.(*http.Transport)
	transport.TLSClientConfig.RootCAs = roots
	// Route plain HTTP to the fixture even when testing the fixed development port.
	transport.Proxy = func(r *http.Request) (*url.URL, error) {
		if r.URL.Scheme == "http" {
			return url.Parse(os.Getenv("SA2_API_URL"))
		}
		return nil, nil
	}
	if os.Getenv("SA2_TEST_TIMEOUT") == "1" {
		client.Timeout = 500 * time.Millisecond
	}
	if os.Getenv("SA2_TEST_FAULT") == "dial" {
		transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("test connection refused")}
		}
	}
	runner := app.App{Registry: commands.Registry(),
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Version: "test",
		LoadConfig: func() (config.Settings, error) {
			return config.Settings{Origin: os.Getenv("SA2_API_URL")}, nil
		},
		API: api.Client{HTTP: client},
		OpenSession: func(context.Context) (session.Vault, *session.Locker, error) {
			fault := os.Getenv("SA2_TEST_FAULT")
			if fault == "open" {
				return nil, nil, session.ErrUnavailable
			}
			return fixtureVault{dir: os.Getenv("SA2_TEST_VAULT"), fault: fault},
				session.NewLocker(os.Getenv("SA2_TEST_LOCKS")), nil
		},
	}
	args := slices.Index(os.Args, "--")
	if args < 0 {
		t.Fatal("missing CLI arguments")
	}
	os.Exit(runner.Run(t.Context(), os.Args[args+1:]))
}

type harness struct {
	t      *testing.T
	dir    string
	origin string
}

func startHarness(t *testing.T, handler http.HandlerFunc) harness {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(filepath.Join(dir, "ca.pem"), cert, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "fixture-vault"), 0700); err != nil {
		t.Fatal(err)
	}
	return harness{t: t, dir: dir, origin: server.URL}
}

func (h harness) command(input, fault string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(h.t.Context(), os.Args[0], append([]string{"-test.run=^TestChildProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(),
		"SA2_TEST_CHILD=1",
		"SA2_API_URL="+h.origin,
		"SA2_TEST_ROOT_CA="+filepath.Join(h.dir, "ca.pem"),
		"SA2_TEST_VAULT="+filepath.Join(h.dir, "fixture-vault"),
		"SA2_TEST_LOCKS="+filepath.Join(h.dir, "locks"),
		"SA2_TEST_FAULT="+fault,
	)
	cmd.Stdin = strings.NewReader(input)
	return cmd
}

type observation struct {
	exit       int
	data       json.RawMessage
	code       string
	httpStatus int
	requestID  string
	stderr     string
	err        error
}

func observe(cmd *exec.Cmd) observation {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	exit := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exit = exitErr.ExitCode()
	} else if err != nil {
		return observation{err: err}
	}
	if bytes.Count(stdout.Bytes(), []byte("\n")) != 1 ||
		strings.Contains(stdout.String(), "synthetic-") {
		return observation{err: errors.New("invalid output streams")}
	}
	var result struct {
		Data  json.RawMessage `json:"data"`
		Error struct {
			Code       string `json:"code"`
			HTTPStatus int    `json:"httpStatus"`
			RequestID  string `json:"requestId"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return observation{err: err}
	}
	return observation{exit: exit, data: result.Data, code: result.Error.Code, httpStatus: result.Error.HTTPStatus,
		requestID: result.Error.RequestID, stderr: stderr.String()}
}

func (h harness) expect(cmd *exec.Cmd, exit int, code string) json.RawMessage {
	h.t.Helper()
	result := observe(cmd)
	if result.err != nil || result.exit != exit || result.code != code || result.stderr != "" {
		h.t.Fatalf("expected exit %d and %s, got %+v", exit, code, result)
	}
	return result.data
}

func (h harness) login() {
	h.t.Helper()
	h.expect(h.command(mockPassword+"\r\n", "", "login", "--email", "243099926@qq.com", "--password-stdin"), 0, "")
}

func reply(w http.ResponseWriter, token string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"accessToken": mockAccess, "refreshToken": token,
		"user": map[string]any{
			"id": "user-id", "email": "243099926@qq.com",
			"roles": []map[string]string{{"enName": "student"}},
		},
	})
}

func TestDevelopmentOrigin(t *testing.T) {
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.String() != "http://localhost:8094/api/auth/login" {
			t.Errorf("unexpected development request: %s %s", r.Method, r.URL)
		}
		reply(w, mockRefresh)
	})
	h.expect(h.command(mockPassword, "", "--dev", "login", "--email", "243099926@qq.com", "--password-stdin"), 0, "")
	if _, err := os.Stat(filepath.Join(h.dir, "fixture-vault", session.Key("http://localhost:8094"))); err != nil {
		t.Fatal("missing session for the local API origin", err)
	}
	h.expect(h.command("", "", "whoami"), 3, "LOGIN_REQUIRED")
	h.expect(h.command("", "", "--dev", "logout"), 0, "")
	h.expect(h.command("", "", "--dev", "sessions", "list"), 3, "LOGIN_REQUIRED")
}

func TestDevelopmentFlagsSkipUserConfiguration(t *testing.T) {
	for _, tc := range []struct {
		args []string
		exit int
		want string
	}{
		{[]string{"--dev", "--help"}, 0, "http://localhost:8094"},
		{[]string{"--dev", "--api-url", "https://sa2.mentorx.org", "sessions", "list"}, 2, "either --dev or --api-url"},
		{[]string{"--dev", "whoami", "--api-url=http://localhost:8094"}, 2, "either --dev or --api-url"},
		{[]string{"--dev", "whoami", "--api-url="}, 2, "either --dev or --api-url"},
		{[]string{"whoami", "--dev"}, 2, "INVALID_ARGUMENT"},
		{[]string{"--dev", "login", "--feishu"}, 2, "HTTPS"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var out bytes.Buffer
			runner := app.App{Registry: commands.Registry(), Out: &out, LoadConfig: func() (config.Settings, error) {
				t.Fatal("unexpected access to the user config")
				return config.Settings{}, nil
			}}
			if exit := runner.Run(t.Context(), tc.args); exit != tc.exit || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("exit %d, output %q; want exit %d containing %q", exit, &out, tc.exit, tc.want)
			}
		})
	}
}

func TestProcessSessionLifecycle(t *testing.T) {
	var mu sync.Mutex
	var refreshes []string
	var loginRequests int
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != http.MethodPost {
			t.Error("non-POST authentication request")
		}
		switch r.URL.Path {
		case "/api/auth/login":
			var input map[string]string
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil ||
				input["password"] != mockPassword || input["email"] != "243099926@qq.com" {
				t.Error("login request shape or password changed")
			}
			loginRequests++
			reply(w, mockRefresh+"0")
		case "/api/auth/refresh":
			var input map[string]string
			token := fmt.Sprint(mockRefresh, len(refreshes))
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["refreshToken"] != token {
				t.Error("refresh did not consume the latest token")
			}
			refreshes = append(refreshes, input["refreshToken"])
			reply(w, fmt.Sprint(mockRefresh, len(refreshes)))
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	h.expect(h.command("", "", "whoami"), 3, "LOGIN_REQUIRED")
	h.expect(h.command("", "open", "login", "--email", "243099926@qq.com", "--password-stdin"), 1, "CREDENTIAL_STORE_UNAVAILABLE")
	h.expect(h.command(mockPassword, "read", "login", "--email", "243099926@qq.com", "--password-stdin"), 1, "CREDENTIAL_STORE_UNAVAILABLE")
	h.expect(h.command("", "", "login", "--email", "243099926@qq.com"), 2, "INVALID_ARGUMENT")
	h.expect(h.command("", "", "whoami", "--api-url", "http://example.test"), 2, "INVALID_ARGUMENT")
	h.login()

	results := make(chan observation, 2)
	for range 2 {
		go func() { results <- observe(h.command("", "", "whoami")) }()
	}
	for range 2 {
		got := <-results
		if got.err != nil || got.exit != 0 ||
			string(got.data) != `{"id":"user-id","email":"243099926@qq.com","roles":["student"]}` {
			t.Fatalf("concurrent whoami failed: %+v", got)
		}
	}
	h.expect(h.command("", "", "--api-url", "https://127.0.0.1:1", "whoami"), 3, "LOGIN_REQUIRED")
	for range 2 {
		data := h.expect(h.command("", "", "logout"), 0, "")
		if string(data) != `{"loggedOut":true}` {
			t.Fatalf("unexpected logout result %s", data)
		}
	}
	h.expect(h.command("", "", "whoami"), 3, "LOGIN_REQUIRED")
	mu.Lock()
	defer mu.Unlock()
	if loginRequests != 1 || !slices.Equal(refreshes, []string{mockRefresh + "0", mockRefresh + "1"}) {
		t.Fatal("unexpected login or refresh count")
	}
	file, err := os.Stat(filepath.Join(h.dir, "locks", session.Key(h.origin)+".lock"))
	if err != nil || file.Size() != 0 {
		t.Fatal("application lock must exist and remain empty")
	}
}

func TestProcessFeishuSessionLifecycle(t *testing.T) {
	var exchanges atomic.Int32
	const authCode = "synthetic-feishu-code"
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		var input map[string]string
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&input) != nil {
			t.Error("expected a JSON POST")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/api/auth/feishu/login":
			exchanges.Add(1)
			if input["tempAuthCode"] != authCode || input["redirectUrl"] != "https://"+r.Host+"/auth" {
				t.Error("unexpected Feishu web code or redirect URL")
			}
			reply(w, mockRefresh+"feishu")
		case "/api/auth/refresh":
			if input["refreshToken"] != mockRefresh+"feishu" {
				t.Error("whoami did not use the saved Feishu session")
			}
			reply(w, mockRefresh+"rotated")
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	h.expect(h.command("", "", "login", "--feishu", "--api-url", "http://localhost:8094"), 2, "INVALID_ARGUMENT")
	h.expect(h.command("", "", "login", "--feishu", "--password-stdin"), 2, "INVALID_ARGUMENT")
	h.expect(h.command("", "", "login", "--feishu", "--email", "243099926@qq.com"), 2, "INVALID_ARGUMENT")

	h.expect(h.command("", "", "login", "--email", "243099926@qq.com", "--open-browser"), 2, "INVALID_ARGUMENT")
	h.expect(h.command("", "", "--dev", "login", "--feishu", "--open-browser"), 2, "INVALID_ARGUMENT")
	cmd := h.command("", "", "login", "--feishu")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	reader := bufio.NewReader(stderr)
	if line, err := reader.ReadString('\n'); err != nil || !strings.Contains(line, "browser on this computer") {
		t.Fatalf("authorization prompt = %q, %v", line, err)
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	loginURL, err := url.Parse(strings.TrimSpace(line))
	if err != nil || loginURL.Scheme+"://"+loginURL.Host != h.origin || loginURL.Path != "/auth/cli" {
		t.Fatalf("unexpected browser login URL: %v", err)
	}
	port, proof, ok := strings.Cut(strings.TrimPrefix(loginURL.Fragment, "sa2-cli="), ".")
	if !ok || len(proof) != 43 || loginURL.RawQuery != "" {
		t.Fatal("missing browser callback proof")
	}

	localOrigin := "http://127.0.0.1:" + port
	client := &http.Client{Timeout: 5 * time.Second}
	for _, attempt := range []struct {
		origin string
		proof  string
		status int
	}{
		{h.origin, proof, http.StatusForbidden},
		{localOrigin, "wrong-proof", http.StatusBadRequest},
		{localOrigin, proof, http.StatusNoContent},
	} {
		payload, err := json.Marshal(map[string]string{"code": authCode, "proof": attempt.proof})
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, localOrigin+"/feishu", bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", attempt.origin)
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != attempt.status {
			t.Fatalf("callback status = %d; want %d", response.StatusCode, attempt.status)
		}
	}
	if err := cmd.Wait(); err != nil || !strings.Contains(stdout.String(), `"id":"user-id"`) ||
		strings.Contains(stdout.String(), "synthetic-") {
		t.Fatalf("Feishu login result = %q, %v", stdout.String(), err)
	}
	h.expect(h.command("", "", "whoami"), 0, "")
	h.expect(h.command("", "", "logout"), 0, "")
	h.expect(h.command("", "", "whoami"), 3, "LOGIN_REQUIRED")
	if exchanges.Load() != 1 {
		t.Fatalf("Feishu exchanges = %d; want 1", exchanges.Load())
	}
}

func TestFeishuLoginCancellationStopsCallback(t *testing.T) {
	var exchanges atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		exchanges.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	var output bytes.Buffer
	dir := t.TempDir()
	runner := app.App{Registry: commands.Registry(),
		In: os.Stdin, Out: &output, Err: write,
		LoadConfig: func() (config.Settings, error) { return config.Settings{Origin: server.URL}, nil },
		API:        api.Client{HTTP: server.Client()},
		OpenSession: func(context.Context) (session.Vault, *session.Locker, error) {
			return fixtureVault{dir: dir}, session.NewLocker(filepath.Join(dir, "locks")), nil
		},
	}
	done := make(chan int, 1)
	go func() {
		defer write.Close()
		done <- runner.Run(ctx, []string{"login", "--feishu"})
	}()
	line, err := bufio.NewReader(read).ReadString('\n')
	if err != nil || !strings.Contains(line, "browser on this computer") {
		t.Fatalf("authorization prompt = %q, %v", line, err)
	}
	cancel()
	if exit := <-done; exit != 130 || !strings.Contains(output.String(), `"code":"CANCELLED"`) || exchanges.Load() != 0 {
		t.Fatalf("cancelled authorization exit = %d, output = %s, exchanges = %d", exit, &output, exchanges.Load())
	}
}

func TestProcessReusesAccessTokenUntilRefreshWindow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		expiresIn int
		refreshes int32
	}{
		{"valid access token", 600, 0},
		{"access token about to expire", 5, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var refreshes atomic.Int32
			h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
				expiresIn := tc.expiresIn
				if r.URL.Path == "/api/auth/refresh" {
					refreshes.Add(1)
					expiresIn = 600
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"accessToken": mockAccess, "refreshToken": mockRefresh, "expiresIn": expiresIn,
					"user": map[string]any{"id": "user-id", "roles": []map[string]string{{"enName": "student"}}},
				})
			})
			h.login()
			for range 2 {
				h.expect(h.command("", "", "whoami"), 0, "")
			}
			if got := refreshes.Load(); got != tc.refreshes {
				t.Fatalf("refreshes = %d, want %d", got, tc.refreshes)
			}
		})
	}
}

func TestProcessRefreshFailure(t *testing.T) {
	cases := []struct {
		name, fault, code      string
		status, exit, requests int
		timeout                bool
	}{
		{name: "pending write", fault: "pending", code: "CREDENTIAL_STORE_UNAVAILABLE", exit: 1, requests: 0},
		{name: "save", fault: "save", code: "CREDENTIAL_STORE_UNAVAILABLE", exit: 1, requests: 1},
		{name: "unauthorized", status: 401, code: "LOGIN_REQUIRED", exit: 3, requests: 1},
		{name: "server unavailable", status: 503, code: "SESSION_REFRESH_OUTCOME_UNKNOWN", exit: 1, requests: 1},
		{name: "timeout", timeout: true, code: "SESSION_REFRESH_OUTCOME_UNKNOWN", exit: 1, requests: 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/auth/login" {
					reply(w, mockRefresh+"0")
					return
				}
				requests.Add(1)
				switch {
				case test.timeout:
					_, _ = io.Copy(io.Discard, r.Body)
					select {
					case <-r.Context().Done():
					case <-time.After(8 * time.Second):
						t.Error("timed out request connection was not closed")
					}
				case test.status != 0:
					w.Header().Set("X-Request-ID", "test-refresh-request")
					w.WriteHeader(test.status)
					fmt.Fprint(w, mockRefresh+"error")
				default:
					reply(w, mockRefresh+"1")
				}
			})
			h.login()
			cmd := h.command("", test.fault, "whoami")
			if test.timeout {
				cmd.Env = append(cmd.Env, "SA2_TEST_TIMEOUT=1")
			}
			if test.status == 0 {
				h.expect(cmd, test.exit, test.code)
			} else {
				got := observe(cmd)
				if got.err != nil || got.exit != test.exit || got.code != test.code ||
					got.httpStatus != test.status || got.requestID != "test-refresh-request" {
					t.Fatalf("refresh error did not preserve safe diagnostics: %+v", got)
				}
			}
			if test.requests > 0 {
				if test.status == http.StatusUnauthorized {
					h.expect(h.command("", "", "whoami"), 3, "LOGIN_REQUIRED")
				} else {
					h.expect(h.command("", "", "whoami"), 1, "SESSION_REFRESH_OUTCOME_UNKNOWN")
				}
			}
			if observed := int(requests.Load()); observed != test.requests {
				t.Fatalf("refresh attempts = %d, want %d", observed, test.requests)
			}
		})
	}
}

func TestProcessRefreshCanRetryAfterDialFailure(t *testing.T) {
	var refreshes atomic.Int32
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/refresh" {
			refreshes.Add(1)
		}
		reply(w, mockRefresh+"1")
	})
	h.login()
	h.expect(h.command("", "dial", "whoami"), 1, "API_UNAVAILABLE")
	h.expect(h.command("", "", "whoami"), 0, "")
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("refresh attempts = %d, want 1", got)
	}
}

func TestProcessInterruptedAfterSendingRefresh(t *testing.T) {
	received := make(chan struct{}, 2)
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			reply(w, mockRefresh+"0")
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		received <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-time.After(8 * time.Second):
			t.Error("interrupted request connection was not closed")
		}
	})
	h.login()
	cmd := h.command("", "", "whoami")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	select {
	case <-received:
	case <-time.After(8 * time.Second):
		t.Fatal("refresh request was not received")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("killed command exited successfully")
	}
	h.expect(h.command("", "", "whoami"), 1, "SESSION_REFRESH_OUTCOME_UNKNOWN")
	select {
	case <-received:
		t.Fatal("the next process replayed the previous refresh token")
	default:
	}
}

func TestProcessRejectsRedirect(t *testing.T) {
	var redirected atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Add(1)
		w.WriteHeader(401)
	}))
	defer target.Close()
	h := startHarness(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})
	h.expect(h.command(mockPassword, "", "login", "--email", "243099926@qq.com", "--password-stdin"), 1, "API_UNAVAILABLE")
	if redirected.Load() != 0 {
		t.Fatal("authentication request followed a redirect")
	}
}

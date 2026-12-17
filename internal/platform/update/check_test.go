package update

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReleaseCheckRetriesThreeTimes(t *testing.T) {
	for _, succeedOnFourth := range []bool{true, false} {
		attempts := 0
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			attempts++
			status, body := http.StatusServiceUnavailable, ""
			if succeedOnFourth && attempts == 4 {
				status, body = http.StatusOK, `{"tag_name":"v0.1.7"}`
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}
		tag, err := fetchLatest(context.Background(), client, latestURL)
		if attempts != 4 {
			t.Fatalf("got %d requests, want 4", attempts)
		}
		if succeedOnFourth && (err != nil || tag != "v0.1.7") {
			t.Fatalf("fourth attempt should succeed: tag=%q err=%v", tag, err)
		}
		if !succeedOnFourth && err == nil {
			t.Fatal("four failed attempts should return an error")
		}
	}
}

func TestReleaseCheckRetriesNetworkErrors(t *testing.T) {
	attempts := 0
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		attempts++
		return nil, errors.New("network unavailable")
	})}
	if _, err := fetchLatest(context.Background(), client, latestURL); err == nil || attempts != maxAttempts {
		t.Fatalf("got %d attempts and error %v, want %d attempts and an error", attempts, err, maxAttempts)
	}
}

func TestVersionComparison(t *testing.T) {
	for _, tc := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.1.7", "v0.1.6", true},
		{"v0.2.0", "v0.10.0", false},
		{"v1.0.0", "v0.99.99", true},
		{"v0.1.6", "v0.1.6", false},
		{"v0.1.7-beta", "v0.1.6", false},
		{"v0.1.7", "dev", false},
	} {
		if got := newer(tc.latest, tc.current); got != tc.want {
			t.Errorf("newer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestUpdateHeadingColor(t *testing.T) {
	plain := updateHeading("v0.1.12", "v0.1.11", false)
	colored := updateHeading("v0.1.12", "v0.1.11", true)
	if strings.Contains(plain, "\x1b[") || !strings.Contains(plain, "[SA2_UPDATE_AVAILABLE]") {
		t.Fatalf("plain update heading: %q", plain)
	}
	if colored != "\n\x1b[1;31m"+strings.TrimSpace(plain)+"\x1b[0m\n" {
		t.Fatalf("colored update heading: %q", colored)
	}
}

func TestCachedUpdateIsShownOnEveryCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	if err := os.WriteFile(path, []byte(`{"checked":"`+time.Now().Format(time.RFC3339Nano)+`","tag":"v0.1.8"}`), 0600); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("fresh cache should not make a network request")
		return nil, nil
	})}
	for range 2 {
		var out strings.Builder
		check(context.Background(), "v0.1.7", &out, path, client, latestURL)
		if !strings.Contains(out.String(), "[SA2_UPDATE_AVAILABLE]") ||
			!strings.Contains(out.String(), "v0.1.8 (installed: v0.1.7)") ||
			!strings.Contains(out.String(), "after the business result (including a table)") ||
			!strings.Contains(out.String(), "SA2 CLI 更新：当前 v0.1.7，可用 v0.1.8") {
			t.Fatalf("missing update reminder: %q", out.String())
		}
	}
}

func TestNetworkFailureKeepsCachedUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	if err := os.WriteFile(path, []byte(`{"checked":"2020-01-01T00:00:00Z","tag":"v0.1.8"}`), 0600); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network unavailable")
	})}
	var out strings.Builder
	check(context.Background(), "v0.1.7", &out, path, client, latestURL)
	if !strings.Contains(out.String(), "[SA2_UPDATE_AVAILABLE]") {
		t.Fatalf("cached update lost after network failure: %q", out.String())
	}
}

func TestAPIErrorFallsBackToLatestPageRedirect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	apiAttempts, pageAttempts := 0, 0
	var order []string
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		response := &http.Response{Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}
		switch request.URL.Host {
		case "api.github.com":
			apiAttempts++
			order = append(order, "api")
			return nil, errors.New("connection reset")
		case "github.com":
			pageAttempts++
			order = append(order, "page")
			if request.Method != http.MethodHead {
				t.Errorf("fallback used %s, want HEAD", request.Method)
			}
			response.StatusCode = http.StatusFound
			response.Header.Set("Location", "https://github.com/victorx98/sa2-cli/releases/tag/v0.1.10")
			return response, nil
		default:
			t.Fatalf("unexpected host %s", request.URL.Host)
			return nil, nil
		}
	})}
	var out strings.Builder
	check(context.Background(), "v0.1.9", &out, path, client, latestURL)
	if apiAttempts != 1 || pageAttempts != 1 || strings.Join(order, ",") != "api,page" || !strings.Contains(out.String(), "[SA2_UPDATE_AVAILABLE]") || !strings.Contains(out.String(), "v0.1.10 (installed: v0.1.9)") {
		t.Fatalf("api=%d page=%d order=%v output=%q", apiAttempts, pageAttempts, order, out.String())
	}
	var state cached
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &state); err != nil || state.Failed || state.Tag != "v0.1.10" {
		t.Fatalf("cache=%+v error=%v", state, err)
	}
}

func TestFailedCheckRetriesAfterShortInterval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network unavailable")
	})}
	check(context.Background(), "v0.1.9", io.Discard, path, client, latestURL)
	var state cached
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &state); err != nil || !state.Failed {
		t.Fatalf("cache=%+v error=%v", state, err)
	}
	state.Checked = time.Now().Add(-failureInterval - time.Second)
	raw, _ = json.Marshal(state)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	attempts := 0
	client.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		attempts++
		return nil, errors.New("network unavailable")
	})
	check(context.Background(), "v0.1.9", io.Discard, path, client, latestURL)
	if attempts != maxAttempts+1 {
		t.Fatalf("got %d attempts after failure interval, want %d", attempts, maxAttempts+1)
	}
}

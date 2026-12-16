package update

import (
	"context"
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
		if !strings.Contains(out.String(), "SA2 CLI v0.1.8 is available") {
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
	if !strings.Contains(out.String(), "SA2 CLI v0.1.8 is available") {
		t.Fatalf("cached update lost after network failure: %q", out.String())
	}
}

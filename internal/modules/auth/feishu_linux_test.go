package auth

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAgentBrowserWaitEndsWithContext(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISPLAY", ":1")
	t.Setenv("PATH", dir)
	for _, want := range []error{context.Canceled, context.DeadlineExceeded} {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		if want == context.Canceled {
			time.AfterFunc(10*time.Millisecond, cancel)
		}
		var out bytes.Buffer
		_, err := waitForFeishuCode(ctx, "https://localhost", &out, true)
		cancel()
		if !errors.Is(err, want) || bytes.Contains(out.Bytes(), []byte("sa2-cli=")) {
			t.Fatalf("wait: %v, want %v", err, want)
		}
	}
}

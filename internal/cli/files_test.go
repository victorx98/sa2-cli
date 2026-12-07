package cli

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/internal/api"
)

type fileTransport func(*http.Request) (*http.Response, error)

func (f fileTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fileResponse(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestDirectFileUploadPreviewConfirmAndReadback(t *testing.T) {
	for _, mode := range []string{"single", "multipart"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "demo.mp4")
			size := 1024
			if mode == "multipart" {
				size = 6 << 20
			}
			if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
				t.Fatal(err)
			}
			parts := 0
			completed := false
			transport := fileTransport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Path {
				case "/api/files/direct-upload/plan":
					if r.Header.Get("Authorization") != "Bearer token" {
						t.Error("missing bearer token")
					}
					if mode == "single" {
						return fileResponse(`{"mode":"single","s3Key":"uploads/123e4567-e89b-42d3-a456-426614174000.mp4","fileName":"demo.mp4","url":"https://s3.example/upload","headers":{"Content-Type":"video/mp4"}}`), nil
					}
					return fileResponse(`{"mode":"multipart","s3Key":"uploads/123e4567-e89b-42d3-a456-426614174000.mp4","fileName":"demo.mp4","uploadId":"upload-1","uploadToken":"signed-token","partSize":5242880,"partCount":2}`), nil
				case "/api/files/direct-upload/part-url":
					raw, _ := io.ReadAll(r.Body)
					if !strings.Contains(string(raw), `"uploadToken":"signed-token"`) {
						t.Errorf("missing upload token: %s", raw)
					}
					return fileResponse(`{"url":"https://s3.example/upload","headers":{}}`), nil
				case "/api/files/direct-upload/complete":
					completed = true
					raw, _ := io.ReadAll(r.Body)
					if !strings.Contains(string(raw), `"etag":"\"etag\""`) || !strings.Contains(string(raw), `"uploadToken":"signed-token"`) {
						t.Errorf("missing ETag: %s", raw)
					}
					return fileResponse(`{"s3Key":"uploads/123e4567-e89b-42d3-a456-426614174000.mp4","completed":true}`), nil
				case "/api/files/download":
					return fileResponse(`{"data":{"url":"https://s3.example/read"}}`), nil
				}
				if r.URL.Host == "s3.example" {
					if r.Method == "GET" {
						return &http.Response{StatusCode: 206, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("x"))}, nil
					}
					if r.Method != "PUT" {
						t.Errorf("expected PUT")
					}
					n, _ := io.Copy(io.Discard, r.Body)
					if n != r.ContentLength {
						t.Errorf("part size mismatch")
					}
					parts++
					res := fileResponse("")
					res.Header.Set("ETag", `"etag"`)
					return res, nil
				}
				t.Fatalf("unexpected request %s %s", r.Method, r.URL)
				return nil, nil
			})
			a := App{API: api.Client{HTTP: &http.Client{Transport: transport}}}
			plan := filepath.Join(dir, "upload.plan")
			action := "direct-upload"
			preview, err := a.runFiles(context.Background(), "https://api.example", "actor", []byte("token"), fileOptions{action: action, file: path, out: plan})
			if err != nil {
				t.Fatal(err)
			}
			if preview.(map[string]any)["submitted"] != false || parts != 0 {
				t.Fatal("preview submitted")
			}
			result, err := a.runFiles(context.Background(), "https://api.example", "actor", []byte("token"), fileOptions{action: action, plan: plan, confirm: true})
			if err != nil {
				t.Fatal(err)
			}
			if result.(map[string]any)["verified"] != true || result.(map[string]any)["s3Key"] != "uploads/123e4567-e89b-42d3-a456-426614174000.mp4" || result.(map[string]any)["downloadUrl"] != "https://s3.example/read" {
				t.Fatal("not verified")
			}
			expected := 1
			if mode == "multipart" {
				expected = 2
			}
			if parts != expected || completed != (mode == "multipart") {
				t.Fatalf("parts=%d completed=%v", parts, completed)
			}
		})
	}
}

func TestFilePlanRejectsChangedContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	os.WriteFile(path, []byte("before"), 0600)
	a := App{}
	plan := filepath.Join(dir, "p")
	_, err := a.runFiles(context.Background(), "https://api.example", "actor", nil, fileOptions{action: "upload", file: path, folder: "uploads", out: plan})
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte("after"), 0600)
	_, err = a.runFiles(context.Background(), "https://api.example", "actor", nil, fileOptions{action: "upload", plan: plan, confirm: true})
	if err == nil {
		t.Fatal("changed file accepted")
	}
}

func TestAuthenticatedUploadAndDownload(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(source, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	uploaded := false
	downloaded := false
	transport := fileTransport(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Path == "/api/files/upload":
			if r.Header.Get("Authorization") != "Bearer token" {
				t.Error("missing bearer token")
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			file, _, err := r.FormFile("file")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			body, _ := io.ReadAll(file)
			if string(body) != "hello" || r.FormValue("folder") != "uploads" {
				t.Error("bad uploaded body")
			}
			uploaded = true
			return fileResponse(`{"data":{"s3Key":"uploads/key","fileName":"sample.txt"}}`), nil
		case r.URL.Path == "/api/files/download":
			if r.URL.Query().Get("key") != "uploads/key" {
				t.Error("wrong key")
			}
			return fileResponse(`{"data":{"url":"https://s3.example/read"}}`), nil
		case r.URL.Host == "s3.example":
			if r.Header.Get("Range") != "" {
				return &http.Response{StatusCode: 206, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("h"))}, nil
			}
			downloaded = true
			return fileResponse("hello"), nil
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
			return nil, nil
		}
	})
	a := App{API: api.Client{HTTP: &http.Client{Transport: transport}}}
	plan := filepath.Join(dir, "plan")
	if _, err := a.runFiles(context.Background(), "https://api.example", "actor", []byte("token"), fileOptions{action: "upload", file: source, folder: "uploads", out: plan}); err != nil {
		t.Fatal(err)
	}
	result, err := a.runFiles(context.Background(), "https://api.example", "actor", []byte("token"), fileOptions{action: "upload", plan: plan, confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if !uploaded || result.(map[string]any)["verified"] != true {
		t.Fatal("upload not verified")
	}
	out := filepath.Join(dir, "download.txt")
	result, err = a.runFiles(context.Background(), "https://api.example", "actor", []byte("token"), fileOptions{action: "download", key: "uploads/key", out: out})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != "hello" || !downloaded {
		t.Fatal("download content mismatch")
	}
	if result.(map[string]any)["bytes"] != int64(5) {
		t.Fatal("wrong byte count")
	}
	if _, err = a.runFiles(context.Background(), "https://api.example", "actor", []byte("token"), fileOptions{action: "download", key: "uploads/key", out: out}); err != errFileExists {
		t.Fatalf("overwrite allowed: %v", err)
	}
}

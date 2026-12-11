package gap

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGAPSourceReportMultipart(t *testing.T) {
	const pdf = "%PDF-1.7 document"
	path := inputFixture(t, "source.pdf", pdf)
	const pending = `"status":"pending","draftResetVersion":4`
	env := fixture(t, []string{"Counselor"}, recordWith(pending), recordWith(pending),
		exchange{method: "PUT", path: "/api/mentor/gap-eval/" + testID + "/source-report",
			body: `{"id":"` + otherID + `","fileName":"source.pdf"}`, check: func(r *http.Request) {
				if r.Header.Get(draftHeader) != "4" {
					t.Fatal("wrong multipart draft version")
				}
				form, err := r.MultipartReader()
				if err != nil {
					t.Fatal(err)
				}
				part, err := form.NextPart()
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(part)
				if err != nil || string(raw) != pdf || part.FormName() != "file" || part.FileName() != "source.pdf" {
					t.Fatalf("multipart content=%q form=%q file=%q err=%v", raw, part.FormName(), part.FileName(), err)
				}
				if _, err := form.NextPart(); err != io.EOF {
					t.Fatalf("unexpected multipart terminator: %v", err)
				}
			}})
	argv := []string{"source-report", "upload", "--record-id", testID, "--draft-version", "4", "--file", path}
	if got, err := invoke(t, env, argv...); err != nil || !strings.Contains(string(got), `"fileName":"source.pdf"`) {
		t.Fatalf("upload preview %s: %v", got, err)
	}
	if _, err := invoke(t, env, append(argv, "--confirm")...); err != nil {
		t.Fatal(err)
	}
}

func TestGAPPDFDownloadIsAtomic(t *testing.T) {
	const pdf = "%PDF-1.7 report"
	dir := t.TempDir()
	bad := filepath.Join(dir, "truncated.pdf")
	out := filepath.Join(dir, "report.pdf")
	path := "/api/counselor/gap-reports/" + testID + "/pdf?heightPt=841.89"
	headers := http.Header{"Content-Type": {"application/pdf"}}
	env := fixture(t, []string{"Admin", "Mentor"},
		exchange{method: "GET", path: path, headers: headers, length: 100, body: pdf},
		exchange{method: "GET", path: path, headers: headers, length: int64(len(pdf)), body: pdf,
			check: func(r *http.Request) {
				if r.Header.Get("Accept") != "application/pdf" {
					t.Fatal("missing PDF Accept")
				}
			}})
	_, err := invoke(t, env, "reports", "download", "--record-id", testID, "--out", bad)
	expectCode(t, err, "DOWNLOAD_FAILED")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("truncated download left files: %v %v", entries, err)
	}
	if _, err := invoke(t, env, "reports", "download", "--record-id", testID, "--out", out); err != nil {
		t.Fatal(err)
	}
	_, err = invoke(t, env, "reports", "download", "--record-id", testID, "--out", out)
	expectCode(t, err, "FILE_EXISTS")
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != pdf {
		t.Fatalf("file %q: %v", raw, err)
	}
}

func TestGAPSourceDownloadUsesOnlySignedCredentials(t *testing.T) {
	out := filepath.Join(t.TempDir(), "attachment.docx")
	env := fixture(t, []string{"Admin"},
		exchange{method: "GET", path: recordPath + "/source-report/download", body: `{"url":"https://files.invalid/object?signature=example"}`},
		exchange{method: "GET", path: "/object?signature=example", body: "source file", check: func(r *http.Request) {
			if r.URL.Host != "files.invalid" || r.Header.Get("Authorization") != "" || r.Header.Get("X-SA2-Origin") != "" {
				t.Fatal("signed download received SA2 credentials")
			}
		}})
	got, err := invoke(t, env, "source-report", "download", "--record-id", testID, "--out", out)
	if err != nil || strings.Contains(string(got), "signature") {
		t.Fatalf("download %s: %v", got, err)
	}
}

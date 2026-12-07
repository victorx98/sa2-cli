package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/api"
	"github.com/victorx98/sa2-cli/internal/writeflow"
)

const filesHelp = `sa2 files upload --file PATH [--folder FOLDER] --out PLAN
sa2 files upload --plan PLAN --confirm
sa2 files direct-upload --file PATH --out PLAN
sa2 files direct-upload --plan PLAN --confirm
sa2 files download --key S3_KEY --out PATH

Upload first writes a private preview plan. Confirm the same plan to submit and verify.
Both upload commands store only an S3 object. Direct upload switches to multipart above 200 MiB.
`

var errFileExists = errors.New("download destination exists")
var fileCode = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,79}$`)

type fileOptions struct {
	action, file, folder, out, plan, key string
	confirm                              bool
}
type filePlan struct {
	Path, Name, SHA256, Folder string
	Size                       int64
}

func parseFiles(args []string) (fileOptions, error) {
	var o fileOptions
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return o, flag.ErrHelp
	}
	o.action = args[0]
	f := flag.NewFlagSet("files "+o.action, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	switch o.action {
	case "upload", "direct-upload":
		f.StringVar(&o.file, "file", "", "")
		f.StringVar(&o.out, "out", "", "")
		f.StringVar(&o.plan, "plan", "", "")
		f.BoolVar(&o.confirm, "confirm", false, "")
		if o.action == "upload" {
			f.StringVar(&o.folder, "folder", "uploads", "")
		}
	case "download":
		f.StringVar(&o.key, "key", "", "")
		f.StringVar(&o.out, "out", "", "")
	default:
		return o, errArgument
	}
	if f.Parse(args[1:]) != nil || f.NArg() != 0 {
		return o, errArgument
	}
	if o.action == "download" {
		if o.key == "" || o.out == "" || o.confirm {
			return o, errArgument
		}
		return o, nil
	}
	preview := o.file != "" && o.out != "" && o.plan == "" && !o.confirm
	submit := o.plan != "" && o.confirm && o.file == "" && o.out == "" && (o.action != "upload" || o.folder == "uploads")
	if !preview && !submit {
		return o, errArgument
	}
	if preview && o.action == "upload" && (strings.TrimSpace(o.folder) == "" || strings.Contains(o.folder, "..") || strings.ContainsAny(o.folder, "\\?&#")) {
		return o, errArgument
	}
	return o, nil
}

func inspectFile(path string) (filePlan, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filePlan{}, errArgument
	}
	f, err := os.Open(absolute)
	if err != nil {
		return filePlan{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return filePlan{}, errArgument
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return filePlan{}, err
	}
	return filePlan{Path: absolute, Name: filepath.Base(absolute), Size: st.Size(), SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func (a App) runFiles(ctx context.Context, origin, actor string, token []byte, o fileOptions) (any, error) {
	if o.action == "download" {
		return a.downloadFile(ctx, origin, token, o.key, o.out)
	}
	kind := "files." + o.action
	var p filePlan
	if o.plan == "" {
		var err error
		p, err = inspectFile(o.file)
		if err != nil {
			return nil, err
		}
		p.Folder = o.folder
		if _, err = writeflow.Preview(o.out, kind, origin, actor, 15*time.Minute, p); err != nil {
			return nil, err
		}
		return map[string]any{"submitted": false, "plan": o.out, "mode": o.action, "fileName": p.Name, "fileSize": p.Size, "sha256": p.SHA256, "folder": p.Folder}, nil
	}
	return writeflow.Execute(o.plan, kind, origin, actor,
		func(p filePlan) error {
			current, err := inspectFile(p.Path)
			if err != nil {
				return err
			}
			if current.Size != p.Size || current.SHA256 != p.SHA256 || current.Name != p.Name {
				return writeflow.ErrStale
			}
			return nil
		},
		func(p filePlan) (any, error) {
			if o.action == "upload" {
				return a.uploadOrdinary(ctx, origin, token, p)
			}
			return a.uploadDirect(ctx, origin, token, p)
		},
		func(result any) error {
			value, ok := result.(map[string]any)
			if !ok || value["verified"] != true {
				return api.ErrOutcomeUnknown
			}
			return nil
		})
}

func fileHTTP(c api.Client) *http.Client {
	h := *c.HTTP
	h.Timeout = 0
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &h
}

func decodeUpload(res *http.Response, dst any) error {
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		return api.ErrInvalidResponse
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return api.ErrRejected
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var detail struct {
			Code      string `json:"code"`
			ErrorCode string `json:"errorCode"`
			Message   string `json:"message"`
			Error     struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &detail)
		code := "UPLOAD_REJECTED"
		for _, candidate := range []string{detail.Code, detail.ErrorCode, detail.Message, detail.Error.Code} {
			if fileCode.MatchString(candidate) {
				code = candidate
				break
			}
		}
		return &api.BusinessError{Status: res.StatusCode, Code: code}
	}
	if json.Unmarshal(raw, dst) != nil {
		return api.ErrInvalidResponse
	}
	return nil
}

func (a App) uploadOrdinary(ctx context.Context, origin string, token []byte, p filePlan) (any, error) {
	if len(token) == 0 {
		return nil, api.ErrRejected
	}
	f, err := os.Open(p.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		var e error
		if e = form.WriteField("folder", p.Folder); e == nil {
			var part io.Writer
			part, e = form.CreateFormFile("file", p.Name)
			if e == nil {
				_, e = io.Copy(part, f)
			}
		}
		if e == nil {
			e = form.Close()
		}
		_ = writer.CloseWithError(e)
	}()
	req, err := http.NewRequestWithContext(ctx, "POST", origin+"/api/files/upload", reader)
	if err != nil {
		return nil, api.ErrInvalidRequest
	}
	req.Header.Set("Authorization", "Bearer "+string(token))
	req.Header.Set("X-SA2-Origin", origin)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	res, err := fileHTTP(a.API).Do(req)
	if err != nil {
		return nil, api.ErrOutcomeUnknown
	}
	var result struct {
		Data struct {
			S3Key    string `json:"s3Key"`
			FileName string `json:"fileName"`
		} `json:"data"`
	}
	if err = decodeUpload(res, &result); err != nil {
		return nil, err
	}
	if result.Data.S3Key == "" {
		return nil, api.ErrOutcomeUnknown
	}
	downloadURL, err := a.verifyObject(ctx, origin, token, result.Data.S3Key)
	if err != nil {
		return nil, err
	}
	return map[string]any{"submitted": true, "verified": true, "mode": "ordinary", "s3Key": result.Data.S3Key, "downloadUrl": downloadURL, "fileName": result.Data.FileName, "fileSize": p.Size}, nil
}

func (a App) verifyObject(ctx context.Context, origin string, token []byte, key string) (string, error) {
	// The signed GET checks actual S3 content after transfer.
	var signed struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	err := a.API.Business(ctx, origin, token, "GET", "/api/files/download", url.Values{"key": {key}}, nil, nil, &signed)
	if err != nil {
		return "", fmt.Errorf("%w: verify uploaded file", api.ErrOutcomeUnknown)
	}
	target, err := signedURL(signed.Data.URL)
	if err != nil {
		return "", api.ErrOutcomeUnknown
	}
	probe, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return "", api.ErrOutcomeUnknown
	}
	probe.Header.Set("Range", "bytes=0-0")
	check, err := fileHTTP(a.API).Do(probe)
	if err != nil {
		return "", api.ErrOutcomeUnknown
	}
	check.Body.Close()
	if check.StatusCode != http.StatusPartialContent && check.StatusCode != http.StatusOK {
		return "", api.ErrOutcomeUnknown
	}
	return target, nil
}

func signedURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", api.ErrInvalidResponse
	}
	return raw, nil
}
func (a App) signedPUT(ctx context.Context, target string, headers map[string]string, f *os.File, size int64) (string, error) {
	target, err := signedURL(target)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", target, io.LimitReader(f, size))
	if err != nil {
		return "", api.ErrInvalidRequest
	}
	req.ContentLength = size
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := fileHTTP(a.API).Do(req)
	if err != nil {
		return "", api.ErrOutcomeUnknown
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", &api.BusinessError{Status: res.StatusCode, Code: "S3_UPLOAD_REJECTED"}
	}
	return res.Header.Get("ETag"), nil
}
func (a App) uploadDirect(ctx context.Context, origin string, token []byte, p filePlan) (any, error) {
	contentType := mime.TypeByExtension(filepath.Ext(p.Name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	var plan struct {
		Mode        string            `json:"mode"`
		S3Key       string            `json:"s3Key"`
		FileName    string            `json:"fileName"`
		URL         string            `json:"url"`
		UploadID    string            `json:"uploadId"`
		UploadToken string            `json:"uploadToken"`
		Headers     map[string]string `json:"headers"`
		PartSize    int64             `json:"partSize"`
		PartCount   int               `json:"partCount"`
	}
	err := a.API.Business(ctx, origin, token, "POST", "/api/files/direct-upload/plan", nil, map[string]any{"fileName": p.Name, "contentType": contentType, "fileSize": p.Size}, nil, &plan)
	if err != nil {
		return nil, err
	}
	if (plan.Mode != "single" && plan.Mode != "multipart") || plan.S3Key == "" || plan.FileName == "" || !strings.HasPrefix(plan.S3Key, "uploads/") {
		return nil, api.ErrInvalidResponse
	}
	f, err := os.Open(p.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if plan.Mode == "single" {
		if plan.URL == "" {
			return nil, api.ErrInvalidResponse
		}
		if _, err = a.signedPUT(ctx, plan.URL, plan.Headers, f, p.Size); err != nil {
			return nil, err
		}
	} else {
		if plan.UploadID == "" || plan.UploadToken == "" || plan.PartSize < 5<<20 || plan.PartCount < 1 || plan.PartCount > 10000 || int64(plan.PartCount-1)*plan.PartSize >= p.Size || int64(plan.PartCount)*plan.PartSize < p.Size {
			return nil, api.ErrInvalidResponse
		}
		parts := make([]map[string]any, 0, plan.PartCount)
		for i := 1; i <= plan.PartCount; i++ {
			var signed struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			}
			err = a.API.Business(ctx, origin, token, "POST", "/api/files/direct-upload/part-url", nil, map[string]any{"s3Key": plan.S3Key, "uploadId": plan.UploadID, "uploadToken": plan.UploadToken, "partNumber": i}, nil, &signed)
			if err != nil {
				return nil, err
			}
			size := plan.PartSize
			if left := p.Size - int64(i-1)*plan.PartSize; left < size {
				size = left
			}
			etag, e := a.signedPUT(ctx, signed.URL, signed.Headers, f, size)
			if e != nil {
				return nil, e
			}
			if etag == "" {
				return nil, api.ErrInvalidResponse
			}
			parts = append(parts, map[string]any{"partNumber": i, "etag": etag})
		}
		var completed struct {
			S3Key     string `json:"s3Key"`
			Completed bool   `json:"completed"`
		}
		err = a.API.Business(ctx, origin, token, "POST", "/api/files/direct-upload/complete", nil, map[string]any{"s3Key": plan.S3Key, "uploadId": plan.UploadID, "uploadToken": plan.UploadToken, "parts": parts}, nil, &completed)
		if err != nil || !completed.Completed || completed.S3Key != plan.S3Key {
			return nil, api.ErrOutcomeUnknown
		}
	}
	downloadURL, err := a.verifyObject(ctx, origin, token, plan.S3Key)
	if err != nil {
		return nil, err
	}
	return map[string]any{"submitted": true, "verified": true, "mode": plan.Mode, "s3Key": plan.S3Key, "downloadUrl": downloadURL, "fileName": plan.FileName, "fileSize": p.Size}, nil
}

func (a App) downloadFile(ctx context.Context, origin string, token []byte, key, out string) (any, error) {
	if key == "" || out == "" {
		return nil, errArgument
	}
	if _, err := os.Lstat(out); err == nil {
		return nil, errFileExists
	}
	var signed struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := a.API.Business(ctx, origin, token, "GET", "/api/files/download", url.Values{"key": {key}}, nil, nil, &signed); err != nil {
		return nil, err
	}
	target, err := signedURL(signed.Data.URL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return nil, api.ErrInvalidRequest
	}
	res, err := fileHTTP(a.API).Do(req)
	if err != nil {
		return nil, api.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, &api.BusinessError{Status: res.StatusCode, Code: "DOWNLOAD_FAILED"}
	}
	dir := filepath.Dir(out)
	temp, err := os.CreateTemp(dir, ".sa2-download-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(temp.Name())
	if err = temp.Chmod(0600); err != nil {
		temp.Close()
		return nil, err
	}
	n, err := io.Copy(temp, res.Body)
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err = os.Link(temp.Name(), out); err != nil {
		return nil, err
	}
	return map[string]any{"s3Key": key, "out": out, "bytes": n, "verified": true}, nil
}

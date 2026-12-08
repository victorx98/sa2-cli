package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const filesHelp = `sa2 files upload --file PATH [--folder FOLDER] --out PLAN
sa2 files upload --plan PLAN --confirm
sa2 files direct-upload --file PATH --out PLAN
sa2 files direct-upload --plan PLAN --confirm
sa2 files download --key S3_KEY --out PATH

Upload first writes a private preview plan. Confirm the same plan to submit and verify.
Both upload commands store only an S3 object. Direct upload switches to multipart above 200 MiB.
`

var errDirectUploadRoute = &api.BusinessError{Status: 404, Code: "DIRECT_UPLOAD_API_NOT_DEPLOYED"}
var errFileExists = clierr.New("FILE_EXISTS", "Choose a new --out path; downloads never overwrite files.", 2)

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
		return o, clierr.Argument
	}
	if f.Parse(args[1:]) != nil || f.NArg() != 0 {
		return o, clierr.Argument
	}
	if o.action == "download" {
		if o.key == "" || o.out == "" || o.confirm {
			return o, clierr.Argument
		}
		return o, nil
	}
	preview := o.file != "" && o.out != "" && o.plan == "" && !o.confirm
	submit := o.plan != "" && o.confirm && o.file == "" && o.out == "" && (o.action != "upload" || o.folder == "uploads")
	if !preview && !submit {
		return o, clierr.Argument
	}
	if preview && o.action == "upload" && (strings.TrimSpace(o.folder) == "" || strings.Contains(o.folder, "..") || strings.ContainsAny(o.folder, "\\?&#")) {
		return o, clierr.Argument
	}
	return o, nil
}

func inspectFile(path string) (filePlan, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filePlan{}, clierr.Argument
	}
	f, err := os.Open(absolute)
	if err != nil {
		return filePlan{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return filePlan{}, clierr.Argument
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return filePlan{}, err
	}
	return filePlan{Path: absolute, Name: filepath.Base(absolute), Size: st.Size(), SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func (a client) runFiles(ctx context.Context, origin, actor string, token []byte, o fileOptions, decision app.Decision) (any, error) {
	if o.action == "download" {
		return a.downloadFile(ctx, origin, token, o.key, o.out)
	}
	kind := "files." + o.action
	if !decision {
		p, err := inspectFile(o.file)
		if err != nil {
			return nil, err
		}
		p.Folder = o.folder
		if _, err = app.PreviewPlan(o.out, kind, origin, actor, 15*time.Minute, p); err != nil {
			return nil, err
		}
		return map[string]any{"submitted": false, "plan": o.out, "mode": o.action, "fileName": p.Name, "fileSize": p.Size, "sha256": p.SHA256, "folder": p.Folder}, nil
	}
	return app.ExecutePlan(o.plan, kind, origin, actor,
		func(p filePlan) error {
			current, err := inspectFile(p.Path)
			if err != nil {
				return err
			}
			if current.Size != p.Size || current.SHA256 != p.SHA256 || current.Name != p.Name {
				return app.ErrStalePlan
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

func (a client) uploadOrdinary(ctx context.Context, origin string, token []byte, p filePlan) (any, error) {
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
	res, err := a.API.TransferHTTP().Do(req)
	if err != nil {
		return nil, api.ErrOutcomeUnknown
	}
	var result struct {
		Data struct {
			S3Key    string `json:"s3Key"`
			FileName string `json:"fileName"`
		} `json:"data"`
	}
	if err = api.DecodeUpload(res, &result); err != nil {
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

func (a client) verifyObject(ctx context.Context, origin string, token []byte, key string) (string, error) {
	// The signed GET checks actual S3 content after transfer.
	var signed struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	err := a.API.Call(ctx, origin, token, api.Call{Method: "GET", Path: "/api/files/download", Query: url.Values{"key": {key}}}, &signed)
	if err != nil {
		return "", fmt.Errorf("%w: verify uploaded file", api.ErrOutcomeUnknown)
	}
	target, err := api.SignedURL(signed.Data.URL)
	if err != nil {
		return "", api.ErrOutcomeUnknown
	}
	probe, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return "", api.ErrOutcomeUnknown
	}
	probe.Header.Set("Range", "bytes=0-0")
	check, err := a.API.TransferHTTP().Do(probe)
	if err != nil {
		return "", api.ErrOutcomeUnknown
	}
	check.Body.Close()
	if check.StatusCode != http.StatusPartialContent && check.StatusCode != http.StatusOK {
		return "", api.ErrOutcomeUnknown
	}
	return target, nil
}

func (a client) uploadDirect(ctx context.Context, origin string, token []byte, p filePlan) (any, error) {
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
	// This prepares upload credentials. The file is committed by the later PUT or complete call.
	err := a.API.Call(ctx, origin, token, api.Call{Method: "POST", Path: "/api/files/direct-upload/plan", Body: map[string]any{"fileName": p.Name, "contentType": contentType, "fileSize": p.Size}, MissingRoute: errDirectUploadRoute, Safety: api.SafeWrite}, &plan)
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
		if _, err = a.API.SignedPUT(ctx, plan.URL, plan.Headers, f, p.Size); err != nil {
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
			// Issuing a part URL does not upload the part.
			err = a.API.Call(ctx, origin, token, api.Call{Method: "POST", Path: "/api/files/direct-upload/part-url", Body: map[string]any{"s3Key": plan.S3Key, "uploadId": plan.UploadID, "uploadToken": plan.UploadToken, "partNumber": i}, MissingRoute: errDirectUploadRoute, Safety: api.SafeWrite}, &signed)
			if err != nil {
				return nil, err
			}
			size := plan.PartSize
			if left := p.Size - int64(i-1)*plan.PartSize; left < size {
				size = left
			}
			etag, e := a.API.SignedPUT(ctx, signed.URL, signed.Headers, f, size)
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
		err = a.API.Call(ctx, origin, token, api.Call{Method: "POST", Path: "/api/files/direct-upload/complete", Body: map[string]any{"s3Key": plan.S3Key, "uploadId": plan.UploadID, "uploadToken": plan.UploadToken, "parts": parts}, MissingRoute: errDirectUploadRoute}, &completed)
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

func (a client) downloadFile(ctx context.Context, origin string, token []byte, key, out string) (any, error) {
	if key == "" || out == "" {
		return nil, clierr.Argument
	}
	if _, err := os.Lstat(out); err == nil {
		return nil, errFileExists
	}
	var signed struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := a.API.Call(ctx, origin, token, api.Call{Method: "GET", Path: "/api/files/download", Query: url.Values{"key": {key}}}, &signed); err != nil {
		return nil, err
	}
	target, err := api.SignedURL(signed.Data.URL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return nil, api.ErrInvalidRequest
	}
	res, err := a.API.TransferHTTP().Do(req)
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

package gap

import (
	"bufio"
	"bytes"
	"context"
	"errors"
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

var fileExists = clierr.New("FILE_EXISTS", "Choose a new --out path. Downloads never overwrite files.", 2)
var downloadFailed = clierr.New("DOWNLOAD_FAILED", "The GAP file could not be downloaded.", 1)
var downloadSaveFailed = clierr.New("DOWNLOAD_SAVE_FAILED", "Could not save the GAP file to the requested path.", 1)

func destinationAvailable(out string) error {
	if _, err := os.Lstat(out); err == nil {
		return fileExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return downloadSaveFailed
	}
	return nil
}

func (c client) sourceUpload(ctx context.Context, o options, current object, decision app.Decision) (any, error) {
	ext := strings.ToLower(filepath.Ext(o.file))
	if ext != ".pdf" && ext != ".docx" {
		return nil, clierr.New("INVALID_ARGUMENT", "Choose a PDF or DOCX source report.", 2)
	}
	info, err := os.Stat(o.file)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, clierr.New("INVALID_ARGUMENT", "Choose a readable, nonempty source report file.", 2)
	}
	preview := o.preview(current, nil)
	preview["fileName"], preview["fileSize"] = info.Name(), info.Size()
	preview["effect"] = "Attach this source report and replace any existing attachment."
	return decision.Apply(preview, func() (any, error) {
		file, err := os.Open(o.file)
		if err != nil {
			return nil, clierr.New("INVALID_ARGUMENT", "Could not open the source report file.", 2)
		}
		defer file.Close()
		var framing bytes.Buffer
		form := multipart.NewWriter(&framing)
		if _, err = form.CreateFormFile("file", info.Name()); err != nil {
			return nil, err
		}
		headerSize := framing.Len()
		if err = form.Close(); err != nil {
			return nil, err
		}
		call := o.call(nil)
		call.RawBody = io.MultiReader(bytes.NewReader(framing.Bytes()[:headerSize]), file, bytes.NewReader(framing.Bytes()[headerSize:]))
		call.Headers["Content-Type"] = form.FormDataContentType()
		var result object
		if err := c.call(ctx, call, &result, 60*time.Second); err != nil {
			return nil, err
		}
		if result.text("id") == "" || result.text("fileName") == "" {
			return nil, api.ErrOutcomeUnknown
		}
		return result, nil
	})
}

func (c client) download(ctx context.Context, o options) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	transfer := c.API.TransferHTTP()
	var size int64
	if o.name == "reports download" {
		a := api.Client{HTTP: transfer}
		call := o.call(nil)
		call.Query = url.Values{"heightPt": {"841.89"}}
		call.Headers = map[string]string{"Accept": "application/pdf"}
		call.MissingRoute = missingRoute
		err := a.Stream(ctx, c.Origin, c.Token, call, func(response *http.Response) error {
			contentType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
			if response.StatusCode != http.StatusOK || contentType != "application/pdf" {
				return api.ErrInvalidResponse
			}
			body := bufio.NewReader(response.Body)
			signature, err := body.Peek(5)
			if err != nil || string(signature) != "%PDF-" {
				return api.ErrInvalidResponse
			}
			size, err = saveDownload(o.out, body, response.ContentLength)
			return err
		})
		if errors.Is(err, context.DeadlineExceeded) {
			err = downloadFailed
		}
		if err != nil {
			return nil, err
		}
	} else {
		var signed struct {
			URL string `json:"url"`
		}
		if err := c.call(ctx, o.call(nil), &signed, 0); err != nil {
			return nil, err
		}
		target, err := api.SignedURL(signed.URL)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, api.ErrInvalidResponse
		}
		response, err := transfer.Do(req)
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, context.Canceled
			}
			return nil, downloadFailed
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, downloadFailed
		}
		size, err = saveDownload(o.out, response.Body, response.ContentLength)
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{"recordId": o.recordID, "out": o.out, "bytes": size}, nil
}

func saveDownload(out string, body io.Reader, contentLength int64) (int64, error) {
	tmp, err := os.CreateTemp(filepath.Dir(out), ".sa2-gap-*")
	if err != nil {
		return 0, downloadSaveFailed
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size, err := io.Copy(tmp, body)
	if errors.Is(err, context.Canceled) {
		return 0, context.Canceled
	}
	if err != nil || size == 0 || contentLength > 0 && size != contentLength {
		return 0, downloadFailed
	}
	if err := tmp.Sync(); err != nil {
		return 0, downloadSaveFailed
	}
	if err := tmp.Close(); err != nil {
		return 0, downloadSaveFailed
	}
	if err := os.Link(tmp.Name(), out); err != nil {
		if errors.Is(err, os.ErrExist) {
			return 0, fileExists
		}
		return 0, downloadSaveFailed
	}
	return size, nil
}

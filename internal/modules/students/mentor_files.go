package students

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

func mentorFile(ctx context.Context, e app.Env, o mentorAdminOptions, d app.Decision) (any, error) {
	if o.action == "guide-upload" {
		info, err := os.Stat(o.file)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > 200<<20 {
			return nil, clierr.Argument
		}
		if !d {
			return map[string]any{"submitted": false, "file": o.file, "size": info.Size(), "path": "/api/mentor-onboarding/guide-files/upload"}, nil
		}
		f, err := os.Open(o.file)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		reader, writer := io.Pipe()
		form := multipart.NewWriter(writer)
		go func() {
			defer writer.Close()
			defer form.Close()
			if err := form.WriteField("fileCategory", "other"); err != nil {
				writer.CloseWithError(err)
				return
			}
			part, err := form.CreateFormFile("file", filepath.Base(o.file))
			if err != nil {
				writer.CloseWithError(err)
				return
			}
			_, err = io.Copy(part, f)
			if err != nil {
				writer.CloseWithError(err)
			}
		}()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Origin+"/api/mentor-onboarding/guide-files/upload", reader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+string(e.Token))
		req.Header.Set("X-SA2-Origin", e.Origin)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Accept", "application/json")
		res, err := e.API.HTTP.Do(req)
		if err != nil {
			return nil, api.ErrOutcomeUnknown
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return nil, clierr.New("UPLOAD_FAILED", res.Status, 1)
		}
		var v any
		if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&v); err != nil {
			return nil, api.ErrOutcomeUnknown
		}
		return map[string]any{"submitted": true, "result": v}, nil
	}
	path := "/api/mentor-onboarding/guide-files/" + o.fileID + "/preview"
	if o.action == "invite-file" {
		path = "/api/mentor-onboarding/invites/" + o.inviteID + "/files/" + o.fileID + "/preview"
	}
	if strings.ContainsAny(o.out, "\x00") {
		return nil, clierr.Argument
	}
	if _, err := os.Stat(o.out); err == nil {
		return nil, clierr.New("FILE_EXISTS", "Choose a new output path", 2)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.Origin+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+string(e.Token))
	req.Header.Set("X-SA2-Origin", e.Origin)
	res, err := e.API.HTTP.Do(req)
	if err != nil {
		return nil, api.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, clierr.New("PREVIEW_FAILED", res.Status, 1)
	}
	dir := filepath.Dir(o.out)
	temp, err := os.CreateTemp(dir, ".sa2-mentor-preview-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	n, err := io.Copy(temp, io.LimitReader(res.Body, 200<<20+1))
	if err != nil || n > 200<<20 {
		return nil, api.ErrInvalidResponse
	}
	if err = temp.Close(); err != nil {
		return nil, err
	}
	if err = os.Link(temp.Name(), o.out); err != nil {
		return nil, err
	}
	return map[string]any{"path": o.out, "size": n}, nil
}

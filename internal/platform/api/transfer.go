package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
)

func (c Client) TransferHTTP() *http.Client {
	h := *c.HTTP
	h.Timeout = 0
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &h
}

func DecodeUpload(res *http.Response, dst any) error {
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		return ErrInvalidResponse
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return ErrRejected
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
			if safeCode.MatchString(candidate) {
				code = candidate
				break
			}
		}
		return &BusinessError{Status: res.StatusCode, Code: code}
	}
	if json.Unmarshal(raw, dst) != nil {
		return ErrInvalidResponse
	}
	return nil
}

func SignedURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", ErrInvalidResponse
	}
	return raw, nil
}
func (c Client) SignedPUT(ctx context.Context, target string, headers map[string]string, f *os.File, size int64) (string, error) {
	target, err := SignedURL(target)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", target, io.LimitReader(f, size))
	if err != nil {
		return "", ErrInvalidRequest
	}
	req.ContentLength = size
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.TransferHTTP().Do(req)
	if err != nil {
		return "", ErrOutcomeUnknown
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", &BusinessError{Status: res.StatusCode, Code: "S3_UPLOAD_REJECTED"}
	}
	return res.Header.Get("ETag"), nil
}

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type BusinessError struct {
	Status  int
	Code    string
	Message string
}

func (e *BusinessError) Error() string { return e.Code }

var safeCode = regexp.MustCompile("^[A-Z][A-Z0-9_]{0,79}$")
var ErrOutcomeUnknown = errors.New("submission outcome unknown")

type Safety uint8

const (
	ByMethod Safety = iota
	ReadOnly
	SafeWrite
	UnsafeWrite
)

// Call describes a single authenticated request. Mutations default to an uncertain outcome on transport failure.
type Call struct {
	Method, Path string
	Query        url.Values
	Body         any
	Headers      map[string]string
	Safety       Safety
	MissingRoute error
	Classify     func(status int, message string) error
}

func (c Client) Call(ctx context.Context, origin string, access []byte, call Call, output any) error {
	method, path := call.Method, call.Path
	if len(access) == 0 {
		return ErrInvalidResponse
	}
	if !strings.HasPrefix(path, "/api/") || strings.ContainsAny(path, "?#\\") {
		return ErrInvalidRequest
	}
	var body io.Reader
	if call.Body != nil {
		raw, err := json.Marshal(call.Body)
		if err != nil {
			return ErrInvalidRequest
		}
		body = bytes.NewReader(raw)
	}
	target := origin + path
	if len(call.Query) > 0 {
		target += "?" + call.Query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return ErrInvalidRequest
	}
	req.Header.Set("Authorization", "Bearer "+string(access))
	req.Header.Set("X-SA2-Origin", origin)
	req.Header.Set("Accept", "application/json")
	if call.Body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range call.Headers {
		req.Header.Set(k, v)
	}
	uncertainWrite := call.Safety == UnsafeWrite || call.Safety == ByMethod && method != http.MethodGet
	// Go may transparently replay requests carrying an idempotency key on a stale connection.
	if uncertainWrite {
		req.GetBody = nil
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		if uncertainWrite {
			return ErrOutcomeUnknown
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrUnavailable
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize+1))
	defer clear(raw)
	if err != nil || len(raw) > maxResponseSize {
		if uncertainWrite {
			return ErrOutcomeUnknown
		}
		return ErrInvalidResponse
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		if res.StatusCode == 401 {
			return ErrRejected
		}
		if uncertainWrite && (res.StatusCode >= 500 || res.StatusCode == 408) {
			return ErrOutcomeUnknown
		}
		var detail struct {
			Code      string          `json:"code"`
			ErrorCode string          `json:"errorCode"`
			Message   json.RawMessage `json:"message"`
			Error     json.RawMessage `json:"error"`
		}
		_ = json.Unmarshal(raw, &detail)
		message := serverMessage(detail.Message)
		if message == "" {
			var nested struct {
				Message json.RawMessage `json:"message"`
			}
			_ = json.Unmarshal(detail.Error, &nested)
			message = serverMessage(nested.Message)
		}
		if call.Classify != nil {
			if err := call.Classify(res.StatusCode, message); err != nil {
				return err
			}
		}
		if call.MissingRoute != nil && res.StatusCode == http.StatusNotFound && (message == "Cannot "+method+" "+path || message == "Cannot "+method+" "+req.URL.RequestURI()) {
			return call.MissingRoute
		}
		code := detail.Code
		if !safeCode.MatchString(code) {
			code = detail.ErrorCode
		}
		if !safeCode.MatchString(code) {
			code = message
		}
		if !safeCode.MatchString(code) {
			var nested struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(detail.Error, &nested)
			code = nested.Code
		}
		if !safeCode.MatchString(code) {
			switch res.StatusCode {
			case 403:
				code = "FORBIDDEN"
			case 404:
				code = "NOT_FOUND"
			case 409:
				code = "CONFLICT"
			case 410:
				code = "PLAN_EXPIRED"
			case 412:
				code = "STALE_SESSION"
			default:
				code = "API_ERROR"
			}
		}
		return &BusinessError{Status: res.StatusCode, Code: code, Message: message}
	}
	if output == nil {
		return nil
	}
	if err = json.Unmarshal(raw, output); err != nil {
		if uncertainWrite {
			return ErrOutcomeUnknown
		}
		return ErrInvalidResponse
	}
	return nil
}

func serverMessage(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		var values []string
		if json.Unmarshal(raw, &values) != nil {
			return ""
		}
		value = strings.Join(values, "; ")
	}
	value = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, strings.TrimSpace(value))
	runes := []rune(value)
	if len(runes) > 500 {
		value = string(runes[:500])
	}
	return value
}

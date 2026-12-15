package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"time"
)

var (
	ErrRejected        = errors.New("authentication rejected")
	ErrInvalidRequest  = errors.New("invalid request")
	ErrUnavailable     = errors.New("API unavailable")
	ErrInvalidResponse = errors.New("invalid authentication response")
	ErrExchangeNotSent = errors.New("authentication request could not connect")
)

const maxResponseSize = 1 << 20

var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

type ExchangeError struct {
	Cause     error
	Status    int
	RequestID string
}

func (e *ExchangeError) Error() string { return e.Cause.Error() }
func (e *ExchangeError) Unwrap() error { return e.Cause }

type Identity struct {
	ID    string   `json:"id"`
	Email *string  `json:"email"`
	Roles []string `json:"roles"`
}

type Result struct {
	AccessToken  []byte `json:"-"`
	ExpiresAt    time.Time
	Identity     Identity
	RefreshToken []byte
}

type Client struct {
	HTTP       *http.Client
	BeforeCall func(method, path string) error
}

func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout: 5 * time.Second,
			DisableKeepAlives:   true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Exchange exchanges credentials once and decodes the SA2 session response.
func (c Client) Exchange(ctx context.Context, url string, input any) (Result, error) {
	res, err := c.post(ctx, url, input)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()

	var cause error
	switch res.StatusCode {
	case http.StatusOK:
		result, err := decodeSession(res.Body)
		if err == nil {
			return result, nil
		}
		cause = err
	case http.StatusBadRequest:
		cause = ErrInvalidRequest
	case http.StatusUnauthorized, http.StatusForbidden:
		cause = ErrRejected
	default:
		cause = ErrUnavailable
	}
	requestID := res.Header.Get("X-Request-ID")
	if !safeRequestID.MatchString(requestID) {
		requestID = ""
	}
	return Result{}, &ExchangeError{Cause: cause, Status: res.StatusCode, RequestID: requestID}
}

func (c Client) post(ctx context.Context, url string, input any) (*http.Response, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, ErrInvalidRequest
	}
	req.GetBody = nil
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	res, err := c.HTTP.Do(req)
	if err != nil {
		var connection *net.OpError
		if errors.As(err, &connection) && connection.Op == "dial" {
			return nil, errors.Join(ErrUnavailable, ErrExchangeNotSent)
		}
		return nil, ErrUnavailable
	}
	return res, nil
}

func decodeSession(body io.Reader) (Result, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxResponseSize+1))
	defer clear(raw)
	if err != nil || len(raw) > maxResponseSize {
		return Result{}, ErrInvalidResponse
	}
	var response struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		ExpiresIn    int64  `json:"expiresIn"`
		User         struct {
			ID    string  `json:"id"`
			Email *string `json:"email"`
			Roles []struct {
				Name string `json:"enName"`
			} `json:"roles"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &response); err != nil || response.RefreshToken == "" || response.User.ID == "" {
		return Result{}, ErrInvalidResponse
	}
	roles := make([]string, 0, len(response.User.Roles))
	for _, role := range response.User.Roles {
		if role.Name != "" {
			roles = append(roles, role.Name)
		}
	}
	var expiresAt time.Time
	if response.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(min(response.ExpiresIn, 3600)) * time.Second)
	}
	return Result{
		Identity:     Identity{ID: response.User.ID, Email: response.User.Email, Roles: roles},
		RefreshToken: []byte(response.RefreshToken),
		AccessToken:  []byte(response.AccessToken),
		ExpiresAt:    expiresAt,
	}, nil
}

package credential

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"time"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

var ErrLoginRequired = errors.New("login required")

const (
	credentialVersion byte = 1
	cacheVersion      byte = 2
	statePending      byte = 0
	stateReady        byte = 1
	stateRejected     byte = 2
	refreshSkew            = 30 * time.Second
)

type cachedCredential struct {
	AccessToken  []byte
	RefreshToken []byte
	Identity     api.Identity
	ExpiresAt    time.Time
}

type Service struct {
	API   api.Client
	Vault session.Vault
	Locks *session.Locker
}

type signInVault interface {
	PrepareSignIn()
	VerifySignIn(context.Context, string) error
}

func (s Service) SignIn(ctx context.Context, origin string, exchange func() (api.Result, error)) (api.Identity, error) {
	key := session.Key(origin)
	unlock, err := s.Locks.Acquire(ctx, key)
	if err != nil {
		return api.Identity{}, err
	}
	defer unlock()

	var store signInVault
	if vault, ok := s.Vault.(signInVault); ok {
		store = vault
		store.PrepareSignIn()
	} else {
		existing, err := s.Vault.Read(ctx, key)
		clear(existing)
		if err != nil && !errors.Is(err, session.ErrNotFound) {
			return api.Identity{}, err
		}
	}

	result, err := exchange()
	if err != nil {
		if ctx.Err() != nil {
			return api.Identity{}, ctx.Err()
		}
		return api.Identity{}, err
	}
	defer clear(result.AccessToken)
	persist := context.WithoutCancel(ctx)
	identity, err := s.save(persist, key, result)
	if err != nil {
		return api.Identity{}, err
	}
	if store != nil {
		if err := store.VerifySignIn(persist, key); err != nil {
			return api.Identity{}, err
		}
	}
	return identity, nil
}

func (s Service) Whoami(ctx context.Context, origin string) (api.Identity, error) {
	result, err := s.Renew(ctx, origin)
	defer clear(result.AccessToken)
	return result.Identity, err
}

func (s Service) Renew(ctx context.Context, origin string) (api.Result, error) {
	key := session.Key(origin)
	unlock, err := s.Locks.Acquire(ctx, key)
	if err != nil {
		return api.Result{}, err
	}
	defer unlock()

	current, err := s.Vault.Read(ctx, key)
	defer clear(current)
	pending := []byte{credentialVersion, statePending}
	rejected := []byte{credentialVersion, stateRejected}
	if errors.Is(err, session.ErrNotFound) || err == nil && bytes.Equal(current, rejected) {
		return api.Result{}, ErrLoginRequired
	}
	if err != nil {
		return api.Result{}, err
	}
	if bytes.Equal(current, pending) {
		return api.Result{}, refreshUncertain(nil)
	}
	if len(current) < 3 || current[1] != stateReady {
		return api.Result{}, session.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return api.Result{}, err
	}
	refreshToken := current[2:]
	switch current[0] {
	case credentialVersion:
	case cacheVersion:
		var cached cachedCredential
		if json.Unmarshal(current[2:], &cached) != nil || len(cached.RefreshToken) == 0 || cached.Identity.ID == "" {
			clear(cached.AccessToken)
			clear(cached.RefreshToken)
			return api.Result{}, session.ErrUnavailable
		}
		defer clear(cached.RefreshToken)
		if len(cached.AccessToken) > 0 && cached.ExpiresAt.After(time.Now().Add(refreshSkew)) {
			return api.Result{AccessToken: cached.AccessToken, Identity: cached.Identity, ExpiresAt: cached.ExpiresAt}, nil
		}
		clear(cached.AccessToken)
		refreshToken = cached.RefreshToken
	default:
		return api.Result{}, session.ErrUnavailable
	}
	if err := s.Vault.Write(ctx, key, pending); err != nil {
		return api.Result{}, err
	}

	// Once pending is committed, an ambiguous result must not restore the used token.
	result, err := s.API.Exchange(ctx, origin+"/api/auth/refresh", struct {
		RefreshToken string `json:"refreshToken"`
	}{string(refreshToken)})
	if errors.Is(err, api.ErrExchangeNotSent) {
		// A dial failure happened before the token reached the server, so it is still safe to retry.
		if writeErr := s.Vault.Write(context.WithoutCancel(ctx), key, current); writeErr != nil {
			return api.Result{}, writeErr
		}
		return api.Result{}, clierr.New("API_UNAVAILABLE", "Could not connect to SA2 to refresh the session. Retry when the connection is available.", 1)
	}
	clear(current)
	if errors.Is(err, api.ErrRejected) {
		if writeErr := s.Vault.Write(context.WithoutCancel(ctx), key, rejected); writeErr != nil {
			return api.Result{}, writeErr
		}
		return api.Result{}, refreshError("LOGIN_REQUIRED", "SA2 rejected the session. Run sa2 login --feishu or sa2 login --email EMAIL.", 3, err)
	}
	if err != nil {
		return api.Result{}, refreshUncertain(err)
	}
	_, err = s.save(context.WithoutCancel(ctx), key, result)
	if err != nil {
		clear(result.AccessToken)
		return api.Result{}, err
	}
	result.RefreshToken = nil
	return result, nil
}

func (s Service) Logout(ctx context.Context, origin string) error {
	key := session.Key(origin)
	unlock, err := s.Locks.Acquire(ctx, key)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.Vault.Delete(ctx, key); err != nil && !errors.Is(err, session.ErrNotFound) {
		return err
	}
	return nil
}

func (s Service) save(ctx context.Context, key string, result api.Result) (api.Identity, error) {
	defer clear(result.RefreshToken)
	if len(result.AccessToken) > 0 && result.ExpiresAt.After(time.Now().Add(refreshSkew)) {
		record, err := json.Marshal(cachedCredential{
			AccessToken: result.AccessToken, RefreshToken: result.RefreshToken,
			Identity: result.Identity, ExpiresAt: result.ExpiresAt,
		})
		if err != nil {
			return api.Identity{}, err
		}
		defer clear(record)
		// Windows Credential Manager limits credential blobs to 2560 bytes.
		if runtime.GOOS != "windows" || len(record)+2 <= 2560 {
			stored := append([]byte{cacheVersion, stateReady}, record...)
			defer clear(stored)
			return result.Identity, s.Vault.Write(ctx, key, stored)
		}
	}
	record := make([]byte, 2+len(result.RefreshToken))
	record[0], record[1] = credentialVersion, stateReady
	copy(record[2:], result.RefreshToken)
	defer clear(record)
	if err := s.Vault.Write(ctx, key, record); err != nil {
		return api.Identity{}, err
	}
	return result.Identity, nil
}

func refreshUncertain(cause error) *clierr.Error {
	message := "The refresh result could not be verified. Run sa2 login --feishu or sa2 login --email EMAIL to start a new session."
	if errors.Is(cause, api.ErrInvalidResponse) {
		message = "SA2 returned an invalid session response. Run sa2 login --feishu or sa2 login --email EMAIL to start a new session."
	}
	return refreshError("SESSION_REFRESH_OUTCOME_UNKNOWN", message, 1, cause)
}

func refreshError(code, message string, exit int, cause error) *clierr.Error {
	problem := clierr.New(code, message, exit)
	var detail *api.ExchangeError
	if errors.As(cause, &detail) {
		problem.HTTPStatus = detail.Status
		problem.RequestID = detail.RequestID
	}
	return problem
}

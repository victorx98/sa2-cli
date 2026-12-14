package credential

import (
	"bytes"
	"context"
	"errors"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

var ErrLoginRequired = errors.New("login required")

const (
	credentialVersion byte = 1
	statePending      byte = 0
	stateReady        byte = 1
)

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
	if errors.Is(err, session.ErrNotFound) || err == nil && bytes.Equal(current, pending) {
		return api.Result{}, ErrLoginRequired
	}
	if err != nil {
		return api.Result{}, err
	}
	if len(current) < 3 || current[0] != credentialVersion || current[1] != stateReady {
		return api.Result{}, session.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return api.Result{}, err
	}
	if err := s.Vault.Write(ctx, key, pending); err != nil {
		return api.Result{}, err
	}

	// Once pending is committed, an ambiguous result must not restore the used token.
	result, err := s.API.Exchange(ctx, origin+"/api/auth/refresh", struct {
		RefreshToken string `json:"refreshToken"`
	}{string(current[2:])})
	clear(current)
	if err != nil {
		return api.Result{}, ErrLoginRequired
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
	record := make([]byte, 2+len(result.RefreshToken))
	record[0], record[1] = credentialVersion, stateReady
	copy(record[2:], result.RefreshToken)
	defer clear(record)
	if err := s.Vault.Write(ctx, key, record); err != nil {
		return api.Identity{}, err
	}
	return result.Identity, nil
}

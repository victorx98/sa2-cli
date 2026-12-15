package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

var (
	ErrNotFound    = errors.New("credential not found")
	ErrUnavailable = errors.New("credential store unavailable")
	ErrUnsafeLock  = errors.New("invalid session lock")
	ErrBusy        = errors.New("session busy")
)

const credentialService = "sa2-cli.session.v1"

type Vault interface {
	Read(context.Context, string) ([]byte, error)
	Write(context.Context, string, []byte) error
	Delete(context.Context, string) error
	Close()
}

type userInteractionKey struct{}

type KeychainError struct {
	Operation string
	Status    int
}

func (e *KeychainError) Error() string {
	return fmt.Sprintf("macOS Keychain %s failed (OSStatus %d)", e.Operation, e.Status)
}

func (e *KeychainError) Unwrap() error { return ErrUnavailable }

// WithUserInteraction permits an explicit sign-in to prompt for OS credential access.
func WithUserInteraction(ctx context.Context) context.Context {
	return context.WithValue(ctx, userInteractionKey{}, true)
}

func Key(origin string) string {
	hash := sha256.Sum256([]byte(origin))
	return hex.EncodeToString(hash[:])
}

func Open(ctx context.Context) (Vault, *Locker, error) {
	dir, err := stateDirectory()
	if err != nil {
		return nil, nil, ErrUnsafeLock
	}
	vault, err := openNative(ctx)
	if err != nil {
		return nil, nil, err
	}
	return vault, NewLocker(dir), nil
}

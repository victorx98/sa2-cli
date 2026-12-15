package session

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestMacOSSignInCreatesOwnEntryWithoutReplacingLegacy(t *testing.T) {
	if os.Getenv("SA2_TEST_NATIVE_VAULT") != "1" {
		t.Skip("requires a provisioned test credential store")
	}
	ctx := t.Context()
	key := Key(t.TempDir())
	store, err := openNative(ctx)
	if err != nil {
		t.Fatal(err)
	}
	vault := store.(*darwinVault)
	defer vault.Close()
	defer vault.remove(credentialService, key)
	defer vault.remove(vault.localService, key)
	if err := vault.write(credentialService, key, []byte("legacy")); err != nil {
		t.Fatal(err)
	}
	if value, err := vault.Read(ctx, key); err != nil || !bytes.Equal(value, []byte("legacy")) {
		t.Fatalf("legacy session should still be readable: %v", err)
	}
	vault.PrepareSignIn()
	if err := vault.Write(ctx, key, []byte("current")); err != nil {
		t.Fatal(err)
	}
	if err := vault.VerifySignIn(ctx, key); err != nil {
		t.Fatal(err)
	}
	second, err := openNative(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if value, err := second.Read(ctx, key); err != nil || !bytes.Equal(value, []byte("current")) {
		t.Fatalf("a separate invocation should read the new session: %v", err)
	}
	if value, err := vault.read(credentialService, key); err != nil || !bytes.Equal(value, []byte("legacy")) {
		t.Fatalf("explicit sign-in should preserve the legacy entry: %v", err)
	}
	if err := second.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Read(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sign-out should not fall back to the legacy session: %v", err)
	}
}

package session

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework CoreFoundation -framework Security
#include <Security/Security.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>

static OSStatus open_keychain(SecKeychainRef *keychain, bool interactive) {
	OSStatus status = SecKeychainSetUserInteractionAllowed(interactive);
	if (status != errSecSuccess) {
		return status;
	}
	status = SecKeychainCopyDefault(keychain);
	if (status != errSecSuccess) {
		return status;
	}

	SecKeychainStatus flags = 0;
	status = SecKeychainGetStatus(*keychain, &flags);
	if (status == errSecSuccess && !interactive && !(flags & kSecUnlockStateStatus)) {
		status = errSecInteractionNotAllowed;
	}
	if (status != errSecSuccess) {
		CFRelease(*keychain);
		*keychain = NULL;
	}
	return status;
}

static OSStatus read_item(SecKeychainRef keychain, const char *service, const char *account,
		UInt32 *length, void **data) {
	return SecKeychainFindGenericPassword(keychain, (UInt32)strlen(service), service,
		(UInt32)strlen(account), account, length, data, NULL);
}

static OSStatus write_item(SecKeychainRef keychain, const char *service, const char *account,
		UInt32 length, const void *data) {
	SecKeychainItemRef item = NULL;
	OSStatus status = SecKeychainFindGenericPassword(keychain, (UInt32)strlen(service), service,
		(UInt32)strlen(account), account, NULL, NULL, &item);
	if (status == errSecItemNotFound) {
		return SecKeychainAddGenericPassword(keychain, (UInt32)strlen(service), service,
			(UInt32)strlen(account), account, length, data, NULL);
	}
	if (status != errSecSuccess) {
		return status;
	}
	status = SecKeychainItemModifyAttributesAndData(item, NULL, length, data);
	CFRelease(item);
	return status;
}

static OSStatus delete_item(SecKeychainRef keychain, const char *service, const char *account) {
	SecKeychainItemRef item = NULL;
	OSStatus status = SecKeychainFindGenericPassword(keychain, (UInt32)strlen(service), service,
		(UInt32)strlen(account), account, NULL, NULL, &item);
	if (status != errSecSuccess) {
		return status;
	}
	status = SecKeychainItemDelete(item);
	CFRelease(item);
	return status;
}

static OSStatus find_item(SecKeychainRef keychain, const char *service, const char *account) {
	SecKeychainItemRef item = NULL;
	OSStatus status = SecKeychainFindGenericPassword(keychain, (UInt32)strlen(service), service,
		(UInt32)strlen(account), account, NULL, NULL, &item);
	if (item != NULL) CFRelease(item);
	return status;
}

static void close_keychain(SecKeychainRef keychain) {
	CFRelease(keychain);
}
*/
import "C"

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unsafe"
)

const scopedCredentialService = "sa2-cli.session.v2."

var signedOutCredential = []byte{0}

type darwinVault struct {
	keychain     C.SecKeychainRef
	localService string
	legacyKey    string
}

func openNative(ctx context.Context) (Vault, error) {
	service, err := executableCredentialService()
	if err != nil {
		return nil, ErrUnavailable
	}
	var keychain C.SecKeychainRef
	interactive, _ := ctx.Value(userInteractionKey{}).(bool)
	if status := C.open_keychain(&keychain, C.bool(interactive)); status != C.errSecSuccess {
		return nil, &KeychainError{Operation: "open", Status: int(status)}
	}
	return &darwinVault{keychain: keychain, localService: service}, nil
}

// Keep the Keychain entry for each installed executable separate. Ad-hoc code signatures change
// between releases, and an item created by an older executable can deny subsequent access.
func executableCredentialService() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	binary, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer binary.Close()
	digest := sha256.New()
	_, _ = digest.Write([]byte(path + "\x00"))
	if _, err := io.Copy(digest, binary); err != nil {
		return "", err
	}
	return scopedCredentialService + hex.EncodeToString(digest.Sum(nil)), nil
}

func (v *darwinVault) PrepareSignIn() {
	// Explicit sign-in can create its own trusted entry without first reading the old entry.
	v.legacyKey = ""
}

func (v *darwinVault) VerifySignIn(_ context.Context, key string) error {
	if status := C.SecKeychainSetUserInteractionAllowed(0); status != C.errSecSuccess {
		return keychainError("verify", status)
	}
	value, err := v.read(v.localService, key)
	defer clear(value)
	if errors.Is(err, ErrNotFound) || err == nil && bytes.Equal(value, signedOutCredential) {
		return ErrUnavailable
	}
	return err
}

func (v *darwinVault) Read(_ context.Context, key string) ([]byte, error) {
	v.legacyKey = ""
	value, err := v.read(v.localService, key)
	if err == nil && bytes.Equal(value, signedOutCredential) {
		return nil, ErrNotFound
	}
	if !errors.Is(err, ErrNotFound) {
		return value, err
	}
	value, err = v.read(credentialService, key)
	if err == nil {
		v.legacyKey = key
	}
	return value, err
}

func (v *darwinVault) read(name, key string) ([]byte, error) {
	service, account, release := keychainNames(name, key)
	defer release()
	var length C.UInt32
	var data unsafe.Pointer
	status := C.read_item(v.keychain, service, account, &length, &data)
	if err := keychainError("read", status); err != nil {
		return nil, err
	}
	defer C.SecKeychainItemFreeContent(nil, data)
	if length == 0 || length > 1<<20 || data == nil {
		return nil, ErrUnavailable
	}
	defer clear(unsafe.Slice((*byte)(data), int(length)))
	return C.GoBytes(data, C.int(length)), nil
}

func (v *darwinVault) Write(_ context.Context, key string, value []byte) error {
	name := v.localService
	if v.legacyKey == key {
		name = credentialService
	}
	return v.write(name, key, value)
}

func (v *darwinVault) write(name, key string, value []byte) error {
	if len(value) == 0 || len(value) > 1<<20 {
		return ErrUnavailable
	}
	service, account, release := keychainNames(name, key)
	defer release()
	return keychainError("write", C.write_item(v.keychain, service, account, C.UInt32(len(value)), unsafe.Pointer(unsafe.SliceData(value))))
}

func (v *darwinVault) Delete(_ context.Context, key string) error {
	value, err := v.read(v.localService, key)
	clear(value)
	if err == nil {
		service, account, release := keychainNames(credentialService, key)
		defer release()
		if C.find_item(v.keychain, service, account) == C.errSecItemNotFound {
			return v.remove(v.localService, key)
		}
		// Remove the saved token and prevent fallback to a stale or inaccessible legacy session.
		return v.write(v.localService, key, signedOutCredential)
	}
	if !errors.Is(err, ErrNotFound) {
		return err
	}
	return v.remove(credentialService, key)
}

func (v *darwinVault) remove(name, key string) error {
	service, account, release := keychainNames(name, key)
	defer release()
	return keychainError("delete", C.delete_item(v.keychain, service, account))
}

func (v *darwinVault) Close() {
	C.close_keychain(v.keychain)
}

func keychainNames(name, key string) (*C.char, *C.char, func()) {
	service := C.CString(name)
	account := C.CString(key)
	return service, account, func() {
		C.free(unsafe.Pointer(account))
		C.free(unsafe.Pointer(service))
	}
}

func keychainError(operation string, status C.OSStatus) error {
	switch status {
	case C.errSecSuccess:
		return nil
	case C.errSecItemNotFound:
		return ErrNotFound
	default:
		return &KeychainError{Operation: operation, Status: int(status)}
	}
}

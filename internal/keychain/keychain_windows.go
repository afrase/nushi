package keychain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Word is what the user knows the place their passwords are kept as, for
// the words Nushi shows ("the token isn't in the Credential Manager").
const Word = "Credential Manager"

// noKeychain is ErrNoKeychain's text on Windows: a logon session without
// Credential Manager's store (a service's, or one started over the
// network), which keeps no credentials.
const noKeychain = "Windows keeps no credentials for this logon session: start the daemon from your own desktop session, then try again"

// Credential Manager's calls, which golang.org/x/sys/windows doesn't wrap.
var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredWrite  = advapi32.NewProc("CredWriteW")
	procCredRead   = advapi32.NewProc("CredReadW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

// Credential Manager's constants (wincred.h).
const (
	credTypeGeneric          = 1    // CRED_TYPE_GENERIC
	credPersistLocalMachine  = 2    // CRED_PERSIST_LOCAL_MACHINE: kept across logons, never roamed
	credMaxCredentialBlobLen = 2560 // CRED_MAX_CREDENTIAL_BLOB_SIZE
)

// credential is wincred.h's CREDENTIALW, laid out as C lays it out.
type credential struct {
	Flags          uint32
	Type           uint32
	TargetName     *uint16
	Comment        *uint16
	LastWritten    windows.Filetime
	BlobSize       uint32
	Blob           *byte
	Persist        uint32
	AttributeCount uint32
	Attributes     uintptr
	TargetAlias    *uint16
	UserName       *uint16
}

// target is an item's name in Credential Manager: the service and the
// account, as the Mac's item is found by both ("Nushi GitHub:github.com").
func (k Keychain) target(account string) string { return k.Service + ":" + account }

// Set stores secret for account as a generic credential of this machine,
// replacing what was there (CredWriteW replaces in place); label is the
// comment Credential Manager shows. It never prompts.
func (k Keychain) Set(account, label string, secret []byte) error {
	if len(secret) > credMaxCredentialBlobLen {
		return &Error{Call: "CredWriteW", Msg: fmt.Sprintf("a secret of %d bytes is more than Credential Manager keeps (%d)", len(secret), credMaxCredentialBlobLen)}
	}
	target, err := windows.UTF16PtrFromString(k.target(account))
	if err != nil {
		return fmt.Errorf("keychain: %w", err)
	}
	user, err := windows.UTF16PtrFromString(account)
	if err != nil {
		return fmt.Errorf("keychain: %w", err)
	}
	comment, err := windows.UTF16PtrFromString(label)
	if err != nil {
		return fmt.Errorf("keychain: %w", err)
	}
	c := credential{
		Type:       credTypeGeneric,
		TargetName: target,
		Comment:    comment,
		UserName:   user,
		Persist:    credPersistLocalMachine,
		BlobSize:   uint32(len(secret)), //nolint:gosec // at most credMaxCredentialBlobLen, checked above
	}
	if len(secret) > 0 {
		c.Blob = &secret[0]
	}
	if r, _, e := procCredWrite.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 { //nolint:gosec // CredWriteW takes a CREDENTIALW's address
		return k.failed("CredWriteW", e)
	}
	return nil
}

// Get reads account's secret. Credential Manager never asks the user:
// any program of the user's reads their generic credentials, as on Linux,
// so prompt changes nothing.
func (k Keychain) Get(account string, _ bool) ([]byte, error) {
	target, err := windows.UTF16PtrFromString(k.target(account))
	if err != nil {
		return nil, fmt.Errorf("keychain: %w", err)
	}
	var c *credential
	if r, _, e := procCredRead.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&c))); r == 0 { //nolint:gosec // CredReadW takes the name's address and fills in a pointer
		return nil, k.failed("CredReadW", e)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(c))) //nolint:errcheck,gosec // CredFree returns nothing; it takes CredReadW's pointer
	blob := unsafe.Slice(c.Blob, c.BlobSize)            //nolint:gosec // the secret Credential Manager allocated, BlobSize long
	b := make([]byte, len(blob))
	copy(b, blob)
	clear(blob)
	return b, nil
}

// Delete removes account's credential; a missing one is no error. It
// never prompts.
func (k Keychain) Delete(account string) error {
	target, err := windows.UTF16PtrFromString(k.target(account))
	if err != nil {
		return fmt.Errorf("keychain: %w", err)
	}
	if r, _, e := procCredDelete.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0); r == 0 { //nolint:gosec // CredDeleteW takes the name's address
		if err := k.failed("CredDeleteW", e); !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// failed is a call's failure, logged with its error code (never an
// account or a secret).
func (k Keychain) failed(call string, err error) error {
	e := &Error{Call: call, Msg: err.Error()}
	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		e.Status = int(errno)
		e.Msg = strings.TrimSuffix(errno.Error(), ".")
		e.Kind = kind(errno)
	}
	level := slog.LevelWarn
	if errors.Is(e.Kind, ErrNotFound) {
		level = slog.LevelDebug
	}
	slog.Log(context.Background(), level, "keychain call failed", "service", k.Service, "call", call, "status", e.Status, "msg", e.Msg,
		"kind", kindName(e.Kind))
	return e
}

// kind says what a Credential Manager error means here.
func kind(errno syscall.Errno) error {
	switch errno { //nolint:exhaustive // every other error is of no kind
	case windows.ERROR_NOT_FOUND:
		return ErrNotFound
	case windows.ERROR_NO_SUCH_LOGON_SESSION:
		return ErrNoKeychain
	}
	return nil
}

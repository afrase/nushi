// Package keychain keeps secrets where the OS keeps the user's passwords,
// found by a service and an account.
//
// On the Mac they are generic passwords in the user's login keychain,
// made and read by macOS's own /usr/bin/security (security_darwin.go, ADR
// 0172): the secret goes to it on stdin and comes back on stdout, never on
// a command line or in a file. macOS gives an item to the program that
// made it, so no update of Nushi needs the user's OK, and any program of
// the user's can read it the same way. The Security framework
// (keychain_darwin.go, cgo) only finds and deletes them, and reads the
// ones earlier builds of Nushi made, to move them.
//
// On Linux (keychain_linux.go) they are items of the freedesktop Secret
// Service's default collection (gnome-keyring, KeePassXC), reached over the
// user's D-Bus session bus through godbus in pure Go, with the attributes
// service and account. The Secret Service has no access list per program:
// any program of the user's can read an unlocked item. No Secret Service is
// ErrNoKeyring, never a file in its place.
//
// On Windows (keychain_windows.go) they are Credential Manager's generic
// credentials, named "<service>:<account>" and kept on this machine (never
// roamed), through advapi32's CredWriteW, CredReadW and CredDeleteW in
// this process's memory (ADR 0162). Like the Secret Service, Credential
// Manager has no access list per program: any program of the user's can
// read them, and it never prompts.
//
// On another OS there is no keychain (keychain_other.go, ADR 0097).
package keychain

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound is a missing item.
	ErrNotFound = errors.New("not in the keychain")
	// ErrNeedsOK is an item macOS gives only once the user says so in its
	// prompt, read without the prompt, or the user said no: one in a locked
	// keychain, or, once, one an earlier build of Nushi made.
	ErrNeedsOK = errors.New("the keychain needs your OK to read it")
	// ErrRestart is such an item with a process that can't ask for the OK:
	// it runs outside the user's login session (started over SSH, or by
	// launchd before login) or, for an earlier build's item, its program
	// was replaced or removed since it started (an install of a new build
	// while it ran). A daemon started again by the app can.
	ErrRestart = errors.New("Nushi's daemon can't reach your keychain until it starts again: restart the daemon")
	// ErrNoKeychain is no login keychain to be found (moved, deleted, or a
	// HOME that isn't the user's); on Linux, a Secret Service with no
	// default collection to keep items in.
	ErrNoKeychain = errors.New(noKeychain)
	// ErrNoKeyring is no Secret Service on the session bus, or no session
	// bus (Linux only).
	ErrNoKeyring = errors.New("No keyring service: install gnome-keyring or KeePassXC's Secret Service")
	// ErrLocked is a save or a removal refused because the keychain stayed
	// locked: on the Mac, where saving never prompts, it was; on Linux the
	// user dismissed the keyring's password prompt, or none could show. A
	// read that meets a locked one is ErrNeedsOK.
	ErrLocked = errors.New("your " + Word + " is locked: unlock it, then try again")
)

// Error is a keychain call's failure: which of the Security framework's
// calls failed, its OSStatus and macOS's words for it (on Linux, the
// Secret Service's method and the D-Bus error's words, with no status),
// and what that means (Kind: one of the errors above, or nil when Nushi can't tell);
// for ErrRestart, Why the daemon can't reach the keychain.
type Error struct {
	Call   string
	Status int
	Msg    string
	Kind   error
	Why    string
}

func (e *Error) Error() string {
	if errors.Is(e.Kind, ErrRestart) && e.Why != "" {
		return "Nushi's daemon can't reach your keychain: " + e.Why + ". Restart the daemon"
	}
	if e.Kind != nil {
		return e.Kind.Error()
	}
	if e.Status == 0 {
		return fmt.Sprintf("keychain: %s (%s)", e.Msg, e.Call)
	}
	return fmt.Sprintf("keychain: %s (%s: %d)", e.Msg, e.Call, e.Status)
}

func (e *Error) Unwrap() error { return e.Kind }

// Keychain is the items of one service.
type Keychain struct {
	Service string
}

// kindName is a kind's name for the log.
func kindName(k error) string {
	for _, n := range []struct {
		err  error
		name string
	}{{ErrNotFound, "not found"}, {ErrNeedsOK, "needs ok"}, {ErrRestart, "restart"}, {ErrNoKeychain, "no keychain"}, {ErrNoKeyring, "no keyring"}, {ErrLocked, "locked"}} {
		if errors.Is(k, n.err) {
			return n.name
		}
	}
	return "other"
}

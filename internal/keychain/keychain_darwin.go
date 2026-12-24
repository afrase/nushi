package keychain

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <Security/Security.h>
#include <Security/AuthSession.h>

#pragma clang diagnostic ignored "-Wdeprecated-declarations"

static CFStringRef str(const char *s) {
	return CFStringCreateWithCString(NULL, s, kCFStringEncodingUTF8);
}

static CFMutableDictionaryRef query(const char *service, const char *account) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFStringRef s = str(service), a = str(account);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, s);
	CFDictionarySetValue(q, kSecAttrAccount, a);
	CFRelease(s);
	CFRelease(a);
	return q;
}

// The file-based login keychain ignores kSecUseAuthenticationUIFail: only
// this process-wide switch keeps its prompt away (the Go side serializes
// calls). With it off, what would prompt fails errSecInteractionNotAllowed.
static void prompts(int on) { SecKeychainSetUserInteractionAllowed(on ? true : false); }

// kc_delete goes through the older keychain calls, as `security
// delete-generic-password` does: SecItemDelete refuses an item another
// program made, the security tool or an earlier build of Nushi
// (errSecInvalidOwnerEdit); finding the item without its data and
// deleting it doesn't.
static OSStatus kc_delete(const char *service, const char *account, int *call) {
	SecKeychainItemRef item = NULL;
	prompts(0);
	*call = 1;
	OSStatus st = SecKeychainFindGenericPassword(NULL, (UInt32)strlen(service), service, (UInt32)strlen(account), account, NULL, NULL, &item);
	if (st == errSecSuccess) {
		*call = 2;
		st = SecKeychainItemDelete(item);
		CFRelease(item);
	}
	prompts(1);
	return st;
}

// kc_find finds an item without its secret, which asks nothing: the path
// (n bytes of it) of the keychain it is in and whether that is locked;
// for a missing item, those of the default keychain, where it would go.
static OSStatus kc_find(const char *service, const char *account, char *path, UInt32 *n, int *locked, int *call) {
	SecKeychainItemRef item = NULL;
	SecKeychainRef k = NULL;
	SecKeychainStatus bits = 0;
	prompts(0);
	*call = 1;
	OSStatus found = SecKeychainFindGenericPassword(NULL, (UInt32)strlen(service), service, (UInt32)strlen(account), account, NULL, NULL, &item);
	OSStatus st = found;
	if (found == errSecSuccess) {
		*call = 4;
		st = SecKeychainItemCopyKeychain(item, &k);
		CFRelease(item);
	} else if (found == errSecItemNotFound) {
		*call = 3;
		st = SecKeychainCopyDefault(&k);
	}
	if (st == errSecSuccess) {
		*call = 5;
		st = SecKeychainGetStatus(k, &bits);
		*locked = (bits & kSecUnlockStateStatus) == 0;
	}
	if (st == errSecSuccess) {
		*call = 6;
		st = SecKeychainGetPath(k, n, path);
	}
	if (k) CFRelease(k);
	prompts(1);
	if (st != errSecSuccess) return st;
	*call = 1;
	return found;
}

// kc_get copies the secret into a buffer the caller frees, and the item's
// label into label (size bytes; "" when it has none that fits).
static OSStatus kc_get(const char *service, const char *account, int ui, void **out, int *n, char *label, int size) {
	CFMutableDictionaryRef q = query(service, account);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecReturnAttributes, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef res = NULL;
	prompts(ui);
	OSStatus st = SecItemCopyMatching(q, &res);
	prompts(1);
	CFRelease(q);
	if (st != errSecSuccess) return st;
	CFDataRef data = CFDictionaryGetValue((CFDictionaryRef)res, kSecValueData);
	CFStringRef l = CFDictionaryGetValue((CFDictionaryRef)res, kSecAttrLabel);
	if (!l || !CFStringGetCString(l, label, size, kCFStringEncodingUTF8)) label[0] = 0;
	*n = data ? (int)CFDataGetLength(data) : 0;
	*out = malloc(*n > 0 ? *n : 1);
	if (*n > 0) memcpy(*out, CFDataGetBytePtr(data), *n);
	CFRelease(res);
	return st;
}

// kc_gui says this process's security session can show macOS's prompts
// (the user's login session, not SSH's or a launchd job's before login).
static int kc_gui(void) {
	SecuritySessionId id = 0;
	SessionAttributeBits attrs = 0;
	if (SessionGetInfo(callerSecuritySession, &id, &attrs) != errSecSuccess) return 1; // can't tell: assume it can
	return (attrs & sessionHasGraphicAccess) != 0;
}
*/
import "C"

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

// Word is what the user knows the place their passwords are kept as, for
// the words Nushi shows: the Mac's keychain.
const Word = "keychain"

// noKeychain is ErrNoKeychain's text on the Mac.
const noKeychain = "macOS can't find your login keychain: check it in Keychain Access (File › Keychain List), then restart the daemon"

// calls are the Security calls the C side reports by number.
var calls = map[C.int]string{
	1: "SecKeychainFindGenericPassword", 2: "SecKeychainItemDelete", 3: "SecKeychainCopyDefault",
	4: "SecKeychainItemCopyKeychain", 5: "SecKeychainGetStatus", 6: "SecKeychainGetPath",
}

// mu makes each Set, Get and Delete whole, the security tool's runs and
// macOS's prompt included: the prompt switch is the process's, and an old
// item moving while another call saves or deletes its account would bring
// back a token that was replaced or removed.
var mu sync.Mutex

// current is the service of the items the security tool made. An item
// under k.Service itself is an old one, made by a build of Nushi before
// ADR 0172: the names tell them apart with no secret read, and let an old
// item stay until its token is safe in the new one.
func (k Keychain) current() string { return k.Service + " token" }

// Set stores secret for account, replacing what was there; label is what
// Keychain Access shows. It never prompts: a locked keychain is
// ErrLocked. An old item goes once the new one is there.
func (k Keychain) Set(account, label string, secret []byte) error {
	mu.Lock()
	defer mu.Unlock()
	if err := k.save(account, label, secret); err != nil {
		return err
	}
	k.dropOld(account)
	return nil
}

// Get reads account's secret. With prompt, macOS may ask the user first
// (and Get waits for the answer); without, that fails with ErrNeedsOK.
// The user is asked to unlock a locked keychain, and once for an old
// item, which then moves to one no later build needs an OK for.
func (k Keychain) Get(account string, prompt bool) ([]byte, error) {
	mu.Lock()
	defer mu.Unlock()
	at, err := k.find(k.current(), account)
	switch {
	case errors.Is(err, ErrNotFound):
		return k.move(account, prompt)
	case err != nil:
		return nil, err
	case at.locked && (!prompt || noScreen() != ""):
		return nil, k.failed(findCommand, int(C.errSecInteractionNotAllowed), noScreen())
	}
	return k.read(account, at.path, prompt)
}

// Delete removes account's item, and an old one; a missing one is no
// error. It never prompts.
func (k Keychain) Delete(account string) error {
	mu.Lock()
	defer mu.Unlock()
	return errors.Join(k.remove(k.current(), account), k.remove(k.Service, account))
}

// move reads account's old item and saves it as a new one, the old one
// deleted only then. A move that fails leaves it to the next read. A
// process macOS can't ask for the user's OK (ErrRestart) doesn't try:
// what the user allowed would be another program's.
func (k Keychain) move(account string, prompt bool) ([]byte, error) {
	if _, err := k.find(k.Service, account); err != nil {
		return nil, err
	}
	if why := cantAsk(); prompt && why != "" {
		slog.Warn("keychain prompt not tried", "service", k.Service, "why", why)
		return nil, &Error{Call: "SecItemCopyMatching", Kind: ErrRestart, Why: why}
	}
	secret, label, err := k.readOld(account, prompt)
	if err != nil {
		return nil, err
	}
	if err := k.save(account, cmp.Or(label, k.Service), secret); err != nil {
		slog.Warn("keychain item not moved", "service", k.Service, "err", err)
		return secret, nil
	}
	k.dropOld(account)
	slog.Info("keychain item moved", "service", k.Service)
	return secret, nil
}

// dropOld deletes account's old item, if there is one. One that stays is
// logged and never read again: the new item is read first.
func (k Keychain) dropOld(account string) {
	if err := k.remove(k.Service, account); err != nil {
		slog.Warn("old keychain item left", "service", k.Service, "err", err)
	}
}

// place is a keychain: its file, and whether it is locked.
type place struct {
	path   string
	locked bool
}

// find says which keychain account's item of service is in, reading no
// secret and never prompting. With ErrNotFound it is the one a new item
// goes to. It looks for the keychain's file itself: to a process that has
// used it, macOS still says it is there and unlocked once it is gone.
func (k Keychain) find(service, account string) (place, error) {
	s, a := C.CString(service), C.CString(account)
	defer free(s, a)
	var path [C.PATH_MAX]C.char
	n := C.UInt32(len(path))
	var locked, call C.int
	st := C.kc_find(s, a, &path[0], &n, &locked, &call)
	at := place{path: C.GoStringN(&path[0], C.int(n)), locked: locked != 0}
	if st == C.errSecSuccess || st == C.errSecItemNotFound {
		if _, err := os.Stat(at.path); errors.Is(err, fs.ErrNotExist) {
			return place{}, k.failed(calls[call], int(C.errSecNoSuchKeychain), "")
		}
	}
	switch st {
	case C.errSecSuccess:
		return at, nil
	case C.errSecItemNotFound:
		return at, &Error{Call: calls[call], Status: int(st), Kind: ErrNotFound}
	}
	return place{}, k.failed(calls[call], int(st), "")
}

// readOld reads account's old item and its label.
func (k Keychain) readOld(account string, prompt bool) (secret []byte, label string, err error) {
	s, a := C.CString(k.Service), C.CString(account)
	defer free(s, a)
	ui := C.int(0)
	if prompt {
		ui = 1
	}
	var out unsafe.Pointer
	var n C.int
	var l [1024]C.char
	if st := C.kc_get(s, a, ui, &out, &n, &l[0], C.int(len(l))); st != C.errSecSuccess {
		return nil, "", k.failed("SecItemCopyMatching", int(st), cantAsk())
	}
	secret = bytes.Clone(unsafe.Slice((*byte)(out), int(n)))
	clear(unsafe.Slice((*byte)(out), int(n)))
	C.free(out)
	return secret, C.GoString(&l[0]), nil
}

// remove deletes account's item of service, by the security tool's or an
// earlier build's hand; a missing one is no error.
func (k Keychain) remove(service, account string) error {
	s, a := C.CString(service), C.CString(account)
	defer free(s, a)
	var call C.int
	if st := C.kc_delete(s, a, &call); st != C.errSecSuccess && st != C.errSecItemNotFound {
		return k.failed(calls[call], int(st), "")
	}
	return nil
}

func free(ps ...*C.char) {
	for _, p := range ps {
		C.free(unsafe.Pointer(p))
	}
}

// failed is a call's failure, logged with its status (never an account
// or a secret). cantAsk says why the user can't be asked for the OK that
// would cure it, "" when they can.
func (k Keychain) failed(call string, status int, cantAsk string) error {
	e := &Error{Call: call, Status: status, Msg: message(C.OSStatus(status)), Kind: kind(status, cantAsk)}
	if errors.Is(e.Kind, ErrRestart) {
		e.Why = cmp.Or(cantAsk, "macOS can't find the daemon's program")
	}
	level := slog.LevelWarn
	if errors.Is(e.Kind, ErrNeedsOK) {
		level = slog.LevelInfo // a locked keychain, or an old item not moved yet
	}
	slog.Log(context.Background(), level, "keychain call failed", "service", k.Service, "call", call, "status", e.Status, "msg", e.Msg,
		"kind", kindName(e.Kind), "why", e.Why)
	return e
}

// kind says what a status means here. One the user's OK would cure is
// ErrRestart instead when this process can't ask for it (cantAsk says
// why); errno ENOENT (100002, UNIX[No such file or directory]) is what an
// OK asked for by a process whose program was removed meets.
func kind(status int, cantAsk string) error {
	switch C.OSStatus(status) {
	case C.errSecItemNotFound:
		return ErrNotFound
	case C.errSecInteractionNotAllowed, C.errSecAuthFailed, C.errSecUserCanceled:
		if cantAsk != "" {
			return ErrRestart
		}
		return ErrNeedsOK
	case errnoBase + C.OSStatus(syscall.ENOENT):
		return ErrRestart
	case C.errSecNoDefaultKeychain, C.errSecNoSuchKeychain, C.errSecNotAvailable:
		return ErrNoKeychain
	}
	return nil
}

// errnoBase is where the Security framework's statuses for a Unix errno
// start (errSecErrnoBase): 100000 + errno.
const errnoBase = 100000

func message(st C.OSStatus) string {
	msg := C.SecCopyErrorMessageString(st, nil)
	if msg == 0 {
		return fmt.Sprintf("OSStatus %d", int(st))
	}
	defer C.CFRelease(C.CFTypeRef(msg))
	var buf [256]C.char
	C.CFStringGetCString(msg, &buf[0], C.CFIndex(len(buf)), C.kCFStringEncodingUTF8)
	return C.GoString(&buf[0])
}

// started is this process's program as it was when it started.
var started = program()

func program() os.FileInfo {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	fi, _ := os.Stat(exe)
	return fi
}

// cantAsk says why macOS can't ask the user about this process's access
// to an old item, "" when it can: its program was removed or replaced
// since it started (macOS then fails the prompt, or names another
// program in it), or there is no screen to ask on.
func cantAsk() string {
	if now := program(); started != nil && (now == nil || !os.SameFile(started, now)) {
		return "it was started from a build of Nushi that has been replaced or removed since (an install while it ran)"
	}
	return noScreen()
}

// noScreen says why macOS can't show this process's session a prompt, ""
// when it can.
func noScreen() string {
	if C.kc_gui() == 0 {
		return "it runs outside your login session (started over SSH, or by launchd before you logged in)"
	}
	return ""
}

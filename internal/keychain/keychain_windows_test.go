package keychain

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// What Credential Manager's errors mean, and a secret larger than it keeps
// refused before it is asked (so nothing is written).
func TestWindowsKinds(t *testing.T) {
	for errno, want := range map[windows.Errno]error{
		windows.ERROR_NOT_FOUND:             ErrNotFound,
		windows.ERROR_NO_SUCH_LOGON_SESSION: ErrNoKeychain,
		windows.ERROR_INVALID_PARAMETER:     nil,
	} {
		if got := kind(errno); !errors.Is(got, want) || (got == nil) != (want == nil) {
			t.Errorf("%d: %v, want %v", errno, got, want)
		}
	}
	k := Keychain{Service: "Nushi test " + t.Name()}
	if got := k.target("github.com"); got != "Nushi test TestWindowsKinds:github.com" {
		t.Errorf("target %q", got)
	}
	err := k.Set("someone", "Nushi test", make([]byte, credMaxCredentialBlobLen+1))
	if err == nil || !strings.Contains(err.Error(), "more than Credential Manager keeps") {
		t.Errorf("an oversized secret: %v", err)
	}
}

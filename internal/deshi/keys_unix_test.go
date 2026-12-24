//go:build unix

package deshi

import (
	"context"
	"errors"
	"testing"
	_ "unsafe" // for go:linkname
)

// The library keeps keys in the system's key store, and its own tests in
// memory. No test here may touch the keys of whoever runs it either, so
// they borrow that from its internal package.

//go:linkname keysInMemory github.com/afrase/deshi/internal/keys.InMemory
func keysInMemory()

//go:linkname storeKey github.com/afrase/deshi/internal/keys.set
var storeKey func(ctx context.Context, service, account string, key []byte) error

// lockKeys has the key store refuse every key until the test ends.
func lockKeys(t *testing.T) {
	t.Helper()
	open := storeKey
	storeKey = func(context.Context, string, string, []byte) error { return errors.New("the keychain is locked") }
	t.Cleanup(func() { storeKey = open })
}

//go:build unix

package e2e

import (
	"testing"

	"github.com/afrase/deshi/fake"
)

// keysInMemory keeps deshi off the key store of whoever runs the tests.
func keysInMemory(m *testing.M) { fake.KeysInMemory(m) }

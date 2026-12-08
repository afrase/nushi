package e2e

import (
	"os"
	"testing"
)

// The fake dev server, built once, goes when the tests end.
func TestMain(m *testing.M) {
	m.Run()
	if fakeServer.dir != "" {
		_ = os.RemoveAll(fakeServer.dir)
	}
}

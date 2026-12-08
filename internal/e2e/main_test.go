package e2e

import (
	"os"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The daemon reads every agent's folders under the home, and git and the
// login shells it starts read theirs: all of them the test's, never the
// user's. The fake dev server, built once, goes when the tests end.
func TestMain(m *testing.M) {
	testcheck.RunInTempHome(m)
	if fakeServer.dir != "" {
		_ = os.RemoveAll(fakeServer.dir)
	}
}

package codex

import (
	"fmt"
	"os"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Codex's sessions are read from its home (CODEX_HOME, else ~/.codex): the test's, never the user's.
// Run with fakeQuits set, the test binary is a codex that quits as it starts.
func TestMain(m *testing.M) {
	if said := os.Getenv(fakeQuits); said != "" {
		_, _ = fmt.Fprintln(os.Stderr, "starting\n"+said)
		os.Exit(1)
	}
	testcheck.RunInTempHome(m)
}

// fakeQuits holds the last thing the fake codex says before it quits.
const fakeQuits = "NUSHI_TEST_CODEX_QUITS"

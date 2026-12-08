package codextrust

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Codex's trusted projects are read from its home's config.toml
// (CODEX_HOME, else ~/.codex), and git runs in the tests' repositories: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

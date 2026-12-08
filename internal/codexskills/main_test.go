package codexskills

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Codex's skills and config.toml are read from its home (CODEX_HOME,
// else ~/.codex) and ~/.agents/skills: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

package codexmcp

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Codex's config is read from its home (CODEX_HOME, else ~/.codex): the
// test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

package claudehistory

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Claude's transcripts are read from its config folder
// (CLAUDE_CONFIG_DIR, else ~/.claude): the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

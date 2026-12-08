package claude

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Claude's config folder (CLAUDE_CONFIG_DIR, else ~/.claude), ~/.claude.json
// and its temp folder (CLAUDE_CODE_TMPDIR) are read: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

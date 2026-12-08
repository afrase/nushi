package claudemcp

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Claude's MCP servers are read from ~/.claude.json and its config folder
// (CLAUDE_CONFIG_DIR), and git runs in the tests' repositories: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

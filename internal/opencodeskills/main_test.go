package opencodeskills

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// OpenCode's skills are read from its config folder (OPENCODE_CONFIG_DIR,
// XDG_CONFIG_HOME) and the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

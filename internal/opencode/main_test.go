package opencode

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// OpenCode's config and data are read from OPENCODE_CONFIG_DIR and XDG's
// folders, else under the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

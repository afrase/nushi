package gitstore

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// git reads the user's config from the home folder and XDG_CONFIG_HOME:
// the test's, never the user's, and a test that wants them set sets its own.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

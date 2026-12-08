//go:build !unix

package pi

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Pi's and PiG's folders are read from <flavour>_CODING_AGENT_DIR,
// PIG_HOME and XDG_CONFIG_HOME, else under the home folder: the test's, never the user's (lifecycle_unix_test.go's TestMain
// does the same where it can also run a fake program).
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

package assistant

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Some tests run a real git store in a temp folder (storeGit): git reads
// the user's config from the home folder and XDG_CONFIG_HOME, so those
// are the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

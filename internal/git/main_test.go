package git

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// git reads the user's config from the home folder and its ignore and
// attributes files from XDG_CONFIG_HOME, else ~/.config: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

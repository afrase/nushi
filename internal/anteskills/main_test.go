package anteskills

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Ante's skills and settings are read from its home (ANTE_HOME, else
// ~/.ante) and the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

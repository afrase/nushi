package piskills

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Pi's and PiG's skills are read from their agent folders
// (<flavour>_CODING_AGENT_DIR, else ~/.pi and PiG's home) and the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

package antigravitytrust

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The home folder is left out of the card, so it must be the test's,
// never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

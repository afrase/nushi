package antigravityskills

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Your skills are looked for in the home folder, which must be the
// test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

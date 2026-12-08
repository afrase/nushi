//go:build !unix

package ante

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Ante's settings, skills and sessions are read from its home (ANTE_HOME,
// else ~/.ante): the test's, never the user's (lifecycle_unix_test.go's TestMain
// does the same where it can also run a fake program).
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

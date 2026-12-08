//go:build !unix

package freehand

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Freehand's sessions and config are read from its home (FREEHAND_HOME,
// else ~/.freehand): the test's, never the user's (lifecycle_unix_test.go's TestMain
// does the same where it can also run a fake program).
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

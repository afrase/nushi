package shellenv

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The login shells the tests start read their startup files from the
// home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

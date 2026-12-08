package opencodetrust

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// What a folder brings OpenCode is looked for up to the home folder and in
// its config folder, and git runs in the tests' repositories: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

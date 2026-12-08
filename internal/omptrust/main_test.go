package omptrust

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// What a folder brings omp is looked for up to the home folder and in its
// agent folder (PI_CODING_AGENT_DIR), and git runs in the tests' repositories: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

package omp

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// omp's sessions are read from its agent folder (PI_CODING_AGENT_DIR,
// else ~/.omp/agent): the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

package ompskills

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// omp's skills are read from its agent folder (PI_CODING_AGENT_DIR, else
// ~/.omp/agent) and the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

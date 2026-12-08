package freehandskills

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Freehand's skills are read from its home (FREEHAND_HOME, else
// ~/.freehand) and the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

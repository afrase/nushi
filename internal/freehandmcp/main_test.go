package freehandmcp

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Freehand's MCP servers are read from its home (FREEHAND_HOME, else
// ~/.freehand): the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

package antemcp

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Ante's MCP servers are read from its home (ANTE_HOME, else ~/.ante): the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

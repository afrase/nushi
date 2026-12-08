package main

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// git and go, run in the tests' modules, read the user's config and ignore
// files from the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

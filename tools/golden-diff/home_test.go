package main

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// git, run in the tests' repositories, reads the user's config and ignore
// files from the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

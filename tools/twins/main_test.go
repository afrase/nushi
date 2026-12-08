package main

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// git, run on this repository and the tests' own, reads the user's config
// from the home folder: the test's, never the user's.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }

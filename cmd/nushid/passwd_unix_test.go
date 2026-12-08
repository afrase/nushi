//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// A user-database lookup that doesn't answer (a directory service that
// hangs) gives up at its time, with what it started ended, so it can't
// hold the daemon's start: one that left a process holding its stdout
// doesn't keep it waiting either. What it printed first isn't used.
func TestPasswdLookupGivesUp(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "getent")
	testcheck.Write(t, bin, "#!/bin/sh\necho partial\nsleep 30 &\nsleep 30\n")
	testcheck.NoErr(t, os.Chmod(bin, 0o700))
	start := time.Now()
	if out := passwdOutput(200*time.Millisecond, bin, "passwd", "501"); len(out) != 0 {
		t.Errorf("a lookup that gave up gave %q", out)
	}
	// The timeout, and Bound's second for what's left to let go of
	// stdout, with room for a slow machine; not the 30 s it sleeps.
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}

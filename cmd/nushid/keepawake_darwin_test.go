package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// keepAwake runs caffeinate on the daemon's pid until stop, and a second
// stop does nothing: each run of the assistant's scheduler holds one and
// lets it go from more than one path.
func TestKeepAwake(t *testing.T) {
	dir := t.TempDir()
	args := filepath.Join(dir, "args")
	pid := filepath.Join(dir, "pid")
	prog := filepath.Join(dir, "caffeinate")
	testcheck.Write(t, prog, "#!/bin/sh\necho $$ > \""+pid+"\"\necho \"$@\" > \""+args+".tmp\"\nmv \""+args+".tmp\" \""+args+"\"\nexec sleep 30\n")
	if err := os.Chmod(prog, 0o700); err != nil {
		t.Fatal(err)
	}
	old := caffeinateProgram
	caffeinateProgram = prog
	defer func() { caffeinateProgram = old }()
	stop := keepAwake("A scheduled run of the assistant is working")
	var got []byte
	if !testcheck.Eventually(func() bool { got, _ = os.ReadFile(args); return len(got) > 0 }) {
		t.Fatal("caffeinate never ran")
	}
	if want := "-i -w " + strconv.Itoa(os.Getpid()); strings.TrimSpace(string(got)) != want {
		t.Errorf("ran %q, want %q", got, want)
	}
	stop()
	stop() // twice is harmless
	running, err := os.ReadFile(pid)
	testcheck.NoErr(t, err)
	n, err := strconv.Atoi(strings.TrimSpace(string(running)))
	testcheck.NoErr(t, err)
	if !testcheck.Eventually(func() bool { p, _ := os.FindProcess(n); return p.Signal(syscall.Signal(0)) != nil }) {
		t.Error("caffeinate still runs after stop")
	}

	caffeinateProgram = filepath.Join(dir, "missing")
	keepAwake("Remote access is on")()
}

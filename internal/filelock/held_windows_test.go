package filelock

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The child: run as a copy of the test's own process, it takes the lock
// and holds it until its stdin closes.
func TestMain(m *testing.M) {
	if path := os.Getenv("NUSHI_FILELOCK_CHILD"); path != "" {
		unlock, err := Lock(path, 0)
		if err != nil {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString("locked\n")
		_, _ = os.Stdin.Read(make([]byte, 1))
		unlock()
		os.Exit(0)
	}
	m.Run()
}

// Held is true while another process, or this one, holds the lock (and
// looking doesn't let it go), and false for a file nobody locks, open or
// not, or no file.
func TestHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "thread.lock")
	if Held(path) {
		t.Error("no file is held")
	}
	testcheck.Write(t, path, "")
	if Held(path) {
		t.Error("a file nobody has open is held")
	}
	// Open without a lock (an indexer, a virus scanner, an editor): not held.
	open, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if Held(path) {
		t.Error("a file open without a lock is held")
	}
	_ = open.Close()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "NUSHI_FILELOCK_CHILD="+path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 7)); err != nil {
		t.Fatal(err)
	}
	if !Held(path) {
		t.Error("another process's lock isn't held")
	}
	if !Held(path) {
		t.Error("looking let the lock go")
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if Held(path) {
		t.Error("held after the other process let go")
	}

	unlock, err := Lock(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !Held(path) {
		t.Error("this process's own lock isn't held")
	}
	unlock()
}

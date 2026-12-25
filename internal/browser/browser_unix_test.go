//go:build unix

package browser

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/afrase/nushi/internal/testcheck"
)

// The opener runs in a session of its own, so the browser it starts
// outlives the kill of the process group that asked.
func TestAPageOpensOutsideTheGroup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	fake := filepath.Join(dir, "opener")
	testcheck.Write(t, fake, "#!/bin/sh\necho $$ > "+pidFile+".tmp\nmv "+pidFile+".tmp "+pidFile+"\nexec sleep 100\n")
	testcheck.NoErr(t, os.Chmod(fake, 0o700))
	old := opener
	opener = fake
	t.Cleanup(func() { opener = old })

	testcheck.NoErr(t, Open(t.Context(), "https://example.com/login"))
	var pid int
	if !testcheck.Eventually(func() bool {
		b, err := os.ReadFile(pidFile)
		if err != nil {
			return false
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(b)))
		return err == nil
	}) {
		t.Fatal("the opener didn't run")
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	sid, err := unix.Getsid(pid)
	testcheck.NoErr(t, err)
	group, err := syscall.Getpgid(pid)
	testcheck.NoErr(t, err)
	if sid != pid || group != pid || group == syscall.Getpgrp() {
		t.Errorf("opener %d: session %d, group %d, ours %d", pid, sid, group, syscall.Getpgrp())
	}
}

// Only a web page is opened: an address is a server's making, and an opener
// takes files, other programs' links and flags too.
func TestOnlyWebPagesAreOpened(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	fake := filepath.Join(t.TempDir(), "opener")
	testcheck.Write(t, fake, "#!/bin/sh\necho > "+ran+"\n")
	testcheck.NoErr(t, os.Chmod(fake, 0o700))
	old := opener
	opener = fake
	t.Cleanup(func() { opener = old })
	for _, page := range []string{"", "-a", "file:///etc/hosts", "/etc/hosts", "https:", "javascript:alert(1)", "mailto:ida@garden.test", "https://garden.test/\x00"} {
		if err := Open(t.Context(), page); !errors.Is(err, ErrNotAPage) {
			t.Errorf("%q: %v", page, err)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the opener ran")
	}
}

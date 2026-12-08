//go:build unix

package acptest

import (
	"errors"
	"os"
	"strconv"
	"syscall"
	"testing"
)

// alive says process pid still runs (a zombie counts as gone only once
// reaped, as its parent, the bridge's Pipe, does).
func alive(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

// PidsIn are the pids a test's fake programs wrote in dir, each as a file
// named for its pid; one still running when the test has failed is killed
// then (a passed test's pid may be another process's by then).
func PidsIn(t *testing.T, dir string) []int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, pid)
			t.Cleanup(func() {
				if t.Failed() {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			})
		}
	}
	return pids
}

// Crash ends each of the test's programs pids as a crash would: SIGKILL.
func Crash(pids []int) {
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

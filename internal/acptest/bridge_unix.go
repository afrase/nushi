//go:build unix

package acptest

import (
	"errors"
	"syscall"
)

// alive says process pid still runs (a zombie counts as gone only once
// reaped, as its parent, the bridge's Pipe, does).
func alive(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

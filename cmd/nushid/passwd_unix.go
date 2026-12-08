//go:build darwin || linux

package main

import (
	"context"
	"os/exec"
	"time"

	"github.com/afrase/nushi/internal/procgroup"
)

// passwdFor is how long the user database may take to give the user's
// entry. It is read before the socket answers (loginShell), so a
// directory service that doesn't answer (LDAP, sssd) mustn't hold the
// daemon's start: past it, the fallback shell is used.
const passwdFor = 5 * time.Second

// passwdOutput is what a lookup in the user database (getent, id -P)
// prints, for timeout (passwdFor) at most, with what it starts ended with
// it (procgroup.Bound); nothing when it fails or gives up, not even what
// it printed first: half a line could name another shell.
func passwdOutput(timeout time.Duration, name string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // getent or /usr/bin/id, words of ours
	procgroup.Bound(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return out
}

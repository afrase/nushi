package gitstore

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"

	"github.com/afrase/nushi/internal/procgroup"
)

// ErrNoGit is Available's answer when git can't run, in words the
// assistant's settings show as they are.
var ErrNoGit = errors.New("The assistant keeps its history with git. Install the Command Line Tools first.") //nolint:revive // two sentences shown to the user as they are

// Available says whether git can run. /usr/bin/git on a Mac is a stub that
// opens a dialog to install the Command Line Tools when they are missing,
// so when it is the git found, `xcode-select -p` is asked first: it says
// whether they are there and opens nothing. Another git (Homebrew's) needs
// no Command Line Tools and is only asked its version.
func Available(ctx context.Context) error {
	return available(ctx, "/usr/bin/git", "/usr/bin/xcode-select")
}

// available is Available with the stub's path and xcode-select's given.
func available(ctx context.Context, stub, xcodeSelect string) error {
	git, err := exec.LookPath("git")
	if err != nil {
		return ErrNoGit
	}
	if sameFile(git, stub) {
		cmd := exec.CommandContext(ctx, xcodeSelect, "-p")
		procgroup.Bound(cmd)
		if cmd.Run() != nil {
			return ErrNoGit
		}
	}
	if !answers(ctx, git) {
		return ErrNoGit
	}
	return nil
}

// sameFile says whether a and b name one path once their links are
// resolved.
func sameFile(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

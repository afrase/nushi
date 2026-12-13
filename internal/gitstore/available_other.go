//go:build !darwin

package gitstore

import (
	"context"
	"errors"
	"os/exec"
)

// ErrNoGit is Available's answer when git can't run, in words the
// assistant's settings show as they are.
var ErrNoGit = errors.New("The assistant keeps its history with git. Install git first.") //nolint:revive // two sentences shown to the user as they are

// Available says whether git can run: it is found and answers its version.
func Available(ctx context.Context) error {
	git, err := exec.LookPath("git")
	if err != nil || !answers(ctx, git) {
		return ErrNoGit
	}
	return nil
}

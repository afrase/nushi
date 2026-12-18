package codexmcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/afrase/nushi/internal/capped"
	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/tty"
)

// signInFor is how long a sign-in may take in the browser, and signOutFor
// a sign-out.
var (
	signInFor  = 5 * time.Minute
	signOutFor = time.Minute
)

// maxOutput is the most of what codex prints that is kept, stdout and
// stderr together: its words are a line or two.
const maxOutput = 1 << 20

// Login signs in to a server (`codex mcp login -- NAME`), as Claude's and
// PiG's do: Codex opens the browser, waits for its callback and keeps
// the tokens in its own store (the Keychain, or its .credentials.json),
// which Nushi never reads. A project's server is signed in to from its
// folder, which Codex must trust (signInFolder).
func (c Codex) Login(ctx context.Context, folder, name string) error {
	ctx, cancel := context.WithTimeout(ctx, signInFor+10*time.Second)
	defer cancel()
	dir, err := c.signInFolder(ctx, folder, name)
	if err != nil {
		return err
	}
	if out, err := c.mcp(ctx, dir, "login", "--", name); err != nil {
		return codexSaid(fmt.Sprintf("signing in to %s didn't finish", name), out)
	}
	return nil
}

// Logout forgets a server's sign-in (`codex mcp logout -- NAME`), a
// project's from its folder, as Login.
func (c Codex) Logout(ctx context.Context, folder, name string) error {
	ctx, cancel := context.WithTimeout(ctx, signOutFor)
	defer cancel()
	dir, err := c.signInFolder(ctx, folder, name)
	if err != nil {
		return err
	}
	if out, err := c.mcp(ctx, dir, "logout", "--", name); err != nil {
		return codexSaid(fmt.Sprintf("signing out of %s failed", name), out)
	}
	return nil
}

// mcp runs `codex mcp <args>` as the chats' codex, with their
// environment and Codex's home, in dir (a project's folder), or "" an
// empty temp folder, its group killed when ctx ends, its stdin a pipe
// never written (nothing waits on a terminal); it returns its last line.
func (c Codex) mcp(ctx context.Context, dir string, args ...string) (string, error) {
	if c.Run == nil {
		err := errors.New("Codex isn't set up")
		return err.Error(), err
	}
	r, err := c.Run()
	if err != nil {
		return err.Error(), err
	}
	if dir == "" {
		tmp, err := os.MkdirTemp("", tempPrefix)
		if err != nil {
			return err.Error(), err
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		dir = tmp
	}
	env := r.Env
	if env == nil {
		env = os.Environ()
	}
	path, env := codex.Program(r.CLI, env)
	cmd := exec.CommandContext(ctx, path, append([]string{"mcp"}, args...)...) //nolint:gosec // the user's codex, the server's name after --
	cmd.Dir, cmd.Env = dir, withHome(env, codex.Home())
	procgroup.Bound(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err.Error(), err
	}
	defer func() { _ = in.Close() }()
	out := capped.Head{Max: maxOutput}
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	if cmd.Process != nil {
		_ = procgroup.Kill(cmd.Process) // what it left in its group: a browser opener's helper
	}
	return tty.LastLine(out.String()), err
}

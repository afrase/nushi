package freehandmcp

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/secrets"
)

// maxSaid is the most of freehand's stderr kept: its own words are a few
// lines, a server's a few KB (docs/facts/freehand.md).
const maxSaid = 64 << 10

// freehand runs `freehand <args>` as the chats' freehand, with their
// environment, in an empty temp folder (nothing of a chat's folder is
// read), its group killed when ctx ends or it exits; it returns whether
// it ran, what it said on stderr and how it ended. Its stdout, the
// server's tools, is dropped.
func (f Freehand) freehand(ctx context.Context, args ...string) (ran bool, said string, err error) {
	if f.Run == nil {
		return false, "", errors.New("Freehand isn't set up")
	}
	r, err := f.Run()
	if err != nil {
		return false, "", err
	}
	dir, err := os.MkdirTemp("", "nushi-freehand-mcp-")
	if err != nil {
		return false, "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cmd := exec.CommandContext(ctx, r.CLI, args...) //nolint:gosec // the user's freehand, words of ours
	cmd.Dir, cmd.Env = dir, environ(r.Env)
	procgroup.Bound(cmd) // what it starts ends with it; on Windows, batchfile.Guard too
	var stderr capped
	cmd.Stdout, cmd.Stderr = io.Discard, &stderr
	err = cmd.Run()
	if cmd.Process != nil {
		// Freehand stops only a server's own process, so what a wrapper
		// started (npx's node, a shell's children) is still in the group:
		// it goes now. The group outlives its leader while it has a
		// process, so its id isn't another's. On Windows, where Freehand
		// needs WSL2, Kill after the run finds nothing.
		_ = procgroup.Kill(cmd.Process)
	}
	return true, string(stderr.b), err
}

// environ is the chats' environment for a freehand Nushi runs: outside
// any Freehand session (FREEHAND_SESSION would add that session's own
// servers), and on the config.json Servers reads.
func environ(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if k != "FREEHAND_SESSION" && k != "FREEHAND_HOME" {
			out = append(out, kv)
		}
	}
	return append(out, "FREEHAND_HOME="+freehand.Home())
}

// hide is s without hidden's values (a server's env and header values,
// four characters or more: a shorter one would hide parts of words) and
// what looks like a secret (secrets.MaskText).
func hide(s string, hidden []string) string {
	for _, v := range hidden {
		if len(v) >= 4 {
			s = strings.ReplaceAll(s, v, "••••")
		}
	}
	return secrets.MaskText(s)
}

// capped keeps the first maxSaid bytes written to it, taking the rest
// unkept so freehand never blocks on a full pipe.
type capped struct{ b []byte }

func (c *capped) Write(p []byte) (int, error) {
	room := maxSaid - len(c.b)
	c.b = append(c.b, p[:max(0, min(room, len(p)))]...)
	return len(p), nil
}

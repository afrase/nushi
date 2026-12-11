package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/capped"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/secrets"
)

// Local is Harness with what runs the user's opencode outside a chat on
// this Mac (move.go). Tests use Harness alone.
type Local struct {
	Harness
	Mover
}

// MoveMin is the oldest opencode whose move moves an idle session at once.
// 2.4.3 and 2.4.4 only queue it in the session's inbox, to be applied at
// its next run, from whatever folder that is opened (docs/facts/opencode.md's
// Moving a session).
const MoveMin = "2.4.5"

// Mover moves an opencode session to another folder (a chat moved, ADR
// 0014's amendment of 2026-12-11). opencode's ACP session/fork can't: it
// forks in place, and from a worktree of the same repository it even
// succeeds, the fork running in the old checkout. So the user's opencode
// CLI, each call on a private server of its own (`opencode --standalone
// api`), forks the session (session.fork), moves the fork
// (session.move), and says where the fork is (session.get), which must be
// the new folder. The chat opens the fork there with session/resume,
// which replays nothing; the original stays in its folder, untouched.
type Mover struct{}

// callTimeout bounds each of a move's opencode calls, which take a second
// or three: one that hangs is killed with what it started, and the move
// fails.
const callTimeout = time.Minute

// sessionID is the shape of opencode's session ids (ses_ and letters and
// digits): never a flag to its CLI.
var sessionID = regexp.MustCompile(`^ses_[0-9A-Za-z]+$`)

// MoveSession moves session sid from folder from to folder to: refused
// for an opencode older than MoveMin, then a fork of sid moved there and
// checked to be in to, spelled as the chat will name it on each reopen
// (opencode compares the strings). A fork that fails a step after it is
// made is removed (session.remove), and a removal that fails is logged and
// said in the error. The fork takes the original's title back, so
// opencode's own list names it as the chat.
func (Mover) MoveSession(ctx context.Context, run model.AgentRun, sid, from, to string) (model.MovedSession, error) {
	if !sessionID.MatchString(sid) {
		return model.MovedSession{}, fmt.Errorf("%q isn't an opencode session id", sid)
	}
	v := version(ctx, run)
	if old, err := agentproc.Older(v, MoveMin); err == nil && old {
		return model.MovedSession{}, fmt.Errorf("moving an OpenCode chat to another folder needs opencode %s or newer (this is %s); update opencode, then move the chat again", MoveMin, v)
	}
	var orig session
	if err := api(ctx, run, &orig, "session.get", sid, nil); err != nil {
		return model.MovedSession{}, fmt.Errorf("opencode couldn't find the session: %w", err)
	}
	var fork session
	if err := api(ctx, run, &fork, "session.fork", sid, struct{}{}); err != nil {
		return model.MovedSession{}, fmt.Errorf("opencode couldn't fork the session: %w", err)
	}
	if !sessionID.MatchString(fork.ID) || fork.ID == sid {
		return model.MovedSession{}, fmt.Errorf("opencode's fork of the session named no new session (%q)", fork.ID)
	}
	fail := func(err error) (model.MovedSession, error) {
		if rerr := remove(ctx, run, fork.ID); rerr != nil {
			err = fmt.Errorf("%w; its fork %s, left in %s, couldn't be removed: %w", err, fork.ID, from, rerr)
		}
		return model.MovedSession{}, err
	}
	if err := api(ctx, run, nil, "session.move", fork.ID, struct {
		Directory string `json:"directory"`
	}{to}); err != nil {
		return fail(fmt.Errorf("opencode couldn't move the session to %s: %w", to, err))
	}
	var moved session
	if err := api(ctx, run, &moved, "session.get", fork.ID, nil); err != nil {
		return fail(fmt.Errorf("opencode couldn't say where the moved session is: %w", err))
	}
	if at := moved.Location.Directory; at != to {
		still := "is in"
		if at == from {
			still = "is still in"
		}
		return fail(fmt.Errorf("opencode didn't move the session to %s: it %s %s (moving needs opencode %s or newer)", to, still, at, MoveMin))
	}
	if orig.Title != "" && moved.Title != orig.Title {
		if err := api(ctx, run, nil, "session.update", fork.ID, struct {
			Title string `json:"title"`
		}{orig.Title}); err != nil {
			slog.Warn("opencode: the moved session keeps its fork's title", "session", fork.ID, "err", err)
		}
	}
	return model.MovedSession{ID: fork.ID, Drop: func() { _ = remove(ctx, run, fork.ID) }}, nil
}

// session is what a move reads of an opencode session.
type session struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Location struct {
		Directory string `json:"directory"`
	} `json:"location"`
}

// version is the CLI's version, as `opencode --version` says it ("opencode
// v2.5.1"); "" when that can't be read, and the move then goes on: its
// last check finds a move that didn't land.
func version(ctx context.Context, run model.AgentRun) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, run.CLI, "--version") //nolint:gosec // the user's opencode, asked what it is
	cmd.Env = run.Env
	procgroup.Bound(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return versionRE.FindString(string(out))
}

var versionRE = regexp.MustCompile(`\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?`)

// remove deletes the move's fork id, and logs a removal that fails: the
// fork would stay in opencode's list, and on an opencode older than
// MoveMin with its move still pending.
func remove(ctx context.Context, run model.AgentRun, id string) error {
	err := api(context.WithoutCancel(ctx), run, nil, "session.remove", id, nil)
	if err != nil {
		slog.Warn("opencode: a failed move's fork wasn't removed", "session", id, "err", err)
	}
	return err
}

// api runs `opencode --standalone api <op> --param sessionID=<id>`, with
// body as its JSON request body when not nil, in the daemon's folder and
// run's environment, as a chat's opencode runs, and reads its answer's
// data into out when not nil. --standalone runs the call on a private
// server of its own, which ends with it: never opencode's background
// service.
func api(ctx context.Context, run model.AgentRun, out any, op, id string, body any) error {
	args := []string{"--standalone", "api", op, "--param", "sessionID=" + id}
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		args = append(args, "-d", string(b))
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, run.CLI, args...) //nolint:gosec // the user's opencode, arguments of ours
	cmd.Env = run.Env
	procgroup.Bound(cmd)
	stdout, stderr := &capped.Head{Max: 4 << 20}, &capped.Head{Max: 16 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if cmd.Process != nil {
		_ = procgroup.Kill(cmd.Process) // its private server, gone with it
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("opencode didn't answer %s within %s", op, callTimeout)
	case err != nil:
		return failed(err, stdout.Bytes(), stderr.String())
	case out == nil:
		return nil
	}
	var answer struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &answer); err != nil || len(answer.Data) == 0 {
		return fmt.Errorf("opencode's answer to %s wasn't one it gives: %q", op, secrets.MaskText(firstLine(stdout.String())))
	}
	return json.Unmarshal(answer.Data, out)
}

// failed is a call that failed (err), told by what opencode said: the
// message of the error it printed ({"_tag": …, "message": …}) and its
// stderr's last line ("HTTP 404 Not Found"), masked.
func failed(err error, stdout []byte, stderr string) error {
	var e struct {
		Message string `json:"message"`
	}
	var said []string
	if json.Unmarshal(bytes.TrimSpace(stdout), &e) == nil && e.Message != "" {
		said = append(said, e.Message)
	}
	if line := lastLine(stderr); line != "" {
		said = append(said, line)
	}
	if len(said) == 0 {
		return err
	}
	return fmt.Errorf("%s (%w)", secrets.MaskText(strings.Join(said, ", ")), err)
}

// firstLine is s's first line, cut to 200 bytes.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line[:min(len(line), 200)]
}

// lastLine is the last line of s with text.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

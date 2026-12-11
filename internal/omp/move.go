package omp

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/capped"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/secrets"
)

// Mover moves an omp session to another folder (a chat moved, ADR 0014).
// omp's ACP session/fork refuses a folder other than the session's own,
// so a one-shot `omp --mode rpc --fork <id>`, started in the new folder,
// writes the copy there: a new id, the new folder in its header, every
// entry; the original isn't written (docs/facts/omp.md's Moving a
// session). The chat then opens the copy with session/load, which
// replays it. Local has it; the e2e tests give it a fake omp.
type Mover struct {
	// Spawn starts that one-shot omp: run's CLI with args, in folder dir,
	// with run's environment, ended when ctx ends. nil: the program
	// itself (startOneShot).
	Spawn func(ctx context.Context, run model.AgentRun, dir string, args []string) (OneShot, error)
	// Sessions is omp's sessions folder, where the one-shot writes its
	// copy; "": the agent folder's (AgentDir).
	Sessions string
}

// OneShot is a one-shot omp as a move talks to it: its stdin and stdout,
// and Wait, which returns once it has ended, saying how when it failed.
type OneShot struct {
	In   io.WriteCloser
	Out  io.Reader
	Wait func() error
}

// moveTimeout bounds a move's one-shot omp, which answers in a second or
// two: one that hangs is killed, and the move fails.
const moveTimeout = time.Minute

// forkArgs are the one-shot's arguments for session sid: RPC mode, the
// fork, and nothing of the project loaded (no tools, extensions, hooks,
// MCP servers, skills, rules, context files or language servers) and no
// title made, so it runs no code of the new folder's and calls no model.
// The ACP load after it loads what a chat there always does.
func forkArgs(sid string) []string {
	return []string{"--mode", "rpc", "--fork", sid, "--no-tools", "--no-extensions", "--no-skills", "--no-rules", "--no-context-files", "--no-lsp", "--no-title"}
}

// MoveSession forks session sid into folder to with the one-shot omp,
// asks it once where the copy is (get_state), and checks the copy: a
// fork of sid whose header names to, spelled as the chat will pass it
// on every later session/load (omp compares the strings, and the CLI
// writes the folder's real path, macOS's /private dropped). A copy that
// fails the check is removed, and the move fails. omp writes the copy
// before it answers, so one that ends or hangs before it answers can
// leave one too: a fork of sid that wasn't in the sessions folder before
// the run is removed then (dropNew).
func (m Mover) MoveSession(ctx context.Context, run model.AgentRun, sid, _, to string) (model.MovedSession, error) {
	if !sessionID.MatchString(sid) || strings.HasPrefix(sid, "-") { // never a flag to omp
		return model.MovedSession{}, fmt.Errorf("%q isn't an omp session id", sid)
	}
	ctx, cancel := context.WithTimeout(ctx, moveTimeout)
	defer cancel()
	start := m.Spawn
	if start == nil {
		start = startOneShot
	}
	sessions := cmp.Or(m.Sessions, filepath.Join(AgentDir(), "sessions"))
	before := sessionFiles(sessions)
	p, err := start(ctx, run, to, forkArgs(sid))
	if err != nil {
		return model.MovedSession{}, fmt.Errorf("start omp: %w", err)
	}
	st, err := askState(p.In, p.Out)
	_ = p.In.Close()                  // omp ends once its input does
	_, _ = io.Copy(io.Discard, p.Out) // what it says after the answer, until it ends
	ended := p.Wait()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		err = fmt.Errorf("omp didn't fork the session within %s", moveTimeout)
	case err == nil && ended != nil:
		err = fmt.Errorf("omp ended badly: %w", ended)
	case err != nil && ended != nil:
		err = fmt.Errorf("%w (%w)", err, ended)
	}
	f := fork{file: st.SessionFile, id: st.SessionID, of: sid}
	if err == nil {
		err = f.in(to)
	}
	if err != nil {
		f.drop()
		dropNew(sessions, sid, before)
		return model.MovedSession{}, err
	}
	return model.MovedSession{ID: f.id, Replays: true, Drop: f.drop}, nil
}

// sessionFiles are the paths of the session files in omp's sessions
// folder now (<folder>/<time>_<id>.jsonl), by name alone: what a move's
// omp writes is one not among them.
func sessionFiles(sessions string) map[string]bool {
	out := map[string]bool{}
	dirs, _ := os.ReadDir(sessions)
	for _, d := range dirs {
		files, _ := os.ReadDir(filepath.Join(sessions, d.Name()))
		for _, f := range files {
			if strings.HasSuffix(f.Name(), ".jsonl") {
				out[filepath.Join(sessions, d.Name(), f.Name())] = true
			}
		}
	}
	return out
}

// dropNew removes what a failed move's omp wrote without naming it: each
// session file in the sessions folder that wasn't among before and is a
// fork of sid under the id its name gives (fork.ours), with its lock
// file and artifacts (fork.drop). Never sid itself, nor an earlier fork.
// A copy left would be one more session in omp's /resume, never the
// chat's.
func dropNew(sessions, sid string, before map[string]bool) {
	for path := range sessionFiles(sessions) {
		if before[path] {
			continue
		}
		if _, id, ok := strings.Cut(strings.TrimSuffix(filepath.Base(path), ".jsonl"), "_"); ok {
			fork{file: path, id: id, of: sid}.drop()
		}
	}
}

// state is what of get_state's answer a move reads.
type state struct {
	SessionID   string `json:"sessionId"`
	SessionFile string `json:"sessionFile"`
}

// stateID is the id of the move's get_state.
const stateID = "nushi-move"

// askState sends get_state and reads omp's lines until its answer. The
// request is written while omp's lines are read: omp may say a lot before
// it reads its input, and neither may wait on the other.
func askState(in io.Writer, out io.Reader) (state, error) {
	wrote := make(chan error, 1)
	go func() {
		_, err := io.WriteString(in, `{"type":"get_state","id":"`+stateID+`"}`+"\n")
		wrote <- err
	}()
	st, err := readState(out)
	if err != nil {
		select {
		case werr := <-wrote:
			if werr != nil {
				err = fmt.Errorf("%w (it didn't take the request: %w)", err, werr)
			}
		default: // still writing to an omp that has ended its output: the caller's close ends it
		}
	}
	return st, err
}

// readState reads omp's lines until get_state's answer.
func readState(out io.Reader) (state, error) {
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, 64<<20) // a line is a frame, 1 MB at most, or its commands' list
	for sc.Scan() {
		var r struct {
			Type    string `json:"type"`
			ID      string `json:"id"`
			Success bool   `json:"success"`
			Error   string `json:"error"`
			Data    state  `json:"data"`
		}
		if json.Unmarshal(sc.Bytes(), &r) != nil || r.Type != "response" || r.ID != stateID {
			continue
		}
		if !r.Success {
			return state{}, fmt.Errorf("omp refused get_state: %s", r.Error)
		}
		return r.Data, nil
	}
	if err := sc.Err(); err != nil {
		return state{}, fmt.Errorf("reading omp: %w", err)
	}
	return state{}, errors.New("omp ended before it said where the copy is")
}

// fork is the copy a move's omp says it wrote: file, holding session id,
// a fork of session of.
type fork struct{ file, id, of string }

// header reads the copy's session record, near the file's start: a
// regular file's only (a pipe or a device would hold the read).
func (f fork) header() (h struct{ Type, ID, Cwd, ParentSession string }, ok bool) {
	if fi, err := os.Lstat(f.file); err != nil || !fi.Mode().IsRegular() {
		return h, false
	}
	file, err := os.Open(f.file)
	if err != nil {
		return h, false
	}
	defer file.Close() //nolint:errcheck // read-only
	sc := bufio.NewScanner(file)
	sc.Buffer(nil, 4<<20)
	for i := 0; i < 4 && sc.Scan(); i++ {
		if json.Unmarshal(sc.Bytes(), &h) == nil && h.Type == "session" {
			return h, true
		}
	}
	return h, false
}

// ours says the file is the copy omp said it wrote: an absolute path,
// named for its id as omp names a session's file, a session other than
// the original, whose header has that id and names the original as its
// parent. Only then may it be removed.
func (f fork) ours() bool {
	if f.id == "" || f.id == f.of || !filepath.IsAbs(f.file) || !strings.HasSuffix(filepath.Base(f.file), "_"+f.id+".jsonl") {
		return false
	}
	h, ok := f.header()
	return ok && h.ID == f.id && h.ParentSession == f.of
}

// in checks the copy is a fork of the original whose header names folder
// to, as the chat spells it.
func (f fork) in(to string) error {
	if !f.ours() {
		return fmt.Errorf("omp didn't fork the session (it named %q)", f.file)
	}
	h, _ := f.header()
	switch {
	case h.Cwd == to:
		return nil
	case realpath.Of(h.Cwd) == realpath.Of(to):
		return fmt.Errorf("oh-my-pi names this folder %s, and would refuse to reopen the chat as %s; move the chat to %s instead", h.Cwd, to, h.Cwd)
	}
	return fmt.Errorf("omp forked the session into %s, not %s", h.Cwd, to)
}

// drop removes the copy, if it is ours: its file, the lock file omp
// keeps beside it (`.<file name>.lock.os`) and the folder of its
// artifacts (the file's path without `.jsonl`), all named from the
// file, never found by a pattern.
func (f fork) drop() {
	if !f.ours() {
		return
	}
	_ = os.Remove(f.file)
	dir, name := filepath.Split(f.file)
	_ = os.Remove(filepath.Join(dir, "."+name+".lock.os"))
	artifacts := strings.TrimSuffix(f.file, ".jsonl")
	if fi, err := os.Lstat(artifacts); err == nil && fi.IsDir() {
		_ = os.RemoveAll(artifacts)
	}
}

// startOneShot starts the user's omp (run's CLI) as a move's one-shot, in
// its own process group, killed whole when ctx ends; Wait ends what it
// left running and says how it failed with the last line of its stderr.
func startOneShot(ctx context.Context, run model.AgentRun, dir string, args []string) (OneShot, error) {
	cmd := exec.CommandContext(ctx, run.CLI, args...) //nolint:gosec // the user's omp, arguments of ours
	cmd.Dir, cmd.Env = dir, run.Env
	procgroup.Bound(cmd)
	stderr := &capped.Head{Max: 16 << 10}
	cmd.Stderr = stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return OneShot{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return OneShot{}, err
	}
	if err := cmd.Start(); err != nil {
		return OneShot{}, err
	}
	return OneShot{In: in, Out: out, Wait: func() error {
		err := cmd.Wait()
		_ = procgroup.Kill(cmd.Process) // what it started, gone with it; the group's id stays its own while it has a process
		if said := lastLine(stderr.String()); err != nil && said != "" {
			return fmt.Errorf("%w: %s", err, secrets.MaskText(said))
		}
		return err
	}}, nil
}

// lastLine is the last line of s with text.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

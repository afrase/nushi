package freehand

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/filelock"
	"github.com/afrase/nushi/internal/realpath"
)

// ForkSession forks a session the bridge's way, as `freehand acp` has no
// fork: it copies the session's folder into a new session in req.Cwd
// (copySession), then loads the copy in Freehand with its replay kept
// from the client, which has the conversation already. This is how a
// Freehand chat moves to another folder (ADR 0014), and how it forks in
// its own: Freehand's own forks (/fork, --resume ID --fork) copy a
// session in its folder only, and its session/load refuses another
// folder. The original is only read. A copy Freehand doesn't load, or
// that doesn't run in req.Cwd once loaded, is removed and the fork fails,
// saying why. A session in the middle of a turn, in this bridge or in
// another Freehand process (turnRuns), isn't copied: its files may be
// half way through it.
func (b *bridge) ForkSession(ctx context.Context, req *acp.ForkSessionRequest) (*acp.ForkSessionResponse, error) {
	sid := string(req.SessionID)
	if err := validateSessionID(sid); err != nil {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Invalid sessionId."}
	}
	if !filepath.IsAbs(req.Cwd) {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "cwd must be an existing absolute directory."}
	}
	if fi, err := os.Stat(req.Cwd); err != nil || !fi.IsDir() {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "cwd must be an existing absolute directory."}
	}
	if s := b.getSession(sid); s != nil {
		s.mu.Lock()
		working := s.busy || s.configuring
		s.mu.Unlock()
		if working {
			return nil, stillWorking()
		}
	}
	if b.turnRuns(sid) {
		return nil, stillWorking()
	}
	child, err := b.childConn()
	if err != nil {
		return nil, err
	}
	id, err := b.copySession(sid, req.Cwd)
	if errors.Is(err, errNoSession) {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Session not found."}
	}
	if err != nil {
		return nil, err
	}
	resp, err := b.loadCopy(ctx, child, id, req)
	if err == nil && b.turnRuns(sid) { // it began while the copy was made
		err = stillWorking()
	}
	if err != nil {
		b.dropCopy(id)
		return nil, err
	}
	return resp, nil
}

// stillWorking is a fork's answer while a turn runs in the session.
func stillWorking() error {
	return &acp.Error{Code: -32000, Message: "Freehand is still working in this chat; fork it once that's done."}
}

// turnRuns says a Freehand process runs a turn in session sid now, this
// bridge's `freehand acp` or another's: a Fork chat's or a move's new
// bridge, a terminal's. Freehand holds an exclusive lock on the session's
// .state/session.lock through each turn, and its own session/load refuses
// a session so locked (docs/facts/freehand.md's Moving a session). The
// lock is looked at, never taken (filelock.Held), so a turn starting
// meanwhile isn't refused. Freehand takes no lock on Windows: there only
// this bridge's turns are seen.
func (b *bridge) turnRuns(sid string) bool {
	return filelock.Held(filepath.Join(b.cfg.Home, "sessions", sid, ".state", "session.lock"))
}

// loadCopy loads the copy id of a session in Freehand, in req.Cwd with
// req's MCP servers, its replay kept from the client, and checks it runs
// there. Freehand quitting under it, the answer says why. On a bridge
// with no other session (Fork chat's and a move's, a new agent of their
// own) the bridge stays up for the answer to be read, as LoadSession's,
// and Nushi ends it. On one with other sessions (a side chat's fork, on
// its chat's agent, which Nushi doesn't end) the bridge ends (watch) with
// why as its last line, as a pick's reload does, so the chat sees its
// agent quit rather than its prompts failing on a Freehand that is gone.
func (b *bridge) loadCopy(ctx context.Context, child *acp.AgentConn, id string, req *acp.ForkSessionRequest) (*acp.ForkSessionResponse, error) {
	s := &openSession{cwd: req.Cwd, mcp: req.MCPServers, suppressReplay: true}
	servers := req.MCPServers
	if servers == nil {
		servers = []acp.MCPServer{} // ACP requires the list
	}
	b.mu.Lock()
	alone := len(b.sessions) == 0
	b.sessions[id] = s
	if alone {
		b.loading++
	}
	b.mu.Unlock()
	resp, err := child.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: acp.SessionID(id), Cwd: req.Cwd, MCPServers: servers})
	if b.quit(child, err) {
		why := b.quitLoading(", so the chat wasn't copied")
		if alone {
			b.warn.Warnf("%s", why)
		} else {
			b.warn.Last(why)
		}
		return nil, &acp.Error{Code: acp.ErrorCodeInternalError, Message: why + "."}
	}
	if alone {
		b.mu.Lock()
		b.loading--
		b.mu.Unlock()
	}
	if err == nil {
		err = b.runsIn(id, req.Cwd)
	}
	if err != nil {
		return nil, err
	}
	native := len(resp.ConfigOptions) > 0
	s.mu.Lock()
	s.suppressReplay, s.nativeConfig = false, native
	s.mu.Unlock()
	opts := resp.ConfigOptions
	if !native {
		opts = b.buildOptions(ctx, id)
	}
	acp.AfterResponse(ctx, func() { b.tellCommands(id) }) // the client learns the id from the answer
	return &acp.ForkSessionResponse{SessionID: acp.SessionID(id), ConfigOptions: opts}, nil
}

// runsIn checks that Freehand's session id, loaded, is in folder: its
// config.json's workdir (where its commands run) and its session.json's
// cwd (where Freehand lists it) are folder's real path.
func (b *bridge) runsIn(id, folder string) error {
	want := realpath.Of(folder)
	cfg := b.readSessionConfig(id)
	if cfg == nil {
		return errors.New("Freehand's copy of the session doesn't read")
	}
	if got := cfg.text("workdir"); realpath.Of(got) != want {
		return fmt.Errorf("Freehand runs the copy of the session in %s, not %s", got, folder)
	}
	root, err := os.OpenRoot(filepath.Join(b.cfg.Home, "sessions"))
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // read only
	raw, _, err := readNoLink(root, filepath.Join(id, "session.json"))
	if err != nil {
		return fmt.Errorf("Freehand's copy of the session: %w", err)
	}
	var info struct {
		Cwd string `json:"cwd"`
	}
	if err := json.Unmarshal(raw, &info); err != nil || realpath.Of(info.Cwd) != want {
		return fmt.Errorf("Freehand lists the copy of the session in %s, not %s", info.Cwd, folder)
	}
	return nil
}

// dropCopy forgets and removes the copy id of a session, which a fork
// that failed made: only that folder in Freehand's sessions, never
// through a link.
func (b *bridge) dropCopy(id string) {
	b.mu.Lock()
	delete(b.sessions, id)
	b.mu.Unlock()
	root, err := os.OpenRoot(filepath.Join(b.cfg.Home, "sessions"))
	if err != nil {
		b.warn.Warnf("couldn't remove the failed copy %s: %v", id, err)
		return
	}
	defer root.Close() //nolint:errcheck // removes inside it only
	if fi, err := root.Lstat(id); err != nil || !fi.IsDir() {
		return
	}
	if err := root.RemoveAll(id); err != nil {
		b.warn.Warnf("couldn't remove the failed copy %s: %v", id, err)
	}
}

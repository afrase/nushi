package ante

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	acp "github.com/afrase/acp-go/unstable"
)

// deadSession is a session whose host died, to be opened again: where.
// mu is held while it opens, so it opens once.
type deadSession struct {
	mu  sync.Mutex
	cwd string
}

// died forgets a session whose host died (not stopped by the bridge: a
// crash, an out-of-memory kill, a line past agentproc.MaxRead), and says
// whether the bridge ends with it. Another session still open (a side
// chat shares its chat's bridge) keeps the bridge for it, and this one
// opens again at its next prompt (live): the client still has it, and
// would otherwise get "no open session" for good. With none left, or
// nothing saved to resume, the bridge ends: the client then sees the
// agent quit and opens the chat again, through session/load, on a new
// bridge (ADR 0030). It runs before the session's turn ends, so a prompt
// the client sends on that answer finds the session to open again. Pi's
// bridge does the same (internal/pi's died).
func (b *bridge) died(s *session) (end bool) {
	saved := b.saved(s.id) // before the lock: it reads the disk
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sessions[s.id] == s {
		delete(b.sessions, s.id)
	}
	if !saved || len(b.sessions) == 0 {
		return true
	}
	b.dead[s.id] = &deadSession{cwd: s.cwd}
	b.warn.Warnf("Ante's host stopped; its session opens again at its next prompt")
	return false
}

// end ends the client's connection once a host died, as died said, its
// last line saying how the host ended (host.stopped): the chat shows it
// as why its agent quit. Serve stops what is left once the connection is
// done.
func (b *bridge) end(stopped error) {
	b.warn.Warnf("%v; no other session is open, so the bridge ends", stopped)
	_ = b.client.Close() // it says nothing that matters: the connection ends either way
}

// saved says Ante has saved session id: its meta.json is a regular file,
// so a resume finds it.
func (b *bridge) saved(id string) bool {
	fi, err := os.Stat(filepath.Join(b.home, "sessions", id, "meta.json"))
	return isSessionID(id) && err == nil && fi.Mode().IsRegular()
}

// live is the open session id, opened again first if its host died
// (died): resumed on a new host, without a replay, as the client shows
// it still.
func (b *bridge) live(ctx context.Context, id acp.SessionID) (*session, error) {
	b.mu.Lock()
	d := b.dead[string(id)]
	b.mu.Unlock()
	if d == nil {
		return b.session(id)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	b.mu.Lock()
	s, current := b.sessions[string(id)], b.dead[string(id)] == d
	b.mu.Unlock()
	if s != nil || !current { // opened meanwhile, or closed
		return b.session(id)
	}
	s, _, err := b.open(ctx, d.cwd, resume(id), reopened)
	if err != nil {
		return nil, err
	}
	if s.id != string(id) {
		s.h.stop(stopGrace)
		<-s.ended
		return nil, fmt.Errorf("session %s opened again as %s", id, s.id)
	}
	b.mu.Lock()
	if b.dead[string(id)] == d {
		delete(b.dead, string(id))
	}
	b.mu.Unlock()
	return s, nil
}

// bury forgets a dead session the client closed or deleted, or loads.
func (b *bridge) bury(id acp.SessionID) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.dead, string(id))
}

// isDead says the session's host died, and its next prompt opens it again.
func (b *bridge) isDead(id acp.SessionID) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dead[string(id)] != nil
}

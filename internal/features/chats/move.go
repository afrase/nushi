package chats

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// Move moves a chat to another folder, or with worktree to a new git
// worktree of folder's repository. A folder in a worktree that's there
// already (another of the repository's worktrees) runs the chat in it,
// as one Nushi didn't make (Found), never removed by Nushi. A chat with
// messages is told where it went with its next prompt. A chat without messages gets a new
// session there. A chat with messages gets a fork of its session there,
// with the folder as its cwd (a new session id, with the whole
// conversation); the original stays in the old folder's history. The
// chat's agent keeps running until the new one is ready, so a move that fails
// leaves the chat where it was, with a notice saying why. A chat without
// messages that leaves the worktree it had removes it, if it holds no work;
// its empty session is deleted, so the chat never had it. A worktree that
// holds work, or one a chat with messages leaves, stays on disk, and
// Delete offers it. A folder inside the chat's worktree keeps it. A chat
// with messages moved onto a published branch takes it as pushed.
func (s *Service) Move(ctx context.Context, chatID, folder string, worktree bool) error { //nolint:gocognit,gocyclo // the cases in its comment, in order
	if err := checkFolder(folder); err != nil {
		return err
	}
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	from, sid, fresh, oldWT, mode, picks := c.record.Folder, c.sid, !c.record.HasMessages, c.record.Worktree, c.record.Mode, c.record.Picks
	// A chat whose reopen failed (its folder gone) has an empty transcript:
	// the moved session is reopened, which replays it.
	replay := !fresh && c.agent == nil && !c.outlived
	switch {
	case c.record.Assistant: // its folder is its home, for good
		err = ErrAssistant
	case c.closedLocked() != nil:
		err = c.closedLocked()
	default: // moving stops the agent, and with it what it runs or asks
		err = c.workingLocked("move the chat")
	}
	if err != nil || from == folder && !worktree {
		c.mu.Unlock()
		return err
	}
	c.beginOpLocked(opMove)
	c.statusChangedLocked()
	c.mu.Unlock()

	var wt *model.Worktree
	switch {
	case worktree:
		wt, folder, err = s.addWorktree(ctx, folder, "", "")
	case oldWT != nil && realpath.Within(folder, oldWT.Path):
		wt = oldWT // still in its worktree
	default:
		wt = s.foundWorktree(ctx, c, folder)
	}
	var o opened
	switch {
	case err != nil:
	case fresh:
		o, err = c.openSession(ctx, "", folder, byLoad, forkCut{})
	default:
		o, err = s.fork(ctx, c, sid, from, folder)
	}
	// A chat with messages moved where its branch is published takes that
	// branch as pushed: the move says the work there is the chat's, so its
	// pull request is found (ADR 0150's amendment of 2026-12-11). One with
	// none is as a new chat opened there, which takes none (ADR 0059's
	// amendment of 2026-11-16); a new worktree's branch isn't published.
	// It's read before the move's save and noted in it, so the app never
	// sees the new folder without it and its first ask finds the PR.
	published := ""
	if err == nil && !fresh && !worktree && s.worktrees != nil {
		published = s.worktrees.PublishedBranch(ctx, folder)
	}
	if err == nil {
		c.mu.Lock()
		// The old agent leaves as any does (what ran on it ends with it), the
		// chat's retiring agent until it has ended; it stops below, once the
		// side chats on it are dropped.
		old := c.disconnectLocked()
		held := c.held // a queue held after a stopped or failed turn stays held, as in load
		// What the new session takes is stored with the move, by the save below.
		s.useLocked(c, o)
		c.held = held
		c.saveLocked(func(s *model.ChatRecord) {
			if !fresh { // an empty session is just dropped, not something the chat had
				s.Earlier = append(s.Earlier, model.AgentSession{ID: s.SessionID, Folder: s.Folder, Agent: s.Agent})
			}
			s.Folder, s.SessionID, s.Worktree, s.Scratch = folder, o.sid, wt, false
			// Back in one it ran in before: it's the chat's own again.
			s.EarlierWorktrees = slices.DeleteFunc(s.EarlierWorktrees, func(e model.Worktree) bool { return wt != nil && e.Path == wt.Path })
			// Told where it is with the next prompt, unless its agent tells the
			// model by itself; a fresh chat's session starts there.
			s.Moved, s.BranchFrom = !fresh && !c.kind.inProcess(), ""
			if published != "" && c.parent == nil {
				notePush(s, published, time.Now())
			}
		})
		c.movedLocked(from)
		var forker Agent // the agent that made the fork, which leaves: the reopen below replays it
		if replay {
			forker = c.disconnectLocked()
		}
		c.mu.Unlock()
		sides := s.dropSides(c) // they ran on the old agent
		if old != nil {
			if fresh {
				if _, err := old.DeleteSession(ctx, &acp.DeleteSessionRequest{SessionID: acp.SessionID(sid)}); err != nil {
					c.log().Warn("deleting the empty session left by the move", "old", sid, "err", err)
				}
			}
			c.stopAgent(old)
		}
		s.later(func() { s.discard(c, sides) }) // discarding outlives the request
		if left := oldWT != nil && wt != oldWT && !oldWT.Found; left && (!fresh || !s.dropWorktree(c, oldWT)) {
			c.mu.Lock()
			c.saveLocked(func(s *model.ChatRecord) { // it stays, with the work in it, until Delete
				s.EarlierWorktrees = append(s.EarlierWorktrees, *oldWT)
			})
			c.mu.Unlock()
		}
		if replay {
			c.stopAgent(forker)
		} else if err := c.reapply(ctx, o.agent, o.sid, mode, picks); err != nil {
			c.log().Warn("mode after moving", "err", err)
		}
	} else if worktree && wt != nil {
		s.dropWorktree(c, wt) // Only this move's new worktree qualifies.
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.noticeLocked(model.NoticeError, "Couldn't move the chat to "+folder+": "+err.Error())
		c.logLocked().Warn("chat not moved", "to", folder, "err", err)
	} else {
		c.logLocked().Info("chat moved", "from", from, "old", sid, "worktree", wt != nil, "published", published != "")
	}
	if !replay || err != nil || !s.beginReopenLocked(c) {
		c.endOpLocked()
	}
	return err
}

// movedLocked names the files the chat's items and queued messages name
// again, now that its folder is no longer from (ADR 0014): each is named
// relative to the folder when inside it, else absolute, as the agent's
// live updates and a replay name them (chat.rel). A move carries no file
// along (a new worktree has only what's committed), so a path the items
// gave relative to from still means that file in from, absolute unless it
// is in the new folder too. A message's files absolute already stay so,
// as no live message's are named again: the uploads among them are known
// by their absolute path in the uploads folder (forks adopt, and pruning
// keeps, only those). The clients are sent each item that changed, and the
// copy of the transcript (ADR 0047) gets the same names, whether copies
// are on or not, as a cut does: a reopen's merge takes the copy's item
// over the replay's, which already names the tool calls' files this way.
func (c *chat) movedLocked(from string) {
	moved := movedNames{
		path: func(p string) string {
			if p == "" {
				return p
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(from, p)
			}
			return c.rel(p)
		},
		file: func(f string) string {
			if f == "" || filepath.IsAbs(f) {
				return f
			}
			return c.rel(filepath.Join(from, f))
		},
	}
	for i := range c.items {
		if it, ok := movedItem(c.items[i], moved); ok {
			c.items[i] = it
			c.publishLocked(it)
		}
	}
	if taken := slices.Clone(c.record.TakenOut); len(taken) > 0 {
		for i := range taken {
			taken[i].Files, _ = movedPaths(taken[i].Files, moved.file)
		}
		c.saveLocked(func(r *model.ChatRecord) { r.TakenOut = taken })
	}
	queued := false
	for i, m := range c.queue {
		if files, ok := movedPaths(m.Files, moved.file); ok {
			c.queue[i].Files, queued = files, true
		}
	}
	if queued {
		c.queueChangedLocked()
	}
	switch {
	case c.copies == nil:
		return
	case c.halting: // being deleted: a write would make the copy again
		c.mirrored = false
		return
	}
	items, err := c.copies.Read(c.id)
	changed := false
	for i := range items {
		if it, ok := movedItem(items[i], moved); ok {
			items[i], changed = it, true
		}
	}
	if err == nil && changed {
		err = c.copies.Replace(c.id, items)
	}
	if err != nil {
		c.logLocked().Warn("transcript copy: files not named after the move", "err", err)
	}
}

// movedNames is how a move names a file again: path a tool call's (Paths,
// Diffs), file a message's (Files).
type movedNames struct {
	path, file func(string) string
}

// movedItem is it with each file it names (a tool call's Paths and Diffs,
// a user message's Files) as moved names it, and whether one changed. It
// shares no slice with it, which snapshots handed out may hold.
func movedItem(it model.Item, moved movedNames) (model.Item, bool) {
	paths, changed := movedPaths(it.Paths, moved.path)
	files, ok := movedPaths(it.Files, moved.file)
	changed = changed || ok
	var diffs []model.FileChange
	for i, d := range it.Diffs {
		path, old := moved.path(d.Path), moved.path(d.OldPath)
		if path == d.Path && old == d.OldPath {
			continue
		}
		if diffs == nil {
			diffs = slices.Clone(it.Diffs)
		}
		diffs[i].Path, diffs[i].OldPath = path, old
	}
	if diffs == nil {
		diffs = it.Diffs
	} else {
		changed = true
	}
	if changed {
		it.Paths, it.Files, it.Diffs = paths, files, diffs
	}
	return it, changed
}

// movedPaths is paths as moved names them, and whether one changed; a
// new slice when one did.
func movedPaths(paths []string, moved func(string) string) ([]string, bool) {
	var out []string
	for i, p := range paths {
		if m := moved(p); m != p {
			if out == nil {
				out = slices.Clone(paths)
			}
			out[i] = m
		}
	}
	if out == nil {
		return paths, false
	}
	return out, true
}

// foundWorktree is the worktree a chat moving to folder runs in when folder
// is in one that isn't its repository's own folder: one Nushi made for the
// chat before it moved out (its own again), else one that was there
// (Found); nil otherwise.
func (s *Service) foundWorktree(ctx context.Context, c *chat, folder string) *model.Worktree {
	c.mu.Lock()
	earlier := slices.Clone(c.record.EarlierWorktrees)
	c.mu.Unlock()
	for _, wt := range earlier {
		if realpath.Within(folder, wt.Path) {
			return &wt
		}
	}
	if s.worktrees == nil {
		return nil
	}
	return s.worktrees.Found(ctx, folder)
}

// fork starts an agent with a fork of session sid, of folder from, in
// folder to: one the harness makes itself (SessionMover), else the
// agent's session/fork, which finds the session wherever it is
// (HarnessInfo.Moves).
func (s *Service) fork(ctx context.Context, c *chat, sid, from, to string) (opened, error) {
	switch {
	case c.kind.mover != nil:
		return s.moveSession(ctx, c, sid, from, to)
	case !c.kind.Moves:
		return opened{}, errors.New("moving this agent's sessions isn't supported")
	}
	return c.openSession(ctx, sid, to, byFork, forkCut{})
}

// moveSession has the harness move session sid from folder from to folder
// to (SessionMover), then starts an agent on the moved session there. A
// session that replays opens with session/load, and its replay goes
// nowhere: until the move is saved the chat knows only the old session's
// id (routeLocked), and its transcript is already the conversation, as
// after the agent's own fork. One that doesn't opens with session/resume
// (opencode's: its load would replay the whole conversation, ADR 0014's
// amendment of 2026-12-11). A moved session that won't open fails the
// move, and what the harness made is removed. The move goes on when ctx
// ends (the app went), as forkSession does: a copy left made would be
// one nobody knows of; the session's load is bounded as a reopen is.
func (s *Service) moveSession(ctx context.Context, c *chat, sid, from, to string) (opened, error) {
	if c.kind.Run == nil {
		return opened{}, errors.New("moving this agent's sessions isn't supported here")
	}
	run, err := c.kind.Run()
	if err != nil {
		return opened{}, err
	}
	ctx = context.WithoutCancel(ctx)
	moved, err := c.kind.mover.MoveSession(ctx, run, sid, from, to) // bounded by the harness
	if err != nil {
		return opened{}, err
	}
	how := byResume
	if moved.Replays {
		how = byLoad
	}
	open, cancel := context.WithTimeout(ctx, reopenTimeout)
	o, err := c.openSession(open, moved.ID, to, how, forkCut{})
	cancel()
	if err != nil {
		if moved.Drop != nil {
			moved.Drop()
		}
		return opened{}, err
	}
	c.log().Info("session moved by the harness", "old", sid, "new", moved.ID)
	return o, nil
}

// inUse reports why automatic cleanup should leave dir in place. A terminal
// counts even if it belongs to c because terminals stay in their folders.
// A read error or an empty Folder field leaves another chat's location
// unknown. Sessions omits unreadable records, and the store caches their
// list until restart, even after a repair on disk.
func (s *Service) inUse(c *chat, dir string) error {
	switch {
	case s.terminals != nil && s.terminals.Within(dir):
		return errors.New("a Nushi terminal uses the worktree")
	case s.servers != nil && s.servers.Within(dir):
		return errors.New("a dev server uses the worktree")
	}
	// Check Unreadable first so Sessions includes any record saved between calls.
	unreadable := len(s.sessions.Unreadable()) > 0
	stored, err := s.sessions.Sessions()
	switch {
	case unreadable || err != nil || slices.ContainsFunc(stored, func(r model.ChatRecord) bool { return r.ID != c.id && r.Folder == "" }):
		return errors.New("cannot verify all stored chat folders")
	case otherWorksIn(stored, c, dir):
		return errors.New("another chat may use the worktree")
	}
	return nil
}

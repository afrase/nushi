package chats

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// stored returns a chat that is listed (not a side chat), without reopening it.
func (s *Service) stored(id string) (*chat, error) {
	c, err := s.lookup(id)
	if err == nil && c.parent != nil {
		return nil, fmt.Errorf("%q is a side chat", id)
	}
	return c, err
}

// listed is stored without reading the chat's items back (find): for what
// changes only its record.
func (s *Service) listed(id string) (*chat, error) {
	c, err := s.find(id)
	if err == nil && c.parent != nil {
		return nil, fmt.Errorf("%q is a side chat", id)
	}
	return c, err
}

// Rename sets the title the user gave a chat, or its agent did as they asked
// (chat_rename), which wins over every other. An empty name goes back to the
// title it would have without one. Either way a title being generated is no
// longer wanted.
func (s *Service) Rename(chatID, name string) error {
	c, err := s.listed(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropTitleLocked()
	c.saveLocked(func(s *model.ChatRecord) { s.Name = strings.TrimSpace(name) })
	return nil
}

// Session is what Nushi keeps of a listed chat, as stored has it: the open
// chat's, or else the stored one's, without opening the chat (its
// transcript isn't read).
func (s *Service) Session(id string) (model.ChatRecord, error) {
	s.mu.Lock()
	c := s.chats[id]
	s.mu.Unlock()
	if c == nil {
		sess, _, err := s.storedSession(id)
		return sess, err
	}
	if c.parent != nil {
		return model.ChatRecord{}, fmt.Errorf("%q is a side chat", id)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.record.Clone(), nil
}

// Archive stops a chat's agent and marks the chat archived, and removes its
// scratch folder if it is empty (clearScratch); its transcript stays
// readable until the daemon restarts, and its side chat is kept
// (sidesLeft). Unarchiving (archived false) reopens it through session/load,
// which replays the transcript, in its scratch folder made again; a side or
// focus chat of the assistant's chat stays archived (errAssistantSide).
func (s *Service) Archive(chatID string, archived bool) error {
	if archived {
		return s.archive(chatID, nil)
	}
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	if err := s.staysArchived(c); err != nil {
		return err
	}
	c.mu.Lock()
	c.unarchiveLocked()
	c.mu.Unlock()
	_, err = s.open(chatID)
	return err
}

// archive is Archive for the user (b nil), or for an agent, whose guard
// (by_agent.go) is asked in the hold that marks the chat.
func (s *Service) archive(chatID string, b *byAgent) error {
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	s.lookOutside(b, chatID)
	c.mu.Lock()
	switch {
	case c.record.Assistant:
		err = ErrAssistant
	case b != nil && c.record.Archived:
		err = errArchivedAlready
	default:
		err = c.mayGoLocked(b)
	}
	if err != nil {
		c.mu.Unlock()
		return err
	}
	c.archiveLocked(b)
	c.mu.Unlock()
	s.putAway(c, b)
	return nil
}

// archiveLocked marks the chat archived and its agent stopping, together:
// nothing from its queue starts before putAway stops the agent.
func (c *chat) archiveLocked(b *byAgent) {
	c.wish, c.stopping, c.archiving = nil, true, true
	c.dropTitleLocked()
	if b != nil {
		c.endedBy = b.From.ID
		if !c.started.IsZero() && !c.stopped { // else the user's own stop winds down
			c.stoppedBy = &b.From
		}
	}
	c.saveLocked(func(r *model.ChatRecord) {
		if !r.Archived {
			r.ArchivedAt = time.Now()
		}
		r.Archived, r.Done, r.Pin = true, false, 0
	})
	c.logLocked().Info("chat archived", "archived", true, "by", b.asker())
}

// unarchiveLocked marks the chat open again: a chat of its own now, no longer
// one Undo brings back (SideOf). It reopens, its replay merged with the copy,
// and what kept its agent from running may be said again.
func (c *chat) unarchiveLocked() {
	if c.record.Archived {
		c.outlived, c.reopenFailed, c.asleep, c.sessionGone = false, false, false, false
	}
	c.saveLocked(func(r *model.ChatRecord) {
		r.Archived, r.ArchivedAt, r.SideOf = false, time.Time{}, nil
	})
	c.logLocked().Info("chat archived", "archived", false)
}

// putAway ends what runs in a chat just marked archived. For an agent's
// archive it also tells the chats that wait on it, and writes who did it.
func (s *Service) putAway(c *chat, b *byAgent) {
	s.stop(c)
	if b != nil {
		c.mu.Lock()
		c.tellLeftLocked()
		if c.record.Archived { // else brought back while its agent stopped
			c.archivedByLocked(b)
		}
		c.mu.Unlock()
	}
	s.clearScratch(c)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.archiving = false
	s.reopenLocked(c) // brought back while its agent stopped
}

// halt stops a chat's agent for good, before the chat goes: for the user
// (b nil), or for an agent whose guard (by_agent.go) is asked in the hold that
// marks the chat going. The chat doesn't reopen until it is forgotten, or
// unhalted if it stays.
func (s *Service) halt(chatID string, b *byAgent) (*chat, error) {
	c, err := s.stored(chatID)
	if err != nil {
		return nil, err
	}
	s.lookOutside(b, chatID)
	c.mu.Lock()
	err = c.mayGoLocked(b)
	if err == nil && c.halting { // a delete, or an archived side chat brought back
		err = errors.New("the chat is already going")
	}
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	c.wish, c.halting = nil, true
	c.dropTitleLocked()
	if b != nil {
		c.endedBy = b.From.ID
	}
	c.mu.Unlock()
	s.stop(c)
	if b != nil {
		c.mu.Lock()
		c.tellLeftLocked()
		c.mu.Unlock()
	}
	return c, nil
}

// forget removes a halted chat's session file and tells the app it's gone.
func (s *Service) forget(c *chat) error {
	if err := s.sessions.DeleteSession(c.id); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.chats, c.id)
	s.mu.Unlock()
	c.disconnect() // an agent started since the halt, if any
	c.mu.Lock()
	defer c.mu.Unlock()
	c.emitLocked(model.Event{ChatID: c.id, Removed: true})
	return nil
}

// sessionOpLocked says the chat is busy with its session, not a turn: it
// reopens, reloads, opens, starts, forks, moves or rewinds. A message
// queues meanwhile, and what would stop the agent waits.
func (c *chat) sessionOpLocked() bool { return c.busyLocked() && c.started.IsZero() }

// stop ends a chat's agent and its side chats (see end), then has the
// agent's history forget the side chats. The queue stays, held: nothing
// from it goes to an agent until the next turn has ended.
func (s *Service) stop(c *chat) {
	sides := s.end(c)
	s.later(func() { s.discard(c, sides) })
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopping = false
	c.held = len(c.queue) > 0
}

// end stops a chat's agent and its side chats, and returns the side chats'
// sessions. A running turn is cancelled first, and the agent gets a few
// seconds to end it; nothing from the queue goes to the agent meanwhile. A
// turn in the daemon's own process isn't cancelled as the daemon stops: its
// history then says it was cut off, not that the user stopped it, and it
// can go on. Such a turn, or one that didn't end in time, ends with its
// agent, and is waited for then: its end saves the chat's record, which
// nothing may do once Close has returned.
func (s *Service) end(c *chat) []string {
	c.mu.Lock()
	c.stopping = true
	done, running := c.done, !c.started.IsZero()
	cutOff := c.kind.inProcess() && s.ending()
	var err error
	if !cutOff {
		err = c.cancelLocked()
	}
	c.mu.Unlock()
	ended := func() {
		if running {
			select {
			case <-done:
			case <-time.After(s.timing.stopGrace()):
			}
		}
	}
	if err == nil && !cutOff {
		ended()
	}
	sides := s.dropSides(c)
	c.disconnect()
	ended()
	// The turn's end holds the lock from before done until it has saved.
	c.mu.Lock()
	c.dropRunsLocked("The chat closed before its turn.", false) // no agent takes it now
	c.mu.Unlock()
	return sides
}

// dropSides forgets a chat's side chats, whose agent is about to stop, and
// returns their session ids, for discard once it has.
func (s *Service) dropSides(c *chat) []string {
	c.mu.Lock()
	sides := slices.Collect(maps.Values(c.sides))
	clear(c.sides)
	c.mu.Unlock()
	var ids []string
	s.mu.Lock()
	for _, side := range sides {
		delete(s.chats, side.id)
		ids = append(ids, side.id)
	}
	s.mu.Unlock()
	for _, side := range sides {
		side.mu.Lock()
		side.agent = nil                                             // what still follows it (a background command) stops
		side.stopping = true                                         // Nushi stops its turn with the agent: stopped, not failed
		side.emitLocked(model.Event{ChatID: side.id, Removed: true}) // for the app showing it
		side.mu.Unlock()
	}
	return s.sidesLeft(c, sides, ids)
}

// discard has a new agent delete sessions nobody will see again (side
// chats, throwaway forks) from its history, once the agent they ran on has
// stopped: one that still runs would write a little of a session back as it
// ends it (see model.HarnessInfo.Redelete). The chat then forgets them.
// Close cancels it: the chat's record keeps them for its next open. Of a chat
// being deleted they are Delete's alone (historyOf), as two agents deleting one
// session at once can find it in use.
//
//nolint:contextcheck // runs on its own, after the request that let the sessions go
func (s *Service) discard(c *chat, ids []string) {
	c.mu.Lock()
	going := c.halting && !c.switched // an agent switch leaves c halting for good
	c.mu.Unlock()
	if len(ids) == 0 || going {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	if err := s.deleteHistory(ctx, c, ids); err != nil {
		c.log().Warn("deleting thrown-away sessions", "sessions", strings.Join(ids, ","), "err", err)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.throwawayLocked(ids, true)
}

// throwawayLocked adds sessions the agent forked from the chat that nobody
// will see again to the chat's record of them (once each: a fork is written
// ahead, then again if its delete fails), or with deleted takes them out of
// it (model.ChatRecord.Throwaway).
// Not while the chat is being deleted: its file may be gone, and Delete
// deletes them anyway.
func (c *chat) throwawayLocked(ids []string, deleted bool) {
	if c.halting {
		return
	}
	c.saveLocked(func(s *model.ChatRecord) {
		unkept(s, ids)
		if deleted {
			s.Throwaway = slices.DeleteFunc(s.Throwaway, func(id string) bool { return slices.Contains(ids, id) })
		} else {
			for _, id := range ids {
				if !slices.Contains(s.Throwaway, id) {
					s.Throwaway = append(s.Throwaway, id)
				}
			}
		}
		if len(s.Throwaway) == 0 {
			s.Throwaway = nil
		}
	})
}

// Folder returns the folder a chat runs in (in its worktree, for a worktree
// chat), for a terminal or a command to start in: a scratch folder removed
// while the chat was archived is made again. An archived chat has none to
// work in.
func (s *Service) Folder(chatID string) (string, error) {
	sess, err := s.Session(chatID)
	if err != nil {
		return "", err
	}
	if sess.Archived {
		return "", errors.New("the chat is archived")
	}
	return sess.Folder, s.scratchBack(sess.Folder)
}

// Roots returns the folders a chat's files are named in: its folder and,
// for a worktree chat, the worktree (the folder may be inside it).
func (s *Service) Roots(chatID string) ([]string, error) {
	c, err := s.find(chatID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rootsLocked(), nil
}

// rootsLocked is the chat's folder and its worktree, when that's another.
func (c *chat) rootsLocked() []string {
	roots := []string{c.record.Folder}
	if wt := c.record.Worktree; wt != nil && wt.Path != c.record.Folder {
		roots = append(roots, wt.Path)
	}
	return roots
}

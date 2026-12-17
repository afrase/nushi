package chats

import (
	"context"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// A focus chat is a side chat of the assistant's chat on one item of its
// To do list (ADR 0168's amendment for To do): unlike a side chat, a
// fresh session of the chat's agent in its home, not a fork, so it needs
// no fork from the agent and starts from the home's instruction files,
// not the main conversation. Its record names the item's note (Todo) and
// is titled "To do: <the item>"; it is kept, closed, archived and brought
// back as any side chat is, those two carried along. The assistant
// decides which to open (its focus.go); the chats open it.

// focusTitle is a focus chat's title for the item text.
func focusTitle(text string) string { return "To do: " + text }

// OpenFocus opens a focus chat beside the assistant's chat chatID for the
// item whose note is note and whose text is text, and returns its id: a
// side chat on a fresh session of the chat's agent, in the chat's mode
// and picks as any side chat starts. An asleep chat is woken first.
// Refused (errOtherSide) while the chat has a side chat open or kept,
// this item's focus chat too: SideNow finds that one.
func (s *Service) OpenFocus(ctx context.Context, chatID, note, text string) (string, error) {
	if err := s.onlyAssistant(chatID); err != nil {
		return "", err
	}
	p, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	kept := p.record.Side != nil
	p.mu.Unlock()
	if kept {
		return "", errOtherSide
	}
	return s.openSide(ctx, p, &sideSource{fresh: true, todo: note, title: focusTitle(text)})
}

// SideNow is the assistant's chat's side chat, open or kept, and its
// item's note when it is a focus chat: a kept one not open is brought
// back first, as Fork does (keptSideAsked). "" when the chat has none.
func (s *Service) SideNow(ctx context.Context, chatID string) (id, todo string, err error) {
	if err := s.onlyAssistant(chatID); err != nil {
		return "", "", err
	}
	p, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return "", "", err
	}
	id, ok, err := s.keptSideAsked(ctx, p)
	if !ok || err != nil {
		return "", "", err
	}
	s.mu.Lock()
	side := s.chats[id]
	s.mu.Unlock()
	if side == nil {
		return "", "", nil
	}
	side.mu.Lock()
	defer side.mu.Unlock()
	return id, side.record.Todo, nil
}

// sideSession is a side chat's new session on agent: a fork of sid, or
// with fresh a new session in folder. Either goes on when ctx ends (the
// app went), as a fork does: a session the agent made would be one
// nobody knows of.
func (c *chat) sideSession(ctx context.Context, agent Agent, sid, folder string, fresh bool) (string, []model.ConfigOption, error) {
	if !fresh {
		return c.forkSessionWith(ctx, agent, sid, folder, nil, c.sideMCPServers())
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	return c.newSessionWith(ctx, agent, folder, c.sideMCPServers())
}

// ArchivedFocus is, by item note, the newest archived focus chat of the
// assistant's chat chatID: the ones its × archived, which bring their
// item's conversation back (RestoreSide). A store that can't be read
// gives what it read.
func (s *Service) ArchivedFocus(chatID string) map[string]string {
	stored, _ := s.sessions.Sessions() // the records it could read
	newest := map[string]model.ChatRecord{}
	for _, r := range stored {
		if !r.Archived || r.Todo == "" || r.SideOf == nil || r.SideOf.Chat != chatID {
			continue
		}
		if was, ok := newest[r.Todo]; !ok || archivedAt(r).After(archivedAt(was)) {
			newest[r.Todo] = r
		}
	}
	out := make(map[string]string, len(newest))
	for note, r := range newest {
		out[note] = r.ID
	}
	return out
}

// archivedAt is when r was archived, or made for a record from before
// that was kept.
func archivedAt(r model.ChatRecord) time.Time {
	if r.ArchivedAt.IsZero() {
		return r.Created
	}
	return r.ArchivedAt
}

// A focus chat may be left working on its item, on the user's word, as
// the window closes: once no app has followed for the side chats' grace, one with a
// turn running stays open until that turn ends, and is closed then, kept
// as any side chat is (sideIdle), unless an app follows again by then.

// focusRuns says c is a focus chat with a turn running, marking it to be
// closed as that turn ends.
func (c *chat) focusRuns() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.record.Todo == "" || c.parent == nil || !c.busyLocked() {
		return false
	}
	c.idleAtEnd = true
	c.logLocked().Info("focus chat left open until its turn ends", "why", "no app follows")
	return true
}

// idleAfterTurnLocked closes the focus chat whose turn just ended, when it
// was left open for that turn and still no app follows.
func (c *chat) idleAfterTurnLocked() {
	if !c.idleAtEnd {
		return
	}
	c.idleAtEnd = false
	s, id := c.svc, c.id
	s.later(func() {
		if s.Followers() == 0 {
			s.sideIdle(id)
		}
	})
}

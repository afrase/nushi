package chats

import (
	"cmp"
	"errors"

	"github.com/afrase/nushi/internal/model"
)

// A chat's own agent may ask to archive the chat (ADR 0174). It asks in a
// turn, which the archive would cut short, so it is a wish: looked at once,
// as that turn ends. A turn that ended as done has the chat archived, if the
// guard still finds nothing that holds it. A failed or stopped turn drops the
// wish, as does one that a limit or a refusal cut off, and any message of the
// user's, as they go on with the chat; none of them says a word. A background
// task that ended just before may still get the agent's answer, in a turn of its
// own (answering.go): the wish then stands until that has ended or none came.
// It is in memory only.

// archiveWish is a chat's wish to be archived as its turn ends, with stop
// whatever runs or waits there then.
type archiveWish struct{ stop bool }

// errWishDropped is the wish gone before it was carried out: the user wrote,
// or another turn began. Nobody is told.
var errWishDropped = errors.New("the chat's wish to be archived was dropped")

// ArchiveAtTurnEnd has the chat archived once the turn it asks in has ended.
// What holds it besides that turn is said now, unless stop is true.
func (s *Service) ArchiveAtTurnEnd(chatID string, stop bool) error {
	c, err := s.find(chatID)
	if err != nil {
		return err
	}
	var outside string
	if !stop {
		outside = s.outsideHold(chatID)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.record.Assistant || c.parent != nil:
		return ErrAssistant
	case c.record.Archived:
		return errArchivedAlready
	case c.halting:
		return errGoing
	case c.started.IsZero() && (!c.ownTurn || !c.kind.tellsOwnEnd()):
		return stays("it can't be told when this turn ends")
	}
	if why := cmp.Or(c.holdBesideTurnLocked("it"), outside); why != "" && !stop {
		return stays(why)
	}
	c.wish = &archiveWish{stop: stop}
	return nil
}

// wishedLocked carries out the wish made in the turn that has just ended so.
// With stop the chat is archived in this same hold, before the queue could
// start another turn. Else the guard runs, first for what the lock covers:
// what it finds the user is told, as the agent's turn is over.
func (c *chat) wishedLocked(end model.TurnEnd) {
	w := c.wish
	if w == nil {
		return
	}
	c.wish = nil
	if end != model.TurnDone || c.record.Archived || c.halting || c.stopping {
		return
	}
	s := c.svc
	b := &byAgent{From: model.FromChat{ID: c.id}, Stop: w.stop}
	if w.stop {
		c.archiveLocked(b)
		s.inBackground("archiving a chat", func() { s.putAway(c, b) })
		return
	}
	why := c.holdBesideTurnLocked("it")
	if c.ownTold && !c.promptTold { // the agent goes straight on (goesOnLocked)
		why = "it is working"
	}
	if why != "" {
		c.notArchivedLocked(why)
		return
	}
	c.wish, b.wish = w, w // it still stands while the terminals are looked at
	if c.answeringLocked() && c.kind.tellsOwnEnd() {
		return // looked at again as the agent's answer has ended, or none came (answering.go)
	}
	s.inBackground("archiving a chat", func() {
		err := s.archive(c.id, b)
		if err == nil {
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.wish != w {
			return
		}
		c.wish = nil
		if h, ok := errors.AsType[*model.ChatHeldError](err); ok {
			c.notArchivedLocked(h.Why)
		}
	})
}

// notArchivedLocked says in the chat why it stayed open after all.
func (c *chat) notArchivedLocked(why string) {
	c.noticeLocked(model.NoticeAgent, "Not archived: "+why+".")
	c.copyLocked(true)
}

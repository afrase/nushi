package chats

import (
	"errors"

	"github.com/afrase/nushi/internal/model"
)

// The assistant's chat goes on in a fresh session where another chat
// would stop at a notice (ADR 0168, ADR 0032's amendment of 2026-12-13):
// while the assistant is on, a reopen that failed rolls the chat at once,
// for whatever reason, unless a fresh session can't mend it either (the
// agent isn't ready, or wants signing in: the notice says what helps).
// The messages that waited on the reopen then go to the new session, as
// a reopen sends them, and its notice goes with the old session
// (useLocked), so the chat shows no seam. A roll that fails leaves the
// notice as it was. One roll per failure: nothing begins another while
// it runs, and a failed roll begins none. A prompt that fails while one
// runs (the messages it sent are answered before the assistant has
// heard the roll's end) is mended once it ends, as it would have been
// a moment later.
//
// A user's prompt whose turn failed (TurnFailed, not a stop, a refusal or
// a limit) before any tool call rolls the chat the same way, and goes
// again, unchanged, to the new session, once: its turn did nothing the
// agent could have acted on, so sending it again repeats nothing. One
// that made a tool call may have acted, and a schedule's run has its own
// retry (the scheduler's), so neither goes again here.

// mendsLocked says a failure of chat c may roll it: it is the assistant's
// chat, the assistant is on, the service isn't ending, and no roll after
// a failure is under way.
func (s *Service) mendsLocked(c *chat) bool {
	return s.mendableLocked(c) && !c.mending
}

// mendableLocked is mendsLocked but for a roll after a failure under
// way.
func (s *Service) mendableLocked(c *chat) bool {
	return c.record.Assistant && c.parent == nil && s.assistantShown.Load() && !s.ending() && !c.halting
}

// mendWant is a failed prompt to mend once the roll under way ends: the
// user message to send again and the turn's notice.
type mendWant struct{ again, failed string }

// mendReopenLocked rolls the assistant's chat whose reopen just failed
// with err (its notice said so), once, in the background.
func (s *Service) mendReopenLocked(c *chat, err error) {
	if !s.mendsLocked(c) || authRequired(err) {
		return
	}
	if f := c.failureLocked(); f != nil && (f.Status == model.NoticeNotReady || wantsSignIn(*f)) {
		return
	}
	s.mendLater(c, "", "")
}

// mendTurnLocked rolls the assistant's chat whose turn just failed with
// err, its notice failed, and sends its prompt again, when the turn was a
// user's prompt that made no tool call and wasn't itself sent again, and a
// fresh session may do better: it has the same key, address and picked model, and
// the message is the same.
// One that failed while a roll after a failure runs waits for its end (mend).
func (s *Service) mendTurnLocked(c *chat, err error, failed string) {
	if !s.mendableLocked(c) || authRequired(err) || c.kind.ready() != nil || c.actedLocked() || c.turnFrom >= len(c.items) {
		return
	}
	if _, ok := errors.AsType[AtConnection](err); ok || c.noModelLocked() {
		return
	}
	if _, ok := errors.AsType[AtMessage](err); ok {
		return
	}
	it := c.items[c.turnFrom]
	if it.Kind != model.UserMessage || it.Scheduled != "" || it.FromChat != nil || it.ID == c.again || it.ToSubagent != "" || it.ToSubagentName != "" {
		return
	}
	if c.mending {
		c.mendNext = &mendWant{again: it.ID, failed: failed}
		return
	}
	s.mendLater(c, it.ID, failed)
}

// mendLater begins the roll after a failure in the background, with the
// user message again to send again once it rolled, and the turn's notice
// failed to take out then ("" for none).
func (s *Service) mendLater(c *chat, again, failed string) {
	c.mending = true
	if !s.later(func() { s.mend(c, again, failed) }) {
		c.mending = false
	}
}

// mend rolls the assistant's chat after a failure (Roll: it waits for
// the reopen under way to end). A prompt that failed meanwhile is mended
// next, in place of again: the chat moved on past it. One a later turn
// followed is left with its notice.
//
//nolint:contextcheck // the roll runs on the service's life, not a request's
func (s *Service) mend(c *chat, again, failed string) {
	err := s.Roll(s.ctx, c.id)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mending = false
	if next := c.mendNext; next != nil {
		c.mendNext = nil
		c.logLocked().Info("chat rolled after a failure, then another failed", "rolled", err == nil)
		// Unless a turn began since that one failed: the chat moved on.
		if s.mendsLocked(c) && c.indexLocked(next.again) == c.turnFrom {
			s.mendLater(c, next.again, next.failed)
		}
		return
	}
	if err != nil {
		c.logLocked().Warn("chat not rolled after a failure", "err", err)
		return
	}
	c.logLocked().Info("chat rolled after a failure", "again", again != "")
	if again != "" {
		c.againLocked(again, failed)
	}
}

// againLocked sends the user message id again as the next turn, in the
// session the chat just rolled to, unless something began meanwhile (a
// message the user sent, a schedule's run): that goes on, and the failed
// turn's notice stays. The message stays where it is in the transcript,
// the turn's first item again; once it has gone, the notice goes.
func (c *chat) againLocked(id, failed string) {
	i := c.indexLocked(id)
	if i < 0 || c.agent == nil || c.closedLocked() != nil || c.busyLocked() || c.waitsLocked() || c.ownTurn || c.stopping {
		c.logLocked().Info("failed prompt not sent again", "why", "the chat moved on")
		return
	}
	m := messageOf(c.items[i])
	images, err := c.imagesWithBytes(m.Images)
	if err != nil {
		c.logLocked().Warn("failed prompt not sent again", "err", err)
		return
	}
	m.Images = images
	if c.kind.inProcess() {
		m.ID = id // as the item has it, which begins a turn now
		c.items[i].Steered, c.items[i].Rewindable = false, c.rewindsInPlace()
		c.publishLocked(c.items[i])
	}
	c.again = id
	c.startLocked(c.blocks(m))
	c.turnFrom = c.indexLocked(id)
	c.unsendLocked(failed)
}

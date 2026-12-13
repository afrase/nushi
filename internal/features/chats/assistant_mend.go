package chats

import (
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
// it runs, and a failed roll begins none.

// mendsLocked says a failure of chat c may roll it: it is the assistant's
// chat, the assistant is on, the service isn't ending, and no roll after
// a failure is under way.
func (s *Service) mendsLocked(c *chat) bool {
	return c.record.Assistant && c.parent == nil && s.assistantShown.Load() && !s.ending() && !c.mending && !c.halting
}

// mendReopenLocked rolls the assistant's chat whose reopen just failed
// with err (its notice said so), once, in the background.
func (s *Service) mendReopenLocked(c *chat, err error) {
	if !s.mendsLocked(c) || authRequired(err) {
		return
	}
	if f := c.failureLocked(); f != nil && (f.Status == model.NoticeNotReady || wantsSignIn(*f)) {
		return
	}
	c.mending = true
	if !s.later(func() { s.mend(c) }) {
		c.mending = false
	}
}

// mend rolls the assistant's chat after a failure (Roll: it waits for
// the reopen under way to end).
//
//nolint:contextcheck // the roll runs on the service's life, not a request's
func (s *Service) mend(c *chat) {
	err := s.Roll(s.ctx, c.id)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mending = false
	if err != nil {
		c.logLocked().Warn("chat not rolled after a failure", "err", err)
		return
	}
	c.logLocked().Info("chat rolled after a failure")
}

package chats

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/afrase/nushi/internal/model"
)

// An agent archives, brings back and deletes chats (ADR 0174) by the same
// Archive and Delete the user's own go through. The one difference is the
// guard: the user sees what runs in a chat, or reads it in a dialog, and an
// agent doesn't, so a chat where something runs or waits is left alone and
// the answer says why. With Stop it ends, as it does for the user. The guard
// runs under the chat's lock right before the chat goes, so a message sent
// meanwhile either is seen or finds the chat archived.

// byAgent is an agent's archive or delete of one chat; nil is the user's own,
// which nothing holds but a step on the chat's session.
type byAgent struct {
	model.ByAgent

	// outside is what holds the chat that its own lock doesn't cover
	// (lookOutside).
	outside string
	// files is how many files a delete took with the scratch folder.
	files int
	// wish is the chat's own, asked for in the turn that has ended
	// (self_archive.go): it must still stand.
	wish *archiveWish
}

// asker is the chat that asked, for the log, which has ids and no titles; ""
// for the user.
func (b *byAgent) asker() string {
	if b == nil {
		return ""
	}
	return b.From.ID
}

func stays(why string) error { return &model.ChatHeldError{Why: why} }

// Words for an agent of what no Stop goes past, or of a chat that is so
// already.
var (
	errArchivedAlready = stays("it is archived already")
	errOpenAlready     = stays("it is open already")
	errGoing           = stays("it is being deleted")
	errSideStays       = stays("a side chat of the assistant's chat stays archived")
)

// lookOutside notes what holds the chat beside itself: a program in its
// terminal, or another chat it waits to hear from. It looks up processes and
// takes the other chats' locks, so it comes just before the chat's own lock.
func (s *Service) lookOutside(b *byAgent, chatID string) {
	if b == nil || b.Stop {
		return
	}
	b.outside = s.outsideHold(chatID)
}

func (s *Service) outsideHold(chatID string) string {
	if s.terminals != nil {
		for _, h := range s.terminals.Running() {
			if h.ChatID == chatID {
				return "its terminal runs " + fromTitle(strings.TrimPrefix(h.Why, "running "))
			}
		}
	}
	for _, o := range s.openChats() {
		if o.id == chatID || o.parent != nil {
			continue
		}
		o.mu.Lock()
		owes, name := o.owesLocked(chatID), o.nameLocked()
		o.mu.Unlock()
		if owes {
			return "it waits to hear from " + quoted(name)
		}
	}
	return ""
}

// owesLocked says chat id sent this one a message, and asked to be told when
// its turn ends, which it hasn't been. The second word on work that goes on in
// the background isn't owed: it may never come (ended_turn.go).
func (c *chat) owesLocked(id string) bool {
	owed := func(r *promptRun) bool {
		return r != nil && r.from != nil && r.from.Notify && r.from.From.Ended == "" && r.from.From.ID == id
	}
	if owed(c.turnRun) || owed(c.steered.out) || slices.ContainsFunc(c.steered.taken, owed) || slices.ContainsFunc(c.ended, func(e *endedTurn) bool { return !e.told && e.to == id }) {
		return true
	}
	for _, r := range c.runs {
		if owed(r) {
			return true
		}
	}
	return false
}

// quoted is a chat's title in a sentence.
func quoted(title string) string {
	return "“" + cmp.Or(fromTitle(title), "a chat without a title") + "”"
}

// mayGoLocked says why the chat can't be archived or deleted now: a step on
// its session, for anyone, and for an agent (b) all the guard holds by.
func (c *chat) mayGoLocked(b *byAgent) error {
	c.yieldAheadLocked()
	switch {
	case c.sessionOpLocked() && b == nil:
		return c.sessionOpErrLocked()
	case c.sessionOpLocked():
		return c.stillHeldLocked()
	case b == nil:
		return nil
	case b.wish != nil && c.wish != b.wish:
		return errWishDropped
	case c.halting:
		return errGoing
	case b.Stop:
		return nil
	}
	if why := cmp.Or(c.holdWordsLocked("it"), b.outside); why != "" {
		return stays(why)
	}
	return nil
}

// stillHeldLocked is sessionOpErrLocked in words for an agent.
func (c *chat) stillHeldLocked() error {
	return stays("it is still " + c.op.doing() + "; try again in a moment")
}

// holdWordsLocked is what runs or waits in the chat, or "", in words for an agent
// that calls it who.
func (c *chat) holdWordsLocked(who string) string {
	switch {
	case c.waitsLocked():
		return who + " waits for the user"
	case c.worksLocked():
		return who + " is working"
	}
	return c.holdBesideTurnLocked(who)
}

// holdBesideTurnLocked is holdWordsLocked but for the turn itself. The items of
// a chat with no agent can show background work that ended with one long ago,
// so there none counts (holdsRestartLocked).
func (c *chat) holdBesideTurnLocked(who string) string {
	for _, m := range c.queue { // the user's first
		if !c.isRunLocked(m.ID) {
			return "a message of the user's waits in " + who
		}
	}
	if len(c.queue) > 0 {
		r := c.runs[c.queue[0].ID]
		if r.scheduled() {
			return "a message of the schedule " + quoted(r.name) + " waits in " + who
		}
		return "a message from " + quoted(r.from.From.Title) + " waits in " + who
	}
	for _, id := range slices.Sorted(maps.Keys(c.sides)) {
		side := c.sides[id]
		side.mu.Lock()
		why := side.holdWordsLocked("its side chat")
		side.mu.Unlock()
		if why != "" {
			return why
		}
	}
	if c.agent == nil || len(c.backgroundWorkLocked()) == 0 {
		return ""
	}
	return who + " runs " + fromTitle(c.inBackgroundLocked())
}

// ArchiveBy archives a chat for an agent, unless something holds it
// (model.ChatHeldError), and says so in the chat. The chats that wait to hear
// of a turn it stopped are told that it failed, but not the one that asked.
func (s *Service) ArchiveBy(chatID string, by model.ByAgent) error {
	return s.archive(chatID, &byAgent{ByAgent: by})
}

// tellLeftLocked tells every chat still waiting to hear of a turn here, as
// the chat an agent archived or deletes runs nothing more that could settle. A
// turn that didn't heed the stop may not have ended here yet, though its agent
// is gone: its run ends now, while who stopped it is known.
func (c *chat) tellLeftLocked() {
	if !c.started.IsZero() || c.turnRun != nil {
		c.runEndLocked(model.ScheduledEnd{End: model.TurnStopped, Acted: c.actedLocked()})
	}
	if r := c.steered.out; r != nil {
		c.lateLocked(r)
		r.over = true
	}
	c.tellAllLocked()
	c.endedBy = ""
}

// archivedByLocked writes who archived the chat into it, and lets go of what
// was read back for that.
func (c *chat) archivedByLocked(b *byAgent) {
	line := "Archived by its agent as the turn ended."
	if b.From.ID != c.id {
		line = "Archived by " + quoted(b.From.Title) + "."
	}
	c.noticeLocked(model.NoticeAgent, line)
	c.copyLocked(true)
	c.letGoLocked()
}

// BringBack unarchives a chat for an agent. It comes back asleep where it can
// (its transcript has a copy, and its agent can reopen the session),
// so bringing back twenty chats starts no twenty agents. Else it reopens, as
// the user's Unarchive has it. One that is open, and would go as its turn ends
// (self_archive.go), stays.
func (s *Service) BringBack(chatID string) error {
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	if err := s.staysArchived(c); errors.Is(err, errAssistantSide) {
		return errSideStays
	} else if err != nil {
		return err
	}
	copied := s.copies != nil && s.copies.Has(chatID)
	c.mu.Lock()
	switch {
	case c.halting:
		err = errGoing
	case !c.record.Archived && c.wish != nil:
		c.wish = nil
		c.mu.Unlock()
		return nil
	case !c.record.Archived:
		err = errOpenAlready
	}
	if err != nil {
		c.mu.Unlock()
		return err
	}
	c.unarchiveLocked()
	if copied && c.writesCopyLocked() && !c.kind.noLoad.Load() {
		c.asleep = true
		c.statusChangedLocked()
		c.letGoLocked()
	}
	c.mu.Unlock()
	_, err = s.open(chatID)
	return err
}

// SayInCode writes text into the chat when its agent calls Nushi's tools from
// code of its own (MCPInCode: Freehand, OpenCode): its call shows as a plain
// command there, so nothing else says what it did.
func (s *Service) SayInCode(chatID, text string) {
	c, err := s.find(chatID)
	if err != nil || !c.kind.MCPInCode {
		return
	}
	if err := s.AddNotice(chatID, model.NoticeAgent, text); err != nil {
		c.log().Warn("what an agent's tool did isn't said", "err", err)
	}
}

// inBackground runs f as work Close waits for (later). A panic in it is
// logged and ends f alone, not the daemon with every chat.
func (s *Service) inBackground(what string, f func()) {
	s.later(func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic", "in", what, "err", fmt.Sprint(r))
			}
		}()
		f()
	})
}

package chats

import (
	"context"
	"errors"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// The assistant's chat is one record whose agent sessions roll under it
// (ADR 0168): a roll opens a fresh session in the home, on the chat's
// agent, in its mode and picks, keeps the old one in Earlier and closes
// it, as Rewind to the first message does. Every item stays, and nothing
// in the transcript says so. The assistant decides when (Rolls); the
// chats roll.

// Rolls is the assistant's say over its chat's sessions. The chats call
// it only without a chat's lock held, and it never calls the chats back
// from these.
type Rolls interface {
	// RollFirst says a prompt to chatID rolls it first: a roll is pending,
	// and the chat is asleep or quiet long enough. A read that takes no
	// lock.
	RollFirst(chatID string, asleep bool) bool
	// PrepareRoll readies the home for chatID's roll: its missing starter
	// files and the new AGENTS.md. restore undoes the latter, for a roll
	// that failed.
	PrepareRoll(chatID string) (restore func(), err error)
	// Rolled says how chatID's roll went: nil, done.
	Rolled(chatID string, err error)
}

// UseRolls gives the chats the assistant's say over its chat's rolls, at
// startup, before any prompt.
func (s *Service) UseRolls(r Rolls) { s.rolls = r }

// rollStart is a roll begun: what the new session needs, taken under the
// lock.
type rollStart struct {
	agent       Agent // nil: none runs (asleep, its session gone, its reopen failed)
	sid, folder string
	retiring    Agent // the agent that last left it, to have ended before another starts (retire)
	woke        bool  // it was asleep: what its reopen would do on success, the roll does
}

// Roll rolls the assistant's chat to a fresh session now. A running turn
// refuses it; a reopen is waited for, till ctx ends. Without a running
// agent (asleep, its session gone, its home gone), a new agent opens the
// fresh session: an asleep chat's old session isn't replayed first, only
// to be closed. If that fails, the chat keeps its session, the home's
// AGENTS.md is put back (PrepareRoll's restore), and the roll stays the
// assistant's to try again (Rolled).
func (s *Service) Roll(ctx context.Context, chatID string) error {
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	assistant := c.record.Assistant
	c.mu.Unlock()
	if !assistant {
		return errors.New("only the assistant's chat rolls")
	}
	r, err := s.beginRoll(ctx, c)
	if err != nil {
		return err
	}
	restore := func() {}
	if s.rolls != nil {
		if restore, err = s.rolls.PrepareRoll(chatID); err != nil {
			c.mu.Lock()
			c.endOpLocked()
			c.mu.Unlock()
			s.rolls.Rolled(chatID, err)
			return err
		}
	}
	if err = c.roll(ctx, r); err != nil {
		restore()
	}
	if s.rolls != nil {
		s.rolls.Rolled(chatID, err)
	}
	return err
}

// beginRoll waits for the chat to be done with a reopen, or with putting
// the option changes that waited on its session (a failed turn's mend
// meets those), then holds it for the roll (opRoll), an asleep chat
// woken with no reopen: its items back, its agent left to the roll to
// start. What a roll would cut short (a turn, a question
// waiting, work in the background, another step on its session) refuses
// it: waiting out a turn would hold the prompt, Send now or tick that
// asked for the roll for as long as the turn runs, and the roll would
// miss the turn's own talk in AGENTS.md. The next quiet point rolls.
func (s *Service) beginRoll(ctx context.Context, c *chat) (rollStart, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if err := c.closedLocked(); err != nil {
			return rollStart{}, err
		}
		if s.resting.Load() {
			return rollStart{}, ErrRestarting
		}
		var wait <-chan struct{}
		if c.op == opReopen || c.op == opReload || c.op == opApply {
			wait = c.woke
		}
		if wait == nil { // none to wait out: workingLocked refuses a turn or another step
			break
		}
		c.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			c.mu.Lock() // the deferred unlock's
			return rollStart{}, ctx.Err()
		}
		c.mu.Lock()
	}
	if err := c.workingLocked("roll the chat"); err != nil {
		return rollStart{}, err
	}
	woke := c.asleep
	if woke {
		c.wantedLocked()
		c.asleep, c.reopenFailed = false, false
		c.itemsBackLocked()
		c.logLocked().Info("chat waking", "for", "roll")
	}
	c.beginOpLocked(opRoll)
	c.statusChangedLocked()
	return rollStart{agent: c.agent, sid: c.sid, folder: c.record.Folder, retiring: c.retiring, woke: woke}, nil
}

// roll does the roll beginRoll began: a fresh session, on the running
// agent or a new one, the old one kept in Earlier and closed.
func (c *chat) roll(ctx context.Context, r rollStart) error {
	// The new session is the chat's to keep, even if the caller went.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	var o opened
	var err error
	if r.agent == nil {
		if err = c.retire(ctx, r.retiring); err == nil {
			o, err = c.openSession(ctx, "", r.folder, byLoad, forkCut{})
		}
	} else {
		o.agent = r.agent
		o.sid, o.config, err = c.newSession(ctx, r.agent, r.folder)
	}
	c.mu.Lock()
	if err == nil && r.agent != nil && c.agent != r.agent {
		c.throwawayLocked([]string{o.sid}, false) // made, then not used: Delete deletes it
		err = errors.New("the agent quit")
	}
	if err != nil {
		c.endOpLocked()
		c.mu.Unlock()
		c.log().Warn("chat not rolled", "err", err)
		return err
	}
	if r.agent == nil {
		if c.svc.useLocked(c, o) {
			c.storeLocked()
		}
		c.sessionGone = false
	} else {
		c.sid, c.config, c.reapplying = o.sid, o.config, true
		c.emitLocked(model.Event{ChatID: c.id, Config: c.configShownLocked()})
	}
	c.saveLocked(func(s *model.ChatRecord) {
		if s.SessionID != "" {
			s.Earlier = append(s.Earlier, model.AgentSession{ID: s.SessionID, Folder: s.Folder, Agent: s.Agent})
		}
		s.SessionID = o.sid
	})
	mode, picks := c.record.Mode, c.record.Picks
	c.mu.Unlock()
	if r.agent != nil && r.sid != "" {
		if _, err := r.agent.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: acp.SessionID(r.sid)}); err != nil {
			c.log().Warn("closing the session left by the roll", "old", r.sid, "err", err)
		}
	}
	if err := c.reapply(ctx, o.agent, o.sid, mode, picks); err != nil {
		c.log().Warn("mode after rolling", "err", err)
	}
	c.mu.Lock() // busy until the session is on the chat's picks: no prompt before
	c.endOpLocked()
	if r.woke { // as its reopen would have, on the new session
		c.unfinishedNoticeLocked()
		c.svc.sideBackLocked(c)
	}
	c.mu.Unlock()
	c.log().Info("chat rolled", "old", r.sid, "new", o.sid, "woke", r.woke)
	return nil
}

// rollFirst rolls the assistant's chat before a prompt goes to it: at once
// when its session or home is gone, which nothing else can mend (Delete
// and Archive are refused for it), or when the assistant says a pending
// roll goes first (RollFirst). A roll that fails is logged: the prompt
// goes to the old session, or is refused as it would have been.
func (s *Service) rollFirst(ctx context.Context, chatID string) {
	if s.rolls == nil {
		return
	}
	c, err := s.find(chatID)
	if err != nil {
		return // the prompt says
	}
	c.mu.Lock()
	rec, asleep, gone, running := c.record, c.asleep, c.sessionGone, c.agent != nil
	// Read here, under the lock, rather than from the assistant's watch,
	// which hears of a turn only through the hub, later.
	busy := c.busyLocked() || !c.started.IsZero() || c.ownTurn
	c.mu.Unlock()
	if !rec.Assistant || busy && !gone {
		return // a busy chat's prompt goes after its turn, in the same session
	}
	gone = gone || !running && s.folderGone(rec) != nil // a stat: not under the lock
	if !gone && !s.rolls.RollFirst(chatID, asleep) {
		return
	}
	if err := s.Roll(ctx, chatID); err != nil {
		c.log().Warn("chat not rolled before the prompt", "gone", gone, "err", err)
	}
}

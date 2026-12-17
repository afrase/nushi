package assistant

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// A roll swaps the assistant chat's agent session for a fresh one under
// the same chat (ADR 0168), which learns the past from a new AGENTS.md.
// The chats do the swap (their Roll, and before a prompt when RollFirst
// says so); this side says when one is due, writes the new AGENTS.md
// (PrepareRoll) and hears how it went (Rolled).

// quietRoll is how long the chat is quiet after a turn's end before a
// pending roll happens ahead of the next message (a guess, tuned in use).
const quietRoll = 10 * time.Minute

// Why a roll is pending (assistant.json's rollPending). The dream's is
// "dream", which it passes itself.
const (
	rollSoul    = "soul"    // SOUL.md changed
	rollContext = "context" // the session's context passed half its window
	rollFailed  = "failed"  // the session failed: a reopen, or two failed turns that ran tools
	rollHome    = "home"    // the home was missing and was made again
	rollOffers  = "offers"  // options.json's offers changed
	rollUndo    = "undo"    // Undo stepped a dream back
)

// immediate says a roll for reason skips the quiet wait: the session
// failed or its home was gone, so waiting helps nothing. It still waits
// for a running turn and a side chat open.
func immediate(reason string) bool { return reason == rollFailed || reason == rollHome }

// MarkRoll marks a roll pending for reason, unless one is already, but
// for an immediate reason, which takes a waiting one's place: the dream
// calls it once it committed a change. It counts the mark either way, so
// a roll under way whose AGENTS.md was written before it stays pending.
func (s *Service) MarkRoll(reason string) {
	if err := s.update(func(st *state) {
		st.RollMarks++
		if st.RollPending == "" || immediate(reason) && !immediate(st.RollPending) {
			st.RollPending = reason
		}
	}); err != nil {
		slog.Warn("the assistant's roll wasn't marked", "why", reason, "err", err)
		return
	}
	slog.Info("assistant roll pending", "why", reason)
}

// checkSoul marks a roll when SOUL.md's hash differs from the one last
// seen, keeping the new hash.
func (s *Service) checkSoul() {
	hash := s.soulHash()
	if hash == s.current().SoulHash {
		return
	}
	if err := s.update(func(st *state) { st.SoulHash = hash }); err != nil {
		slog.Warn("SOUL.md's change wasn't kept", "err", err)
		return
	}
	s.MarkRoll(rollSoul)
}

// sawUsage marks a roll once the session's context passes half its
// window, where the agent says how full it is.
func (s *Service) sawUsage(u model.Usage) {
	if u.Size > 0 && u.Used*2 > u.Size && !s.watch.Load().pending {
		s.work.add(func() { s.MarkRoll(rollContext) })
	}
}

// quiet says the chat's last turn ended quietRoll or longer before now.
// It is measured on the wall clock (Round(0) drops the monotonic
// reading), so time the Mac slept counts as quiet.
func quiet(w *watch, now time.Time) bool {
	return !w.lastEnd.IsZero() && now.Round(0).Sub(w.lastEnd.Round(0)) >= quietRoll
}

// RollFirst says a prompt to chatID should roll its session first: a
// roll is pending, and the chat is asleep, or awake with no turn running,
// no side chat open and quiet since its last turn's end (or none was
// seen since the daemon started, or the reason is immediate). A turn
// whose end the watch hasn't heard yet keeps it busy, so a roll never
// misses that turn in AGENTS.md. It reads the last snapshot only, taking
// no lock, so the chats may ask it at any time.
func (s *Service) RollFirst(chatID string, asleep bool) bool {
	w := s.watch.Load()
	if w.chat != chatID || !w.pending {
		return false
	}
	return asleep || !w.busy && !w.side && (w.now || w.lastEnd.IsZero() || quiet(w, s.now()))
}

// Tick is the assistant's tick, as of now: it rolls a pending roll
// ahead of time once the chat is idle, awake, with no side chat open and
// quiet for quietRoll, or at once for an immediate reason. An asleep
// chat rolls at its next prompt instead (RollFirst), so no agent is
// started for it now; that roll starts one on the fresh session, with
// no replay of the old one. A roll runs here, for as long as the agent takes to
// open a session. The home's checks (a change of SOUL.md among them)
// are Check's, which the daemon calls first in each tick. An agent
// switch that waits for the chat is tried again (filewant.go).
func (s *Service) Tick(ctx context.Context, now time.Time) {
	if s.AgentNext() != "" {
		s.poke() // a switch that waits is tried again
	}
	st := s.current()
	if !st.On || s.held() {
		return
	}
	w := s.watch.Load()
	if !w.pending || w.busy || w.asleep || w.side || !w.now && !quiet(w, now) {
		return
	}
	slog.Info("assistant roll while quiet", "chat", st.Chat)
	if err := s.chats.Roll(ctx, st.Chat); err != nil {
		slog.Warn("the assistant's chat didn't roll", "chat", st.Chat, "err", err)
	}
}

// PrepareRoll readies the home for chatID's roll: it puts back a home
// that is gone, writes to chat/ what isn't there yet, writes the starter files that are missing, keeps
// AGENTS.md aside and writes the new one.
// restore puts the old one back, for a roll that failed: the old
// session's next reopen would read the new file and get the latest talk
// twice. The chats' roll seam carries no context, so its home check
// runs on its own; the agent switch passes its own through prepareRoll.
func (s *Service) PrepareRoll(chatID string) (restore func(), err error) {
	restore, marks, err := s.prepareRoll(context.Background(), chatID)
	if err == nil {
		s.rollSeen.Store(&marks)
	}
	return restore, err
}

// prepareRoll is PrepareRoll's steps, and RollMarks as they stood before
// AGENTS.md was written: a roll marked after that one is still due once
// the session rolled.
func (s *Service) prepareRoll(ctx context.Context, chatID string) (restore func(), marks int, err error) {
	st := s.current()
	if chatID != st.Chat {
		return nil, 0, fmt.Errorf("%s is not the assistant's chat", chatID)
	}
	if _, err := s.homeFor(); err != nil {
		return nil, 0, err
	}
	if st.On {
		s.checkHome(ctx) // a home gone is put back before anything is written to it
	}
	// chat/ first, with every turn in it, so the new AGENTS.md's latest
	// talk has them all: on the worker, after the turns' ends it holds.
	s.work.add(func() { s.catchUp(chatID, "", "", s.now()) })
	s.work.settle()
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if st.On {
		if err := s.writeStartersLocked(""); err != nil {
			return nil, 0, err
		}
	}
	_, statErr := os.Lstat(filepath.Join(s.homePath(), agentsFile))
	had := !errors.Is(statErr, fs.ErrNotExist)
	old, err := s.readHome(agentsFile)
	if err != nil {
		return nil, 0, fmt.Errorf("keeping AGENTS.md aside: %w", err)
	}
	marks = s.current().RollMarks
	if err := s.writeAgentsLocked(); err != nil {
		return nil, 0, err
	}
	return func() {
		s.homeMu.Lock()
		defer s.homeMu.Unlock()
		var err error
		if had {
			err = s.writeHomeLocked(agentsFile, old)
		} else {
			err = os.Remove(filepath.Join(s.homePath(), agentsFile))
		}
		if err != nil {
			slog.Warn("the assistant's AGENTS.md wasn't put back", "err", err)
		}
	}, marks, nil
}

// Rolled hears how chatID's roll went: done, the roll is no longer
// pending, unless one was marked since PrepareRoll wrote AGENTS.md;
// failed, it stays pending for the next chance.
func (s *Service) Rolled(chatID string, err error) {
	seen := s.rollSeen.Swap(nil)
	if err != nil {
		slog.Warn("the assistant's chat didn't roll", "chat", chatID, "err", err)
		return
	}
	if uerr := s.update(func(st *state) { rollDone(st, seen) }); uerr != nil {
		slog.Warn("the assistant's roll wasn't kept as done", "err", uerr)
		return
	}
	slog.Info("assistant rolled", "chat", chatID)
}

// rollDone clears st's pending roll, unless a roll was marked since seen
// (RollMarks as the roll's AGENTS.md was written; nil when not known).
func rollDone(st *state, seen *int) {
	if seen == nil || st.RollMarks == *seen {
		st.RollPending = ""
	}
}

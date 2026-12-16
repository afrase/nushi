package schedule

import (
	"log/slog"
	"runtime"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// The scheduler's waits, counted on ticks against the wall clock.
const (
	// onTime is how late a prompt schedule's slot may be found and still
	// fire: it covers a tick and one quick retry. Later, it is missed and
	// offered with Run now, never run by itself (ADR 0168).
	onTime = 10 * time.Minute
	// settleFor is the wait after a wake and after the daemon's start
	// before anything fires, so the network and the agent are back.
	settleFor = 2 * time.Minute
	// wakeGap is how far the wall clock may run ahead of the monotonic
	// one between two ticks before it counts as a wake.
	wakeGap = time.Minute
	// missedRows is how many missed slots of one schedule a single tick
	// logs in runs.json; older ones are only counted.
	missedRows = 24
)

// span is a stretch of wall time.
type span struct{ from, to time.Time }

// meets says the span and [from, to] overlap.
func (p span) meets(from, to time.Time) bool {
	return !p.to.IsZero() && !from.After(p.to) && to.After(p.from)
}

// tickMark is the last tick's two clocks.
type tickMark struct {
	wall time.Time
	mono time.Duration
	ok   bool
}

// claim is a slot found on time that waits to fire: through the settle
// after a wake or a start, or while the dream runs. until is how long it
// may wait; late says it may wait as long as it takes ("late: run"), as
// the dream does.
type claim struct {
	slot, until time.Time
	late        bool
}

// observe tells a wake from the two clocks: darwin's monotonic clock
// stops while the Mac sleeps, so a wall clock that ran ahead of it by
// more than wakeGap since the last tick slept through the difference.
// Nothing fires for settleFor after it.
func (s *Service) observe(now time.Time) {
	mono := s.clock.Mono()
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.prev
	s.prev = tickMark{wall: now, mono: mono, ok: true}
	if !prev.ok {
		return
	}
	// Both walls are without a monotonic reading (now's Round(0)), so
	// this is the wall's gap, sleep included.
	if now.Sub(prev.wall)-(mono-prev.mono) > wakeGap {
		s.wake = span{from: prev.wall, to: now}
		s.settle = now.Add(settleFor)
		slog.Info("woke, schedules wait to settle", "slept from", prev.wall, "until", now)
	}
}

// limit is the last moment a slot's run is on time: onTime after it, or
// for "sometime" the end of its window, since such a run may go anywhere
// in it.
func limit(w schedulefile.When, slot time.Time, loc *time.Location) time.Time {
	if w.Kind == schedulefile.KindSometime {
		return w.WindowEnd(slot, loc)
	}
	return slot.Add(onTime)
}

// whyLocked is why file's slot was missed, in the words the app shows
// after "Missed 09:00: ": what kept it from running between the slot and
// end, its on-time limit.
func (s *Service) whyLocked(file string, slot, end time.Time) string {
	switch {
	case s.refused[file].Equal(slot):
		return "Nushi was restarting"
	case s.down.meets(slot, end):
		return "Nushi was not running"
	case s.wake.meets(slot, end):
		if runtime.GOOS == "darwin" {
			return "the Mac was asleep"
		}
		return "the computer was asleep"
	}
	return "it could not start on time"
}

// missLocked logs a slot as missed and marks it handled: it never runs
// by itself; its row on Schedules offers Run now. end is its on-time
// limit.
func (s *Service) missLocked(file, name string, slot, end, now time.Time) {
	s.missedLocked(file, name, slot, now, s.whyLocked(file, slot, end))
	delete(s.claims, file)
}

// missedLocked logs file's slot as missed for why and marks it handled,
// and keeps it to offer in the chat.
func (s *Service) missedLocked(file, name string, slot, now time.Time, why string) {
	s.handleLocked(file, slot)
	s.logRunLocked(file, name, slot, now, model.OutcomeMissed, why)
	s.offerLocked(file, name, slot)
	slog.Info("schedule missed", "file", file, "slot", slot, "why", why)
}

// missOlderLocked logs the slots of file before the due one that were
// never dealt with (the daemon was down, the Mac asleep across several):
// each is missed, the newest missedRows with a row, but for one a run
// that day held back as once a day, which is skipped.
func (s *Service) missOlderLocked(file string, f schedulefile.File, due, now time.Time, loc *time.Location) bool {
	w := f.When
	st := s.state.Schedules[file]
	var older []time.Time
	for t := due; ; {
		prev, ok := w.Latest(file, t.Add(-time.Nanosecond), loc)
		if !ok || !prev.After(st.Handled) || prev.Before(st.NotBefore) {
			break
		}
		if !s.dealtLocked(file, prev) { // not logged twice after the clock was set back
			older = append(older, prev)
		}
		t = prev
	}
	if len(older) == 0 {
		return false
	}
	if len(older) > missedRows {
		slog.Info("schedule missed, without a row", "file", file, "slots", len(older)-missedRows)
	}
	for i := min(len(older), missedRows) - 1; i >= 0; i-- {
		if !s.onceSkippedLocked(file, f, older[i], now, loc) {
			s.missLocked(file, f.Name, older[i], limit(w, older[i], loc), now)
		}
	}
	s.handleLocked(file, older[0])
	return true
}

// recoverLocked deals with the runs the last daemon left open: one that
// had started its turn is "interrupted" and never fired again (it may
// have sent mail; Run now is there). One still queued gives its slot
// back, so the missed-run rule decides at the next tick.
func (s *Service) recoverLocked(now time.Time) {
	kept := s.runs[:0]
	for _, r := range s.runs {
		switch {
		case !r.Ended.IsZero():
		case !r.Started.IsZero():
			r.Ended, r.Outcome, r.Note = now, model.OutcomeInterrupted, "Nushi stopped during the run"
			slog.Info("scheduled run interrupted", "file", r.File, "due", r.Due)
		default:
			if st, ok := s.state.Schedules[r.File]; ok && !st.Handled.Before(r.Due) {
				st.Handled = r.Due.Add(-time.Nanosecond)
				s.state.Schedules[r.File] = st
			}
			slog.Info("scheduled run never started, slot given back", "file", r.File, "due", r.Due)
			continue
		}
		kept = append(kept, r)
	}
	s.runs = kept
}

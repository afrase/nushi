package schedule

import (
	"context"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// retryAfter is how long after a prompt run failed its slot is tried
// again, once, while it is still on time (ADR 0168): long enough for a
// network back from a wake or an agent that wasn't ready.
const retryAfter = 2 * time.Minute

// try is how a prompt run came to be sent.
type try int

const (
	// tryNow is Run now: the user's own press, never tried again.
	tryNow try = iota
	// trySlot is a slot's first run.
	trySlot
	// tryAgain is a slot's one retry.
	tryAgain
)

// retry is a failed prompt run's slot waiting to be tried again. It is
// kept in memory only: a daemon's restart forgets it, and the slot,
// handled already, is not run again.
type retry struct {
	slot time.Time
	// at is when it goes: the first tick at or after it sends it.
	at time.Time
	// until is the slot's on-time limit, stretched while the dream holds
	// it; zero for a "late: run" schedule, which has none.
	until time.Time
	// why is the failure's words: the missed row's note if it never goes.
	why string
}

// retryable says a prompt run that ended so may be tried again: it
// failed before it made any tool call, so it did nothing yet. A turn
// that ended with an error, or one that never started because its send
// or its chat's reopen failed. Never a turn the user stopped, one that
// made a tool call (it may have sent mail), one the user took out of the
// queue, or a turn the agent ended itself (a refusal, a token limit).
func retryable(end model.ScheduledEnd, ok bool) bool {
	switch {
	case !ok || end.Acted || end.Unqueued:
		return false
	case end.End == model.TurnFailed:
		return true
	}
	return end.End == model.NotEnded && end.Failure != ""
}

// failedLocked deals with prompt run r of a slot, which failed in a way
// worth one more try at now: the slot's first run is tried again
// retryAfter later while that is still on time; its retry that failed
// too, or a first run with no time left, is the slot missed, with the
// failure's words. Run now's runs are the user's and are left alone, as
// is a schedule turned off, edited or gone since it fired.
func (s *Service) failedLocked(r *run, why string, now time.Time, loc *time.Location) {
	file := r.rec.File
	e, ok := s.files[file]
	if r.try == tryNow || !s.on || !ok || e.err != nil || !e.file.On || r.rec.Due.Before(s.state.Schedules[file].NotBefore) {
		return
	}
	rt := retry{slot: r.rec.Due, at: now.Add(retryAfter), why: why}
	if !e.file.Late {
		rt.until = limit(e.file.When, rt.slot, loc)
	}
	if r.try == tryAgain || !rt.until.IsZero() && rt.at.After(rt.until) {
		s.missedLocked(file, r.rec.Name, rt.slot, now, why)
		return
	}
	if s.retries == nil {
		s.retries = map[string]retry{}
	}
	s.retries[file] = rt
}

// again sends file's waiting retry once its time comes, after the settle
// and the dream's hold as any fire; one whose slot's on-time limit passed
// first (the Mac slept) is the slot missed. A retry the restart or a
// missing chat holds up waits for the next tick.
func (s *Service) again(ctx context.Context, now time.Time, file string, f schedulefile.File) {
	s.mu.Lock()
	rt, ok := s.retries[file]
	switch {
	case !ok:
		s.mu.Unlock()
		return
	case rt.slot.Before(s.state.Schedules[file].NotBefore):
		// Its when or on changed since, or the assistant was turned off
		// and on: no slot before that runs.
		delete(s.retries, file)
		s.mu.Unlock()
		return
	case !rt.until.IsZero() && now.After(rt.until):
		delete(s.retries, file)
		s.missedLocked(file, f.Name, rt.slot, now, rt.why)
		s.mu.Unlock()
		s.changed()
		return
	case now.Before(rt.at) || now.Before(s.settle):
		s.mu.Unlock()
		return
	}
	if s.onceSkippedLocked(file, f, rt.slot, now, s.clock.Zone()) {
		s.mu.Unlock()
		s.changed()
		return
	}
	if held, until := s.holdLocked(file, now); held {
		if !rt.until.IsZero() {
			rt.until = latest(rt.until, until)
			s.retries[file] = rt
		}
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	chatID, ok := s.home.Active()
	if !ok || !s.ticking() || s.chat.Resting() {
		return
	}
	_ = s.send(ctx, now, chatID, file, f, rt.slot, tryAgain)
}

// dropRetriesLocked forgets the retries of schedules that no longer run:
// gone from schedules/, unreadable or off.
func (s *Service) dropRetriesLocked() {
	for file := range s.retries {
		if e, ok := s.files[file]; !ok || e.err != nil || !e.file.On {
			delete(s.retries, file)
		}
	}
}

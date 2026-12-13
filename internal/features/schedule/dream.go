package schedule

import (
	"context"
	"log/slog"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// dreamWait is how long a prompt run due while the dream runs waits for
// it, so it starts the fresh session with the new memory; after that it
// goes anyway. Ordering, not a cap.
const dreamWait = 20 * time.Minute

// dream starts the dream when its slot is due: at its time or any time
// after, with no age limit, once the chat has no turn running and
// something is dreamable. One dream at a time; a tick deals with it
// before the prompt schedules, so on a shared tick it goes first.
func (s *Service) dream(now time.Time) {
	loc := s.clock.Zone()
	s.mu.Lock()
	e, ok := s.files[dreamFile]
	if !ok || e.err != nil || !e.file.On || s.dreaming != nil || s.busyLocked() || now.Before(s.settle) {
		s.mu.Unlock()
		return
	}
	at, ok := due(e.file.When, dreamFile, s.state.Schedules[dreamFile], now, loc)
	if ok && s.dealtLocked(dreamFile, at) {
		s.handleLocked(dreamFile, at) // the clock was set back past it
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		return
	}
	chatID, ok := s.home.Active()
	if !ok {
		return
	}
	dreamable := s.dreamer.Dreamable(false)
	if !s.ticking() {
		return // turned off meanwhile
	}
	if !dreamable {
		s.mu.Lock()
		s.handleLocked(dreamFile, at)
		s.logRunLocked(dreamFile, e.file.Name, at, now, model.OutcomeNothing, "")
		s.mu.Unlock()
		slog.Info("nothing to dream", "slot", at)
		s.changed()
		return
	}
	s.startDream(chatID, e.file.Name, at, now, false)
}

// busyLocked says a turn of the chat runs or a scheduled prompt waits
// for one.
func (s *Service) busyLocked() bool {
	if s.busy {
		return true
	}
	for _, r := range s.live {
		if !r.dream {
			return true
		}
	}
	return false
}

// startDream runs the dream in the background; today says Dream now,
// which takes today's day file too. due is its slot, or now for Dream
// now: every slot up to it counts as handled.
func (s *Service) startDream(chatID, name string, due, now time.Time, today bool) {
	ctx, cancel := context.WithCancel(s.ctx)
	r := &run{
		rec:    &model.ScheduleRun{ID: newID(), File: dreamFile, Name: name, Due: due, Started: now},
		chatID: chatID, last: now, dream: true, cancel: cancel,
		awake: s.newAwake("The assistant is dreaming"),
	}
	s.syncAwake(r)
	s.mu.Lock()
	s.handleLocked(dreamFile, due)
	s.addRunLocked(r.rec)
	s.live[r.rec.ID] = r
	s.dreaming = r
	// Each dream's waits count from its own start: a mark left by a held
	// claim that went another way (Run now, an edit) would let a prompt
	// skip this dream at once.
	clear(s.held)
	s.mu.Unlock()
	slog.Info("dream started", "due", due, "today", today)
	s.changed()
	s.dreamers.Add(1)
	go s.dreamRun(ctx, r, today)
}

// dreamRun is the dream's one run, from its start to its end.
func (s *Service) dreamRun(ctx context.Context, r *run, today bool) {
	defer s.dreamers.Done()
	defer r.cancel()
	defer s.letGo(r)
	report, err := s.dreamer.Dream(ctx, today, func() { s.updated(r) })
	now := s.now()
	s.mu.Lock()
	delete(s.live, r.rec.ID)
	s.dreaming = nil
	r.rec.Ended = now
	switch {
	case err == nil:
		r.rec.Outcome, r.rec.Report = model.OutcomeDone, report
	case ctx.Err() != nil:
		r.rec.Outcome, r.rec.Note = model.OutcomeInterrupted, "the dream was stopped"
	default:
		r.rec.Outcome, r.rec.Note = model.OutcomeFailed, err.Error()
	}
	s.mu.Unlock()
	slog.Info("dream ended", "outcome", r.rec.Outcome)
	s.changed()
}

// updated is a sign of life from the dream's session.
func (s *Service) updated(r *run) {
	now := s.now()
	s.mu.Lock()
	back := s.livelyLocked(r, now)
	s.mu.Unlock()
	if back {
		s.syncAwake(r)
		s.changed()
	}
}

// heldByDream says file's claimed slot waits for the running dream: for
// up to dreamWait from the tick that first held it, which its claim is
// stretched to cover.
func (s *Service) heldByDream(file string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, until := s.holdLocked(file, now)
	if held {
		c := s.claims[file]
		c.until = latest(c.until, until)
		s.claims[file] = c
	}
	return held
}

// holdLocked says file's run waits for the running dream, and until
// when at most: dreamWait from the tick that first held it.
func (s *Service) holdLocked(file string, now time.Time) (held bool, until time.Time) {
	if s.dreaming == nil {
		delete(s.held, file)
		return false, time.Time{}
	}
	since, ok := s.held[file]
	if !ok {
		since = now
		s.held[file] = since
	}
	if now.Sub(since) >= dreamWait {
		delete(s.held, file)
		return false, time.Time{}
	}
	return true, since.Add(dreamWait)
}

// Busy says the dream runs, which a restart waits for (ADR 0056); not
// once it stalled.
func (s *Service) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dreaming != nil && !s.dreaming.stalled
}

// Running is the dream while it runs, as a restart's hold.
func (s *Service) Running() []model.Hold {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dreaming == nil || s.dreaming.stalled {
		return nil
	}
	return []model.Hold{{ChatID: s.dreaming.chatID, Why: "dreaming"}}
}

// stopDream stops a running dream: the assistant was turned off, or the
// daemon closes. Its run ends as interrupted.
func (s *Service) stopDream() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dreaming != nil {
		s.dreaming.cancel()
	}
}

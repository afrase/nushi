package schedule

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// prompts deals with each prompt schedule that has a slot due. A slot
// is judged when a tick first finds it: found within its on-time limit
// it is claimed and fires once the settle after a wake or a start is
// over; found later, for any reason, it is missed and never fired,
// unless its file says "late: run", when it fires at the first chance
// as the dream does. One whose file says "once a day: true" is skipped
// when it ran that day already (once.go). A failed run's slot waiting to be tried again goes
// once its time comes (retry.go).
func (s *Service) prompts(ctx context.Context, now time.Time) {
	loc := s.clock.Zone()
	s.mu.Lock()
	files := maps.Clone(s.files)
	s.dropRetriesLocked()
	s.mu.Unlock()
	for _, file := range slices.Sorted(maps.Keys(files)) {
		e := files[file]
		if file == dreamFile || e.err != nil || !e.file.On {
			s.mu.Lock()
			delete(s.claims, file)
			s.mu.Unlock()
			continue
		}
		at, fire, changed := s.claim(file, e.file, now, loc)
		if changed {
			s.changed()
		}
		if fire && !s.heldByDream(file, now) {
			s.deal(ctx, now, file, e.file, at)
		}
		s.again(ctx, now, file, e.file)
	}
}

// claim is file's slot to fire now, if any: due, found on time, and
// past the settle. changed says it logged a missed slot.
func (s *Service) claim(file string, f schedulefile.File, now time.Time, loc *time.Location) (at time.Time, fire, changed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := due(f.When, file, s.state.Schedules[file], now, loc)
	if ok && s.dealtLocked(file, at) {
		s.handleLocked(file, at) // the clock was set back past it
		ok = false
	}
	if !ok {
		delete(s.claims, file)
		return time.Time{}, false, false
	}
	changed = s.missOlderLocked(file, f, at, now, loc)
	c, claimed := s.claims[file]
	if !claimed || !c.slot.Equal(at) {
		if !f.Late && now.After(limit(f.When, at, loc)) {
			if !s.onceSkippedLocked(file, f, at, now, loc) { // a slot that would be skipped is no miss to offer
				s.missLocked(file, f.Name, at, limit(f.When, at, loc), now)
			}
			return at, false, true
		}
		c = claim{slot: at, until: latest(limit(f.When, at, loc), s.settle), late: f.Late}
		s.claims[file] = c
	}
	if !c.late && now.After(c.until) {
		// Held past what its claim allows: the restart refused it, or the
		// chat was not there, until too late.
		if !s.onceSkippedLocked(file, f, at, now, loc) {
			s.missLocked(file, f.Name, at, c.until, now)
		}
		return at, false, true
	}
	// Its due slot fires, late or not: the older ones it missed are not
	// offered, since it runs now.
	delete(s.offered, file)
	return at, !now.Before(s.settle), changed
}

// latest is the later of two times.
func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// deal fires a prompt schedule's claimed slot, or logs why it doesn't.
// A slot the restart refuses, or that finds no chat, stays claimed and
// is tried again on the next tick, until its claim runs out.
func (s *Service) deal(ctx context.Context, now time.Time, file string, f schedulefile.File, at time.Time) {
	chatID, ok := s.home.Active()
	if !ok || !s.ticking() { // turned off during the tick
		return
	}
	s.mu.Lock()
	if s.onceSkippedLocked(file, f, at, now, s.clock.Zone()) {
		s.mu.Unlock()
		slog.Info("schedule skipped, ran today", "file", file, "slot", at)
		s.changed()
		return
	}
	if s.liveLocked(file) {
		// The chat's last turn from this schedule still runs or waits in
		// its queue: a second would pile up behind it.
		s.handleLocked(file, at)
		s.logRunLocked(file, f.Name, at, now, model.OutcomeSkipped, "the previous run was still going")
		s.mu.Unlock()
		slog.Info("schedule skipped, previous still running", "file", file, "slot", at)
		s.changed()
		return
	}
	s.mu.Unlock()
	if s.chat.Resting() {
		s.refuse(file, f.Name, at, now)
		return
	}
	_ = s.send(ctx, now, chatID, file, f, at, trySlot)
}

// fire is Run now's send: due is now, so any slot up to it counts as
// handled and no catch-up runs it again. Its run is never tried again.
func (s *Service) fire(ctx context.Context, now time.Time, chatID, file string, f schedulefile.File, due time.Time) error {
	return s.send(ctx, now, chatID, file, f, due, tryNow)
}

// send sends a prompt schedule's task into the chat as its own turn,
// for slot due, as try. The slot is marked handled and the run kept in
// runs.json before the send, so a crash right after it doesn't send it
// twice. A retry of file still waiting is dropped: this run takes its
// place.
func (s *Service) send(ctx context.Context, now time.Time, chatID, file string, f schedulefile.File, due time.Time, how try) error {
	r := &run{
		rec:    &model.ScheduleRun{ID: newID(), File: file, Name: f.Name, Due: due},
		chatID: chatID, last: now, try: how, awake: s.newAwake("A scheduled run of the assistant is working"),
	}
	s.syncAwake(r)
	loc := s.clock.Zone()
	s.mu.Lock()
	before := s.state.Schedules[file].Handled
	s.handleLocked(file, due)
	s.addRunLocked(r.rec)
	s.live[r.rec.ID] = r
	delete(s.retries, file)
	s.mu.Unlock()
	s.persist()
	s.publish(model.Event{SchedulesChanged: true})
	if err := s.home.Before(ctx, f.Name); err != nil {
		slog.Warn("home not committed before a run", "file", file, "err", err)
	}
	ended, err := s.chat.PromptScheduled(ctx, chatID, f.Name, f.Task, due)
	if err != nil {
		resting := s.chat.Resting()
		s.mu.Lock()
		delete(s.live, r.rec.ID)
		r.rec.Ended = now
		if resting {
			// Refused by a restart: the slot is not handled, so the next
			// daemon's first tick deals with it under the missed-run rule.
			st := s.state.Schedules[file]
			st.Handled = before
			s.state.Schedules[file] = st
			s.refused[file] = due
			r.rec.Outcome, r.rec.Note = model.OutcomeRefused, "Nushi was restarting"
		} else {
			// The send failed before the agent had it: worth one more try.
			r.rec.Outcome, r.rec.Note = model.OutcomeFailed, err.Error()
			s.failedLocked(r, r.rec.Note, now, loc)
		}
		s.mu.Unlock()
		s.letGo(r)
		slog.Warn("scheduled prompt not sent", "file", file, "refused", resting, "err", err)
		s.changed()
		return err
	}
	slog.Info("schedule fired", "file", file, "due", due)
	s.followers.Add(1)
	go s.follow(r, ended)
	return nil
}

// refuse logs a slot the restart refused, once for each slot, and
// leaves it unhandled.
func (s *Service) refuse(file, name string, at, now time.Time) {
	s.mu.Lock()
	if s.refused[file].Equal(at) {
		s.mu.Unlock()
		return
	}
	s.refused[file] = at
	s.logRunLocked(file, name, at, now, model.OutcomeRefused, "Nushi was restarting")
	s.mu.Unlock()
	slog.Info("schedule refused, restarting", "file", file, "slot", at)
	s.changed()
}

// follow waits for a prompt run's turn to end and keeps how it ended.
// A run that failed before it did anything is tried again once while it
// is still on time (retry.go).
func (s *Service) follow(r *run, ended <-chan model.ScheduledEnd) {
	defer s.followers.Done()
	defer s.letGo(r)
	end, ok := <-ended
	now, loc := s.now(), s.clock.Zone()
	s.mu.Lock()
	delete(s.live, r.rec.ID)
	turned := ok && end.End != model.NotEnded // its turn ran, seen or not
	switch {
	case s.closed && r.rec.Started.IsZero() && !turned:
		// The daemon closed with the prompt still queued: the row stays
		// open, and the next start gives its slot back.
	case s.closed:
		if r.rec.Started.IsZero() {
			r.rec.Started = now // its start went by unseen: the prompt was sent
		}
		r.rec.Ended, r.rec.Outcome, r.rec.Note = now, model.OutcomeInterrupted, "Nushi stopped during the run"
	default:
		r.rec.Ended = now
		r.rec.Outcome, r.rec.Note = outcome(end, ok)
		if r.rec.Started.IsZero() && turned {
			r.rec.Started = now // its start went by unseen
		}
		if r.rec.Outcome == model.OutcomeFailed && retryable(end, ok) {
			s.failedLocked(r, r.rec.Note, now, loc)
		}
	}
	s.mu.Unlock()
	slog.Info("scheduled run ended", "file", r.rec.File, "outcome", r.rec.Outcome)
	s.changed()
	s.offerMissed()
}

// outcome is a run's outcome and note from how its turn ended.
func outcome(end model.ScheduledEnd, ok bool) (model.RunOutcome, string) {
	switch {
	case !ok:
		return model.OutcomeFailed, "the chat let the run go without an end"
	case end.Quiet:
		return model.OutcomeQuiet, ""
	case end.End == model.TurnDone:
		return model.OutcomeDone, ""
	case end.End == model.TurnStopped:
		return model.OutcomeFailed, "it was stopped"
	case end.Failure != "":
		return model.OutcomeFailed, end.Failure
	}
	return model.OutcomeFailed, "it never started"
}

// liveLocked says a run of file hasn't ended.
func (s *Service) liveLocked(file string) bool {
	for _, r := range s.live {
		if r.rec.File == file {
			return true
		}
	}
	return false
}

// handleLocked marks every slot of file up to at as handled.
func (s *Service) handleLocked(file string, at time.Time) {
	st := s.state.Schedules[file]
	if at.After(st.Handled) {
		st.Handled = at
		s.state.Schedules[file] = st
	}
}

// changed writes the state and tells the clients the schedules changed.
func (s *Service) changed() {
	s.persist()
	s.publish(model.Event{SchedulesChanged: true})
}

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
// over; found later, for any reason, it is missed and never fired.
func (s *Service) prompts(ctx context.Context, now time.Time) {
	loc := s.clock.Zone()
	s.mu.Lock()
	files := maps.Clone(s.files)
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
		if fire {
			s.deal(ctx, now, file, e.file, at)
		}
	}
}

// claim is file's slot to fire now, if any: due, found on time, and
// past the settle. changed says it logged a missed slot.
func (s *Service) claim(file string, f schedulefile.File, now time.Time, loc *time.Location) (at time.Time, fire, changed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := due(f.When, file, s.state.Schedules[file], now, loc)
	if !ok {
		delete(s.claims, file)
		return time.Time{}, false, false
	}
	changed = s.missOlderLocked(file, f.Name, f.When, at, now, loc)
	c, claimed := s.claims[file]
	if !claimed || !c.slot.Equal(at) {
		if now.After(limit(f.When, at, loc)) {
			s.missLocked(file, f.Name, at, limit(f.When, at, loc), now)
			return at, false, true
		}
		c = claim{slot: at, until: latest(limit(f.When, at, loc), s.settle)}
		s.claims[file] = c
	}
	if now.After(c.until) {
		// Held past what its claim allows: the restart refused it, or the
		// chat was not there, until too late.
		s.missLocked(file, f.Name, at, c.until, now)
		return at, false, true
	}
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
	if !ok {
		return
	}
	s.mu.Lock()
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
	_ = s.fire(ctx, now, chatID, file, f, at)
}

// fire sends a prompt schedule's task into the chat as its own turn.
// The slot is marked handled and the run kept in runs.json before the
// send, so a crash right after it doesn't send it twice. due is the slot,
// or now for Run now: any slot up to it counts as handled then, so no
// catch-up runs it again.
func (s *Service) fire(ctx context.Context, now time.Time, chatID, file string, f schedulefile.File, due time.Time) error {
	r := &run{rec: &model.ScheduleRun{ID: newID(), File: file, Name: f.Name, Due: due}, chatID: chatID, last: now}
	s.mu.Lock()
	before := s.state.Schedules[file].Handled
	s.handleLocked(file, due)
	s.addRunLocked(r.rec)
	s.live[r.rec.ID] = r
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
			r.rec.Outcome, r.rec.Note = model.OutcomeFailed, err.Error()
		}
		s.mu.Unlock()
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
func (s *Service) follow(r *run, ended <-chan model.ScheduledEnd) {
	defer s.followers.Done()
	end, ok := <-ended
	now := s.now()
	s.mu.Lock()
	delete(s.live, r.rec.ID)
	switch {
	case s.closed && r.rec.Started.IsZero():
		// The daemon closed with the prompt still queued: the row stays
		// open, and the next start gives its slot back.
	case s.closed:
		r.rec.Ended, r.rec.Outcome, r.rec.Note = now, model.OutcomeInterrupted, "Nushi stopped during the run"
	default:
		r.rec.Ended = now
		r.rec.Outcome, r.rec.Note = outcome(end, ok)
		if r.rec.Started.IsZero() && ok && end.End != model.NotEnded {
			r.rec.Started = now // its start went by unseen
		}
	}
	s.mu.Unlock()
	slog.Info("scheduled run ended", "file", r.rec.File, "outcome", r.rec.Outcome)
	s.changed()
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

// Follow follows the assistant's chat: a scheduled prompt starting its
// turn, and each sign of life of a run.
func (s *Service) Follow(e model.Event) {
	if e.ChatID == "" {
		return
	}
	if chatID, ok := s.home.Active(); !ok || e.ChatID != chatID {
		return
	}
	now := s.now()
	changed := false
	s.mu.Lock()
	for _, r := range s.live {
		r.last = now
	}
	if it := e.Item; it != nil && it.Scheduled != "" && !e.Append {
		if r := s.queuedLocked(it.Scheduled); r != nil {
			r.rec.Started, changed = now, true
		}
	}
	s.mu.Unlock()
	if changed {
		s.changed()
	}
}

// queuedLocked is the oldest prompt run of the schedule named name that
// hasn't started its turn.
func (s *Service) queuedLocked(name string) *run {
	var first *run
	for _, r := range s.live {
		if r.rec.Name == name && r.rec.Started.IsZero() && (first == nil || r.rec.Due.Before(first.rec.Due)) {
			first = r
		}
	}
	return first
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

package schedule

import (
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// A schedule whose file says "once a day: true" runs at most once a
// calendar day in the scheduler's zone: a slot whose day already has a
// run of it, by hand or by a slot, that ended done or quiet, or still
// goes, is skipped with a row saying so. A run belongs to the day of its
// Due, the slot it ran for or the press of Run now, not the day it
// started: a 23:55 slot whose turn waited past midnight still counts for
// its own day, and a slot is judged by its own day whenever it is found,
// on time, caught up late, or after a sleep. Run now is never held back.
// The dream keeps its own rules: the line means nothing in dream.md.

// ranOn is the run of file that holds a once a day schedule's slot back
// at now: the latest whose Due is on slot's calendar day in loc, that
// started at or before now, and ended done or quiet, or hasn't ended and
// isn't stalled. A run still queued hasn't started, and a run that
// failed, was refused, stalled, interrupted, missed or skipped doesn't
// count. runs are runs.json's rows, so the answer holds across a restart.
func ranOn(runs []*model.ScheduleRun, file string, slot, now time.Time, loc *time.Location) (model.ScheduleRun, bool) {
	y, m, d := slot.In(loc).Date()
	for _, r := range slices.Backward(runs) {
		if r.File != file || r.Started.IsZero() || r.Started.After(now) {
			continue
		}
		if ry, rm, rd := r.Due.In(loc).Date(); ry != y || rm != m || rd != d {
			continue
		}
		switch {
		case r.Ended.IsZero() && r.Outcome != model.OutcomeStalled,
			r.Outcome == model.OutcomeDone, r.Outcome == model.OutcomeQuiet:
			return *r, true
		}
	}
	return model.ScheduleRun{}, false
}

// onceNote is a skipped slot's note, after "Skipped 09:00: ", for the run
// r that held it back, its time in loc.
func onceNote(r model.ScheduleRun, loc *time.Location) string {
	at := r.Started.In(loc).Format("15:04")
	if r.Ended.IsZero() {
		return "already running since " + at
	}
	return "already ran at " + at
}

// onceADay says f's slots are held back by a run that day: its file says
// so and it isn't the dream.
func onceADay(file string, f schedulefile.File) bool {
	return f.OnceADay && file != dreamFile
}

// onceSkippedLocked logs file's slot at as skipped, and handled, at now
// when f runs once a day and a run on at's own day holds it back (ranOn),
// and says whether it did. The slot due now, a retry of it, and an older
// one never dealt with (the Mac slept across it) are judged alike. Its
// claim and a retry of it waiting go with it.
func (s *Service) onceSkippedLocked(file string, f schedulefile.File, at, now time.Time, loc *time.Location) bool {
	if !onceADay(file, f) {
		return false
	}
	r, ok := ranOn(s.runs, file, at, now, loc)
	if !ok {
		return false
	}
	s.handleLocked(file, at)
	delete(s.claims, file)
	delete(s.retries, file)
	s.logRunLocked(file, f.Name, at, now, model.OutcomeSkipped, onceNote(r, loc))
	return true
}

// nextLocked is file's next slot as its row shows it, and that slot's
// window's end for "sometime": for a once a day schedule whose next slot
// falls on a day it already ran (today, since no run is due later), the
// first slot of a later day, since that one won't run. A run that then
// fails gives today's slot back.
func (s *Service) nextLocked(file string, f schedulefile.File, now time.Time, loc *time.Location) (start, end time.Time) {
	start, end, ok := f.When.Next(file, now, loc)
	if ok && onceADay(file, f) {
		if _, ran := ranOn(s.runs, file, start, now, loc); ran {
			start, end, _ = f.When.NextDay(file, start, loc)
		}
	}
	return start, end
}

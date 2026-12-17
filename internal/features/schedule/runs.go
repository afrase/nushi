package schedule

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// keptRuns is how many runs runs.json keeps, newest last.
const keptRuns = 100

const runsName = "runs.json"

// runRow is one run as runs.json keeps it (ADR 0168).
type runRow struct {
	ID       string           `json:"id"`
	Schedule string           `json:"schedule"`
	Name     string           `json:"name"`
	Due      time.Time        `json:"due,omitzero"`
	Started  time.Time        `json:"started,omitzero"`
	Ended    time.Time        `json:"ended,omitzero"`
	Outcome  model.RunOutcome `json:"outcome,omitempty"`
	Note     string           `json:"note,omitempty"`
	Report   string           `json:"report,omitempty"`
}

// run is a run that hasn't ended: a prompt sent or queued, or the dream.
type run struct {
	rec    *model.ScheduleRun // its row in Service.runs
	chatID string
	// last is the last sign of life: its fire, then each event of the
	// chat, or the dream's updated.
	last time.Time
	// dream says it is the dream; cancel stops it.
	dream  bool
	cancel context.CancelFunc
	// try is how a prompt run came to be sent: a slot, its retry or Run
	// now.
	try try
	// waiting says it waits on the user (a permission or a question);
	// stalled that it gave no sign of life for stallAfter; ended that it
	// is over. Each lets the computer sleep.
	waiting, stalled, ended bool
	// heard says a sign of life came since its fire: a dream that has
	// none yet may still wait for the chats to go quiet (Dreamer.Dream).
	heard bool
	awake *awake
}

// loadRunsLocked reads runs.json into memory.
func (s *Service) loadRunsLocked() error {
	var rows []runRow
	fresh, err := readJSON(filepath.Join(s.dir, runsName), &rows)
	if err != nil {
		return err
	}
	if fresh {
		rows = nil
	}
	s.runs = make([]*model.ScheduleRun, 0, len(rows))
	for _, w := range rows {
		s.runs = append(s.runs, &model.ScheduleRun{
			ID: w.ID, File: w.Schedule, Name: w.Name,
			Due: w.Due, Started: w.Started, Ended: w.Ended,
			Outcome: w.Outcome, Note: w.Note, Report: w.Report,
		})
	}
	return nil
}

// runRowsLocked is runs.json's rows as memory holds them.
func (s *Service) runRowsLocked() []runRow {
	rows := make([]runRow, 0, len(s.runs))
	for _, r := range s.runs {
		rows = append(rows, runRow{
			ID: r.ID, Schedule: r.File, Name: r.Name,
			Due: r.Due, Started: r.Started, Ended: r.Ended,
			Outcome: r.Outcome, Note: r.Note, Report: r.Report,
		})
	}
	return rows
}

// addRunLocked adds a row, dropping the oldest ended ones past
// keptRuns: missed and skipped rows first, as a long sleep logs many of
// them at once and a done run of today must stay to hold a once a day
// schedule back (ranOn). A schedule's newest ended row is never dropped
// first: it is the row's Last run and what Run now is offered beside.
func (s *Service) addRunLocked(rec *model.ScheduleRun) {
	s.runs = append(s.runs, rec)
	newest := map[string]*model.ScheduleRun{}
	for _, r := range s.runs {
		if !r.Ended.IsZero() {
			newest[r.File] = r
		}
	}
	s.pruneLocked(func(r *model.ScheduleRun) bool {
		return newest[r.File] != r && (r.Outcome == model.OutcomeMissed || r.Outcome == model.OutcomeSkipped)
	})
	s.pruneLocked(func(*model.ScheduleRun) bool { return true })
}

// pruneLocked drops the oldest ended rows drop picks until keptRuns are
// left, or none it picks are.
func (s *Service) pruneLocked(drop func(*model.ScheduleRun) bool) {
	for i := 0; len(s.runs) > keptRuns && i < len(s.runs); {
		if r := s.runs[i]; r.Ended.IsZero() || !drop(r) {
			i++
			continue
		}
		s.runs = slices.Delete(s.runs, i, i+1)
	}
}

// logRunLocked adds a run that ended as it was dealt with: missed,
// skipped, refused or with nothing to dream.
func (s *Service) logRunLocked(file, name string, due, now time.Time, outcome model.RunOutcome, note string) {
	s.addRunLocked(&model.ScheduleRun{
		ID: newID(), File: file, Name: name, Due: due, Ended: now,
		Outcome: outcome, Note: note,
	})
}

// newID is a run's id.
func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "r_" + hex.EncodeToString(b)
}

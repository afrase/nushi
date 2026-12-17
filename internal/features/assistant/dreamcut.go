package assistant

import (
	"context"
	"log/slog"
	"time"
)

// A dream's cut (ADR 0168): a dream turn that fails, is stopped, or that
// the daemon's end cut short is committed as "Dream, interrupted" and
// kept as an interrupted turn of its run.

// interruptedReport is the report of a dream's turn cut short, as the
// Memory page shows it.
const interruptedReport = "Interrupted before it ended. What it changed so far is kept."

// cutTime bounds the "Dream, interrupted" commit, which runs after the
// dream's own context ended.
const cutTime = time.Minute

func init() { //nolint:gochecknoinits // adds the dream's steps to Start and the home's checks through onStart and onCheck, the seams assistant.go keeps for them
	// A dream still in progress as the daemon starts was cut short by
	// its end: what it changed so far is committed as interrupted,
	// shared, as anything may have written the home while no daemon ran.
	onStart = append(onStart, func(ctx context.Context, s *Service) {
		if !s.current().DreamInProgress {
			return
		}
		slog.Info("a dream was cut short by the daemon's end")
		s.homeMu.Lock()
		defer s.homeMu.Unlock()
		s.dreamCutLocked(ctx, true)
	})
	onCheck = append(onCheck, func(ctx context.Context, s *Service) { s.cutAgain(ctx) })
}

// cutAgain tries again the cut of a dream whose "Dream, interrupted"
// commit failed, which stays in progress, holding Undo, Restore and
// Nushi's writes to the home off. Only while no dream runs: a run holds
// the Undo lock from start to end. The cut is shared, as the home may
// have been written since the dream was cut short.
func (s *Service) cutAgain(ctx context.Context) {
	if !s.current().DreamInProgress || !s.undo.mu.TryLock() {
		return
	}
	defer s.undo.mu.Unlock()
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if s.current().DreamInProgress {
		s.dreamCutLocked(ctx, true)
	}
}

// dreamCut ends a dream that didn't end normally, under the home lock.
func (s *Service) dreamCut(ctx context.Context) {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	s.dreamCutLocked(ctx, s.undo.shared.Load())
}

// dreamCutLocked commits what a dream that didn't end normally changed
// as "Dream, interrupted", so it is told apart from the user's edits,
// keeps a commit that changed something in dreams.json as an
// interrupted turn of its run, so the Memory page lists it and Undo
// reaches it, and ends the dream's progress; its offsets don't move.
// shared is the record's Shared. The commit runs past ctx's end, for at
// most cutTime. A commit that fails keeps the dream in progress, for
// the next check, dream or start to try again. Under the home lock.
func (s *Service) dreamCutLocked(ctx context.Context, shared bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cutTime)
	defer cancel()
	h, err := s.historyLocked(ctx)
	if err != nil {
		slog.Warn("the cut-short dream wasn't committed", "err", err)
		return
	}
	commit, changed, err := h.Commit(ctx, "Dream, interrupted")
	if err != nil {
		slog.Warn("the cut-short dream wasn't committed", "err", err)
		return
	}
	if turn := s.current().DreamTurn; turn != nil && changed {
		rec := *turn
		rec.Commit, rec.Ended, rec.Interrupted, rec.Report, rec.Shared = commit, s.now(), true, interruptedReport, shared
		if err := s.keepDreamLocked(ctx, h, rec); err != nil {
			slog.Warn("the cut-short dream wasn't kept in dreams.json", "err", err) // it is committed
		}
	}
	if err := s.update(func(st *state) { st.DreamInProgress, st.DreamTurn = false, nil }); err != nil {
		slog.Warn("the dream's end wasn't kept", "err", err)
	}
}

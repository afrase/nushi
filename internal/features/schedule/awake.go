package schedule

import (
	"log/slog"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// stallAfter is how long a run may go without a sign of life before it
// stops keeping the computer awake and, for the dream, holding a
// restart. The run is not stopped; its next sign of life takes both
// back.
const stallAfter = 15 * time.Minute

// awake keeps the computer awake for one run while it works: from its
// fire to its end, except while it waits on the user or has stalled.
type awake struct {
	// mu is held across starting or stopping the keep-awake process, so
	// a release and a take never cross. Taken before Service.mu.
	mu    sync.Mutex
	start func(why string) (stop func())
	why   string
	stop  func()
}

// newAwake is a run's keep-awake, not held yet; none without keepAwake.
func (s *Service) newAwake(why string) *awake {
	if s.keepAwake == nil {
		return nil
	}
	return &awake{start: s.keepAwake, why: why}
}

// syncAwake holds or releases r's keep-awake as its state says now.
func (s *Service) syncAwake(r *run) {
	a := r.awake
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s.mu.Lock()
	want := !r.ended && !r.waiting && !r.stalled
	s.mu.Unlock()
	switch {
	case want && a.stop == nil:
		a.stop = a.start(a.why)
	case !want && a.stop != nil:
		a.stop()
		a.stop = nil
	}
}

// letGo ends r's keep-awake for good: each run's one deferred call.
func (s *Service) letGo(r *run) {
	s.mu.Lock()
	r.ended = true
	s.mu.Unlock()
	s.syncAwake(r)
}

// showLocked puts a live run's state in its row: "waiting" while it
// waits on the user, "stalled" after stallAfter with no sign of life.
// It says whether the row changed.
func (r *run) showLocked() bool {
	var o model.RunOutcome
	switch {
	case r.waiting && !r.rec.Started.IsZero():
		o = model.OutcomeWaiting
	case r.stalled:
		o = model.OutcomeStalled
	}
	if r.rec.Outcome == o {
		return false
	}
	r.rec.Outcome = o
	return true
}

// stalls marks the runs with no sign of life for stallAfter as stalled:
// they let the computer sleep, and the dream no longer holds a restart.
// Counted on ticks against the wall clock. A dream with no sign of life
// yet while a turn of the chat or its focus chat runs is waiting for it
// to end (Dreamer.Dream), not stalled: its count starts once they are
// quiet.
func (s *Service) stalls(now time.Time) {
	// Activity can resume before we log the stall. Keep the time that
	// made this tick mark the run stalled.
	type stall struct {
		r     *run
		since time.Time
	}
	var stalled []stall
	quiet := s.dreamer.Quiet()
	s.mu.Lock()
	for _, r := range s.live {
		if r.dream && !r.heard && !quiet {
			r.last = now
			continue
		}
		if r.waiting || r.stalled || now.Sub(r.last) < stallAfter {
			continue
		}
		r.stalled = true
		r.showLocked()
		stalled = append(stalled, stall{r, r.last})
	}
	s.mu.Unlock()
	for _, st := range stalled {
		slog.Info("scheduled run stalled", "file", st.r.rec.File, "quiet since", st.since)
		s.syncAwake(st.r)
	}
	if len(stalled) > 0 {
		s.changed()
	}
}

// livelyLocked is a sign of life from r: a stalled run is taken back.
// It says whether its row changed.
func (s *Service) livelyLocked(r *run, now time.Time) bool {
	r.last, r.heard = now, true
	if !r.stalled {
		return false
	}
	r.stalled = false
	r.showLocked()
	return true
}

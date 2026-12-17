package schedule

import (
	"context"
	"log/slog"

	"github.com/afrase/nushi/internal/model"
)

// Follow follows the assistant's chat: whether a turn runs, a scheduled
// prompt starting its turn, each sign of life of a run, and each turn's
// end, when it reads schedules/ again and adds the notices the turn
// earned.
func (s *Service) Follow(e model.Event) {
	if e.ChatID == "" {
		return
	}
	if chatID, ok := s.home.Active(); !ok || e.ChatID != chatID {
		return
	}
	now := s.now()
	changed, ended := false, false
	var runs []*run
	s.mu.Lock()
	// Only the user message a schedule sent starts its run: a missed-run
	// notice carries the schedule's name too.
	if it := e.Item; it != nil && it.Kind == model.UserMessage && it.Scheduled != "" && !e.Append {
		if r := s.queuedLocked(it.Scheduled); r != nil {
			r.rec.Started, changed = now, true
		}
	}
	for _, r := range s.live {
		if r.dream {
			continue
		}
		changed = s.livelyLocked(r, now) || changed
		if st := e.Status; st != nil {
			// While the chat waits on the user the run lets the computer
			// sleep: nothing happens until the user answers.
			r.waiting = st.Waiting
		}
		changed = r.showLocked() || changed
		runs = append(runs, r)
	}
	if st := e.Status; st != nil {
		s.busy = st.Busy || st.Waiting
		ended = st.Ended != model.NotEnded
	}
	s.mu.Unlock()
	for _, r := range runs {
		s.syncAwake(r)
	}
	if changed {
		s.changed()
	}
	if ended {
		s.turnEnded(s.ctx, e.ChatID)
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

// turnEnded reads schedules/ at a turn's end: what changed since the
// last read was the turn's doing, most likely the agent writing a file
// as asked, so it gets a notice at the end of the turn, with the changes
// ticks found while it ran. The notices are drawn by the app and never
// sent to the agent.
func (s *Service) turnEnded(ctx context.Context, chatID string) {
	s.step.Lock()
	defer s.step.Unlock()
	if !s.ticking() {
		return
	}
	changes := s.read(ctx, s.now())
	s.mu.Lock()
	s.notices = append(s.notices, words(changes)...)
	notices := s.notices
	s.notices = nil
	s.mu.Unlock()
	for _, text := range notices {
		if err := s.chat.AddNotice(chatID, model.NoticeSchedule, text); err != nil {
			slog.Warn("schedule notice not added", "err", err)
		}
	}
}

// keepNotices keeps the changes a tick found while a turn ran, for that
// turn's end. One found while the chat is idle (an edit in Files) gets
// none.
func (s *Service) keepNotices(changes []change) {
	if len(changes) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		s.notices = append(s.notices, words(changes)...)
	}
}

// words are the notices' texts: "Schedule added: Morning prep".
func words(changes []change) []string {
	out := make([]string, 0, len(changes))
	for _, c := range changes {
		out = append(out, "Schedule "+c.kind+": "+c.name)
	}
	return out
}

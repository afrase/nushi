package schedule

import (
	"log/slog"
	"maps"
	"slices"
	"time"
)

// missOffer is a missed slot to offer in the chat: the newest missed
// slot of its schedule, with the schedule's name.
type missOffer struct {
	name string
	slot time.Time
}

// offerLocked keeps file's missed slot to offer once the lock is let
// go: the newest of the schedule's, so a tick that logs several misses
// of one schedule offers one. The dream runs late and is never offered.
func (s *Service) offerLocked(file, name string, slot time.Time) {
	if file == dreamFile {
		return
	}
	if o, ok := s.offered[file]; ok && !slot.After(o.slot) {
		return
	}
	if s.offered == nil {
		s.offered = map[string]missOffer{}
	}
	s.offered[file] = missOffer{name: name, slot: slot}
}

// offerMissed posts the missed slots gathered as notices in the chat,
// each with Run now, one per schedule (the chat replaces that schedule's
// earlier one). Nothing is posted while offers are off or the assistant
// is; the missed rows stay either way. It is called with the scheduler's
// lock let go, since the offers call into the chats. A notice never runs
// anything by itself: only a press of its Run now does.
func (s *Service) offerMissed() {
	now, loc := s.now(), s.clock.Zone()
	s.mu.Lock()
	pending, offers, on := s.offered, s.offers, s.on && !s.closed
	s.offered = nil
	s.mu.Unlock()
	if len(pending) == 0 || offers == nil || !on || !offers.OffersOn() {
		return
	}
	chatID, ok := s.home.Active()
	if !ok {
		return
	}
	for _, file := range slices.Sorted(maps.Keys(pending)) {
		o := pending[file]
		if err := offers.AddRunOffer(chatID, file, o.name, missedText(o.name, o.slot, now, loc)); err != nil {
			slog.Warn("missed run not offered", "file", file, "err", err)
		}
	}
}

// missedText is a missed slot's notice: "Morning prep did not run at
// 08:47. Run it now?", with the day ("on Mon 14 Dec at 08:47") when the
// slot was not today.
func missedText(name string, slot, now time.Time, loc *time.Location) string {
	slot, now = slot.In(loc), now.In(loc)
	when := "at " + slot.Format("15:04")
	if y, m, d := slot.Date(); y != now.Year() || m != now.Month() || d != now.Day() {
		when = "on " + slot.Format("Mon 2 Jan") + " " + when
	}
	return name + " did not run " + when + ". Run it now?"
}

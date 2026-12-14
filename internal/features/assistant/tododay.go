package assistant

import (
	"time"
)

// The list's day starts at 04:00 in the assistant's zone: a late night's
// work still belongs to the day before. Every date word, pick, stale
// check and snooze uses it, so an item is never "due today" in Today
// and "late" in Next at once.

// dayStartHour is the hour the list's day starts at.
const dayStartHour = 4

// dayOf is the list's day of t in zone, YYYY-MM-DD: t's local date, the
// day before when the wall clock reads before 04:00. It reads the wall
// clock, so a night whose clocks change still turns at 04:00.
func dayOf(t time.Time, zone *time.Location) string {
	lt := t.In(zone)
	if lt.Hour() < dayStartHour {
		lt = time.Date(lt.Year(), lt.Month(), lt.Day()-1, 12, 0, 0, 0, zone)
	}
	return lt.Format(dateLayout)
}

// todoDay is the list's day now.
func (s *Service) todoDay() string { return dayOf(s.now(), s.zone()) }

// todayPicks are the day's three: the first three open items, in file
// order, that carry today: day and are neither in Someday nor snoozed
// past it. More carried by a hand edit show in Next.
func todayPicks(d *todoDoc, day string) []todoItem {
	var picks []todoItem
	for _, it := range d.items {
		if len(picks) < 3 && !it.Done && it.Keys.Today == day && it.Section != secSomeday && it.Keys.Snooze <= day {
			picks = append(picks, it)
		}
	}
	return picks
}

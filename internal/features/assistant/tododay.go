package assistant

import "time"

// The list's day starts at 04:00 in the assistant's zone: a late night's
// work still belongs to the day before. Every date word and late mark
// uses it, so an item is never "due today" on one view and "late" on
// another.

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

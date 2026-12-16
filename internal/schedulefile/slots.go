package schedulefile

import (
	"hash/fnv"
	"time"
)

// reach is how many days Latest and Next look back or ahead: a week, so
// a schedule on one weekday finds last week's, and one more day for a
// slot that daylight saving moves across midnight.
const reach = 8

// Latest is the latest slot at or before now, in loc; false when there is
// none (a once still ahead).
//
// Each slot is built with time.Date in loc from its day and time, and
// days step as calendar days, never as 24 hours, so a slot keeps its wall
// time across a daylight saving change. A time in a spring-forward gap
// runs just after the gap: 02:30 on 2026-03-08 in New York is 03:30 EDT
// (Date.at says why). A time in a repeated fall-back hour is one slot, at
// one of the two instants; Go does not promise which.
func (w When) Latest(file string, now time.Time, loc *time.Location) (time.Time, bool) {
	if w.Kind == KindOnce {
		at := w.once(loc)
		if at.After(now) {
			return time.Time{}, false
		}
		return at, true
	}
	now = now.In(loc)
	y, m, d := now.Date()
	var latest time.Time
	found := false
	for k := range reach + 1 {
		for _, slot := range w.slotsOn(file, civil(y, m, d-k), loc) {
			if !slot.After(now) && (!found || slot.After(latest)) {
				latest, found = slot, true
			}
		}
	}
	return latest, found
}

// Next is the first slot after now, in loc; false when there is none (a
// once that has passed). For KindSometime, start and end are the window
// of that slot's day instead, which may have begun already: the app shows
// "08:00 to 10:00", not the minute Sometime picks. end is the zero time
// for the other kinds.
func (w When) Next(file string, now time.Time, loc *time.Location) (start, end time.Time, ok bool) {
	if w.Kind == KindOnce {
		at := w.once(loc)
		if !at.After(now) {
			return time.Time{}, time.Time{}, false
		}
		return at, time.Time{}, true
	}
	now = now.In(loc)
	y, m, d := now.Date()
	var day Date
	for k := range reach + 1 {
		on := civil(y, m, d+k)
		for _, slot := range w.slotsOn(file, on, loc) {
			if slot.After(now) && (!ok || slot.Before(start)) {
				start, day, ok = slot, on, true
			}
		}
	}
	if ok && w.Kind == KindSometime {
		return day.at(w.From, loc), day.at(w.To, loc), true
	}
	return start, time.Time{}, ok
}

// NextDay is the first slot on a calendar day after now's, in loc, as
// Next gives it: what follows a day whose slots are all to be skipped
// ("once a day: true" when the schedule ran that day). The day after
// starts at its midnight placed as slots are (Date.at), so a midnight a
// spring-forward gap skips still starts it.
func (w When) NextDay(file string, now time.Time, loc *time.Location) (start, end time.Time, ok bool) {
	y, m, d := now.In(loc).Date()
	return w.Next(file, civil(y, m, d+1).at(0, loc).Add(-time.Nanosecond), loc)
}

// WindowEnd is the end of a "sometime" window on slot's day, in loc,
// placed as its slots are (Date.at): an end in a spring-forward gap moves
// past it, so it never comes before a slot of its own window.
func (w When) WindowEnd(slot time.Time, loc *time.Location) time.Time {
	y, m, d := slot.In(loc).Date()
	return Date{Year: y, Month: m, Day: d}.at(w.To, loc)
}

// Sometime is the minute of the day in [from, to) at which a "sometime"
// schedule runs on day's date: from + FNV-1a of the file's name and the
// date, mod the window. The same day always gets the same minute, so a
// restart does not move it.
func Sometime(file string, day time.Time, from, to int) int {
	if to <= from {
		return from
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(file + " " + day.Format(time.DateOnly)))
	return from + int(h.Sum32()%uint32(to-from)) //nolint:gosec // to-from is a window inside one day, 1 to 1439 minutes
}

// slotsOn is the when's slots on a day, in loc; none on a day it skips.
// A fall-back day may hold two at the same instant, which Latest and
// Next treat as one.
func (w When) slotsOn(file string, day Date, loc *time.Location) []time.Time {
	if !w.Days.Has(day.noon().Weekday()) {
		return nil
	}
	switch w.Kind {
	case KindAt:
		return []time.Time{day.at(w.From, loc)}
	case KindSometime:
		return []time.Time{day.at(Sometime(file, day.noon(), w.From, w.To), loc)}
	case KindEvery:
		var slots []time.Time
		for minute := w.From; minute <= w.To; minute += w.Hours * 60 {
			slots = append(slots, day.at(minute, loc))
		}
		return slots
	case KindOnce:
	}
	return nil
}

// once is KindOnce's one slot in loc.
func (w When) once(loc *time.Location) time.Time {
	return w.Date.at(w.From, loc)
}

// civil is the calendar day y-m-d, with d out of its month's range moved
// into the next or last month as time.Date does.
func civil(y int, m time.Month, d int) Date {
	y, m, d = time.Date(y, m, d, 12, 0, 0, 0, time.UTC).Date()
	return Date{Year: y, Month: m, Day: d}
}

// at is the instant of minute (after midnight) on the day in loc. A time
// that a spring-forward gap skips is moved past the gap by its length,
// never before it: 02:30 on 2026-03-08 in New York is 03:30 EDT. Go's
// time.Date gives 01:30 EST there (go1.27), a run before the time the
// file says, so the wall clock it gives is checked against the one asked
// for. A time a fall-back hour repeats is whichever of the two time.Date
// picks; Go does not promise which.
func (d Date) at(minute int, loc *time.Location) time.Time {
	t := time.Date(d.Year, d.Month, d.Day, minute/60, minute%60, 0, 0, loc)
	asked := time.Date(d.Year, d.Month, d.Day, minute/60, minute%60, 0, 0, time.UTC)
	got := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC)
	if got.Before(asked) {
		t = t.Add(asked.Sub(got))
	}
	return t
}

// noon is the day at noon UTC, for its weekday and its date's text in no
// zone's daylight saving.
func (d Date) noon() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC)
}

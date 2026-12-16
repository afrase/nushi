package schedulefile

import (
	"testing"
	"time"

	// The zone database built in, so the zones load on any test machine,
	// whatever its system has.
	_ "time/tzdata"
)

func newYork(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestSometime(t *testing.T) {
	tests := []struct {
		file, day string
		want      int
	}{
		{"morning-prep.md", "2026-12-14", 8*60 + 32},
		{"morning-prep.md", "2026-12-15", 9*60 + 31},
		{"inbox-sweep.md", "2026-12-15", 8*60 + 36},
		{"weekly-review.md", "2027-01-08", 8*60 + 34},
	}
	ny := newYork(t)
	for _, tt := range tests {
		day, err := time.ParseInLocation(time.DateOnly, tt.day, ny)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if got := Sometime(tt.file, day, 8*60, 10*60); got != tt.want {
				t.Errorf("Sometime(%s, %s) = %s, want %s", tt.file, tt.day, clock(got), clock(tt.want))
			}
		}
		// Only the date counts, not the hour or the zone it is given in.
		late := time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 0, 0, time.UTC)
		if got := Sometime(tt.file, late, 8*60, 10*60); got != tt.want {
			t.Errorf("Sometime(%s, %s late, UTC) = %s, want %s", tt.file, tt.day, clock(got), clock(tt.want))
		}
	}
}

func TestSometimeStaysInItsWindow(t *testing.T) {
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	seen := map[int]bool{}
	for k := range 400 {
		got := Sometime("inbox-sweep.md", start.AddDate(0, 0, k), 8*60, 8*60+5)
		if got < 8*60 || got >= 8*60+5 {
			t.Fatalf("day %d: Sometime = %s, outside 08:00-08:05", k, clock(got))
		}
		seen[got] = true
	}
	if len(seen) != 5 {
		t.Errorf("400 days used %d of the window's 5 minutes", len(seen))
	}
	if got := Sometime("a.md", start, 9*60, 9*60); got != 9*60 {
		t.Errorf("an empty window gave %s", clock(got))
	}
}

func TestLatestAndNext(t *testing.T) {
	ny := newYork(t)
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, ny)
	}
	dec := func(day, hour, minute int) time.Time { return at(time.December, day, hour, minute) }
	none := time.Time{}
	// 2026-12-14 is a Monday.
	tests := []struct {
		name, when, file string
		now              time.Time
		latest           time.Time
		start, end       time.Time
	}{
		{"exactly at a slot", "daily 07:30", "a.md", dec(14, 7, 30), dec(14, 7, 30), dec(15, 7, 30), none},
		{"a minute before", "daily 07:30", "a.md", dec(14, 7, 29), dec(13, 7, 30), dec(14, 7, 30), none},
		{"now in another zone", "daily 07:30", "a.md", dec(14, 7, 29).UTC(), dec(13, 7, 30), dec(14, 7, 30), none},
		{"across midnight", "daily 23:30", "a.md", dec(15, 0, 10), dec(14, 23, 30), dec(15, 23, 30), none},
		{"over a weekend", "weekdays 09:00", "a.md", dec(14, 0, 5), dec(11, 9, 0), dec(14, 9, 0), none},
		{"a week back", "sun 10:00", "a.md", dec(19, 12, 0), dec(13, 10, 0), dec(20, 10, 0), none},
		{"once in the past", "once 2026-12-01 09:00", "a.md", dec(14, 9, 0), dec(1, 9, 0), none, none},
		{"once ahead", "once 2026-12-18 09:00", "a.md", dec(14, 9, 0), none, dec(18, 9, 0), none},
		{"exactly at once", "once 2026-12-18 09:00", "a.md", dec(18, 9, 0), dec(18, 9, 0), none, none},
		{"every 3h at its window's end", "daily every 3h 09:00-18:00", "a.md", dec(14, 18, 0), dec(14, 18, 0), dec(15, 9, 0), none},
		{"every 3h a minute before its end", "daily every 3h 09:00-18:00", "a.md", dec(14, 17, 59), dec(14, 15, 0), dec(14, 18, 0), none},
		{"every 3h before its window", "daily every 3h 09:00-18:00", "a.md", dec(14, 8, 59), dec(13, 18, 0), dec(14, 9, 0), none},
		{"every 4h, the end off its step", "daily every 4h 09:00-18:00", "a.md", dec(14, 18, 0), dec(14, 17, 0), dec(15, 9, 0), none},
		{"sometime, exactly at its minute", "weekdays sometime 08:00-10:00", "morning-prep.md", dec(14, 8, 32), dec(14, 8, 32), dec(15, 8, 0), dec(15, 10, 0)},
		{"sometime, inside the window before its minute", "weekdays sometime 08:00-10:00", "morning-prep.md", dec(14, 8, 31),
			dec(11, 8, 0).Add(time.Duration(Sometime("morning-prep.md", dec(11, 0, 0), 8*60, 10*60)-8*60) * time.Minute),
			dec(14, 8, 0), dec(14, 10, 0)},
		{"sometime, over a weekend", "weekdays sometime 08:00-10:00", "morning-prep.md", dec(18, 10, 30),
			dec(18, 8, 0).Add(time.Duration(Sometime("morning-prep.md", dec(18, 0, 0), 8*60, 10*60)-8*60) * time.Minute),
			dec(21, 8, 0), dec(21, 10, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, err := ParseWhen(tt.when)
			if err != nil {
				t.Fatal(err)
			}
			latest, ok := w.Latest(tt.file, tt.now, ny)
			if ok != !tt.latest.IsZero() || !latest.Equal(tt.latest) {
				t.Errorf("Latest = %v, %v; want %v", latest, ok, tt.latest)
			}
			start, end, ok := w.Next(tt.file, tt.now, ny)
			if ok != !tt.start.IsZero() || !start.Equal(tt.start) || !end.Equal(tt.end) {
				t.Errorf("Next = %v to %v, %v; want %v to %v", start, end, ok, tt.start, tt.end)
			}
		})
	}
}

// walk is every slot from just after from up to until, by Next.
func walk(t *testing.T, w When, from, until time.Time, loc *time.Location) []time.Time {
	t.Helper()
	var slots []time.Time
	for now := from; ; {
		next, _, ok := w.Next("a.md", now, loc)
		if !ok || next.After(until) {
			return slots
		}
		if !next.After(now) {
			t.Fatalf("Next(%v) = %v, not after it", now, next)
		}
		slots = append(slots, next)
		if len(slots) > 100 {
			t.Fatal("walked over 100 slots")
		}
		now = next
	}
}

func TestSpringForward(t *testing.T) {
	ny := newYork(t)
	// 2026-03-08: New York's clocks go from 02:00 EST to 03:00 EDT.
	midnight := time.Date(2026, time.March, 8, 0, 0, 0, 0, ny)
	gap, err := ParseWhen("daily 02:30")
	if err != nil {
		t.Fatal(err)
	}
	next, _, _ := gap.Next("a.md", midnight, ny)
	if want := time.Date(2026, time.March, 8, 7, 30, 0, 0, time.UTC); !next.Equal(want) {
		t.Errorf("02:30 on the day it doesn't exist = %v, want %v (03:30 EDT)", next, want)
	}
	if latest, ok := gap.Latest("a.md", next, ny); !ok || !latest.Equal(next) {
		t.Errorf("Latest at that slot = %v, %v", latest, ok)
	}

	// Where time.Date already puts a gap's time after the gap (Lord Howe
	// Island's half-hour change on 2026-10-04), it stays there.
	howe, err := time.LoadLocation("Australia/Lord_Howe")
	if err != nil {
		t.Fatal(err)
	}
	two, err := ParseWhen("daily 02:00")
	if err != nil {
		t.Fatal(err)
	}
	next, _, _ = two.Next("a.md", time.Date(2026, time.October, 4, 0, 0, 0, 0, howe), howe)
	if want := time.Date(2026, time.October, 3, 15, 30, 0, 0, time.UTC); !next.Equal(want) {
		t.Errorf("02:00 in Lord Howe's gap = %v, want %v (02:30 +11)", next, want)
	}

	// A wall time keeps its wall time across the change.
	nine, err := ParseWhen("daily 09:00")
	if err != nil {
		t.Fatal(err)
	}
	slots := walk(t, nine, time.Date(2026, time.March, 7, 0, 0, 0, 0, ny), time.Date(2026, time.March, 9, 0, 0, 0, 0, ny), ny)
	want := []time.Time{time.Date(2026, time.March, 7, 14, 0, 0, 0, time.UTC), time.Date(2026, time.March, 8, 13, 0, 0, 0, time.UTC)}
	if !sameTimes(slots, want) {
		t.Errorf("09:00 across the change = %v, want %v", slots, want)
	}

	// 02:00 lands on 03:00, which is a slot already: one run, not two.
	hourly, err := ParseWhen("daily every 1h 01:00-04:00")
	if err != nil {
		t.Fatal(err)
	}
	slots = walk(t, hourly, midnight, time.Date(2026, time.March, 8, 12, 0, 0, 0, ny), ny)
	want = []time.Time{
		time.Date(2026, time.March, 8, 6, 0, 0, 0, time.UTC),
		time.Date(2026, time.March, 8, 7, 0, 0, 0, time.UTC),
		time.Date(2026, time.March, 8, 8, 0, 0, 0, time.UTC),
	}
	if !sameTimes(slots, want) {
		t.Errorf("every 1h across the change = %v, want %v", slots, want)
	}
}

func TestFallBack(t *testing.T) {
	ny := newYork(t)
	// 2026-11-01: New York's clocks go from 02:00 EDT back to 01:00 EST,
	// so 01:30 happens twice. Go does not promise which one time.Date
	// gives, so only the count is checked.
	from := time.Date(2026, time.October, 31, 12, 0, 0, 0, ny)
	until := time.Date(2026, time.November, 2, 0, 0, 0, 0, ny)
	onTheDay := func(slots []time.Time) int {
		n := 0
		for _, s := range slots {
			if y, m, d := s.In(ny).Date(); y == 2026 && m == time.November && d == 1 {
				n++
			}
		}
		return n
	}
	twice, err := ParseWhen("daily 01:30")
	if err != nil {
		t.Fatal(err)
	}
	if n := onTheDay(walk(t, twice, from, until, ny)); n != 1 {
		t.Errorf("01:30 on the fall-back day gave %d slots, want 1", n)
	}
	hourly, err := ParseWhen("daily every 1h 00:00-03:00")
	if err != nil {
		t.Fatal(err)
	}
	if n := onTheDay(walk(t, hourly, from, until, ny)); n != 4 {
		t.Errorf("every 1h 00:00-03:00 on the fall-back day gave %d slots, want 4", n)
	}
}

func sameTimes(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

func TestNextDay(t *testing.T) {
	ny := newYork(t)
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, when string
		now        time.Time
		loc        *time.Location
		start, end time.Time
		ok         bool
	}{
		{
			"a slot later today is passed over", "daily every 3h 09:00-18:00",
			time.Date(2026, time.December, 14, 10, 0, 0, 0, ny), ny,
			time.Date(2026, time.December, 15, 9, 0, 0, 0, ny), time.Time{}, true,
		},
		{
			"just before midnight, the next day's first", "daily 00:00",
			time.Date(2026, time.December, 14, 23, 59, 0, 0, ny), ny,
			time.Date(2026, time.December, 15, 0, 0, 0, 0, ny), time.Time{}, true,
		},
		{
			"Friday to Monday", "weekdays 07:00",
			time.Date(2026, time.December, 18, 6, 0, 0, 0, ny), ny,
			time.Date(2026, time.December, 21, 7, 0, 0, 0, ny), time.Time{}, true,
		},
		{
			"a sometime window, the next day's", "daily sometime 08:00-10:00",
			time.Date(2026, time.December, 14, 6, 0, 0, 0, ny), ny,
			time.Date(2026, time.December, 15, 8, 0, 0, 0, ny), time.Date(2026, time.December, 15, 10, 0, 0, 0, ny), true,
		},
		{
			// 2026-03-08: 02:00 EST to 03:00 EDT.
			"the day the clocks spring forward", "daily 09:00",
			time.Date(2026, time.March, 7, 22, 0, 0, 0, ny), ny,
			time.Date(2026, time.March, 8, 13, 0, 0, 0, time.UTC), time.Time{}, true,
		},
		{
			// 2026-09-06: Santiago's midnight is skipped, 00:00 to 01:00.
			"a midnight that doesn't exist", "daily 01:15",
			time.Date(2026, time.September, 5, 23, 0, 0, 0, santiago), santiago,
			time.Date(2026, time.September, 6, 1, 15, 0, 0, santiago), time.Time{}, true,
		},
		{
			// time.Date puts that midnight at 23:00 the day before: a
			// slot at 23:30 then would count as the next day's.
			"a late slot before a midnight that doesn't exist", "daily 23:30",
			time.Date(2026, time.September, 5, 22, 0, 0, 0, santiago), santiago,
			time.Date(2026, time.September, 6, 23, 30, 0, 0, santiago), time.Time{}, true,
		},
		{
			"a once today has none after", "once 2026-12-14 18:00",
			time.Date(2026, time.December, 14, 10, 0, 0, 0, ny), ny,
			time.Time{}, time.Time{}, false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, err := ParseWhen(tt.when)
			if err != nil {
				t.Fatal(err)
			}
			start, end, ok := w.NextDay("a.md", tt.now, tt.loc)
			if ok != tt.ok || !start.Equal(tt.start) || !end.Equal(tt.end) {
				t.Errorf("NextDay = %v, %v, %v, want %v, %v, %v", start, end, ok, tt.start, tt.end, tt.ok)
			}
		})
	}
}

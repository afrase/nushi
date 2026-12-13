package schedulefile

import (
	"strconv"
	"strings"
	"time"
)

// When is a schedule's when line, read: days first, then the time.
//
//	daily 07:30 | weekdays 09:00 | weekends 10:00 | mon,thu 17:00
//	weekdays sometime 08:00-10:00   (a different minute each day)
//	daily every 3h 09:00-18:00      (09:00, 12:00, 15:00 and 18:00)
//	once 2026-12-18 09:00
//
// Times are 24-hour local times. A window does not cross midnight.
type When struct {
	// Kind is the form.
	Kind Kind
	// Days are the days it runs on; none for KindOnce.
	Days Days
	// From is the time, or the window's start, in minutes after midnight.
	From int
	// To is the window's end in minutes after midnight, for KindSometime
	// and KindEvery.
	To int
	// Hours is KindEvery's step.
	Hours int
	// Date is KindOnce's day.
	Date Date
}

// Kind is a when's form.
type Kind string

// The forms of a when.
const (
	// KindAt runs at a time on each of its days.
	KindAt Kind = "at"
	// KindSometime runs once on each of its days, at a minute inside its
	// window that Sometime picks.
	KindSometime Kind = "sometime"
	// KindEvery runs at its window's start, then every Hours hours up to
	// and at its end, on each of its days.
	KindEvery Kind = "every"
	// KindOnce runs once, at a time on its Date.
	KindOnce Kind = "once"
)

// Days is a set of weekdays, a bit for each time.Weekday.
type Days uint8

// The day words.
const (
	Weekdays = Days(1<<time.Monday | 1<<time.Tuesday | 1<<time.Wednesday | 1<<time.Thursday | 1<<time.Friday)
	Weekends = Days(1<<time.Saturday | 1<<time.Sunday)
	Daily    = Weekdays | Weekends
)

// Has says whether d holds the day.
func (d Days) Has(day time.Weekday) bool { return d&(1<<day) != 0 }

// Date is a day on the calendar, in no zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// dayNames are the short day names of a comma list, in a week's order
// from Monday.
var dayNames = []struct {
	name string
	day  time.Weekday
}{
	{"mon", time.Monday}, {"tue", time.Tuesday}, {"wed", time.Wednesday},
	{"thu", time.Thursday}, {"fri", time.Friday}, {"sat", time.Saturday}, {"sun", time.Sunday},
}

// ParseWhen reads a when line. Its error is a ReadError, one sentence the
// app shows as it is.
func ParseWhen(s string) (When, error) {
	words := strings.Fields(strings.ToLower(s))
	if len(words) == 0 {
		return When{}, ReadError("The when is empty.")
	}
	if words[0] == "once" {
		return parseOnce(s, words[1:])
	}
	days, rest, err := parseDays(words)
	if err != nil {
		return When{}, err
	}
	if len(rest) == 0 {
		return When{}, ReadError(quote(strings.TrimSpace(s)) + " needs a time, like weekdays 09:00.")
	}
	w := When{Days: days}
	switch rest[0] {
	case "sometime":
		w.Kind = KindSometime
		w.From, w.To, err = parseWindow(rest[1:])
	case "every":
		w.Kind = KindEvery
		if len(rest) < 2 {
			return When{}, ReadError("Every needs hours and a window, like every 3h 09:00-18:00.")
		}
		if w.Hours, err = parseHours(rest[1]); err != nil {
			return When{}, err
		}
		w.From, w.To, err = parseWindow(rest[2:])
	default:
		w.Kind = KindAt
		if w.From, err = parseTime(rest[0]); err != nil {
			return When{}, err
		}
		err = noMore(rest[1:])
	}
	if err != nil {
		return When{}, err
	}
	return w, nil
}

// parseOnce reads what follows "once": a date and a time.
func parseOnce(s string, words []string) (When, error) {
	if len(words) < 2 {
		return When{}, ReadError(quote(strings.TrimSpace(s)) + " needs a date and a time, like once 2026-12-18 09:00.")
	}
	date, err := parseDate(words[0])
	if err != nil {
		return When{}, err
	}
	at, err := parseTime(words[1])
	if err != nil {
		return When{}, err
	}
	if err := noMore(words[2:]); err != nil {
		return When{}, err
	}
	return When{Kind: KindOnce, From: at, Date: date}, nil
}

// parseDays reads the days at the start of words and returns the words
// after them. A comma list may have spaces after its commas.
func parseDays(words []string) (Days, []string, error) {
	list := words[0]
	rest := words[1:]
	for strings.HasSuffix(list, ",") && len(rest) > 0 {
		list += rest[0]
		rest = rest[1:]
	}
	switch list {
	case "daily":
		return Daily, rest, nil
	case "weekdays":
		return Weekdays, rest, nil
	case "weekends":
		return Weekends, rest, nil
	}
	var days Days
	for name := range strings.SplitSeq(list, ",") {
		if name == "" {
			return 0, nil, ReadError(quote(list) + " has an extra comma.")
		}
		day, ok := dayNamed(name)
		if !ok {
			return 0, nil, ReadError(quote(name) + " is not a day; use daily, weekdays, weekends, or mon to sun with commas.")
		}
		days |= 1 << day
	}
	return days, rest, nil
}

// dayNamed is the day a short name such as "mon" names.
func dayNamed(name string) (time.Weekday, bool) {
	for _, d := range dayNames {
		if d.name == name {
			return d.day, true
		}
	}
	return 0, false
}

// parseTime reads a 24-hour HH:MM (or H:MM) as minutes after midnight.
func parseTime(s string) (int, error) {
	bad := ReadError(quote(s) + " is not a time like 05:00.")
	hh, mm, ok := strings.Cut(s, ":")
	if !ok || len(hh) < 1 || len(hh) > 2 || len(mm) != 2 {
		return 0, bad
	}
	h, ok1 := digits(hh)
	m, ok2 := digits(mm)
	if !ok1 || !ok2 || h > 23 || m > 59 {
		return 0, bad
	}
	return h*60 + m, nil
}

// parseWindow reads A-B, a window inside one day, from the last words of
// a when; spaces around the dash are fine.
func parseWindow(words []string) (from, to int, err error) {
	s := strings.Join(words, "")
	if s == "" {
		return 0, 0, ReadError("A window is missing, like 08:00-10:00.")
	}
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		return 0, 0, ReadError(quote(strings.Join(words, " ")) + " is not a window like 08:00-10:00.")
	}
	if from, err = parseTime(a); err != nil {
		return 0, 0, err
	}
	if to, err = parseTime(b); err != nil {
		return 0, 0, err
	}
	if to <= from {
		return 0, 0, ReadError("The window " + a + "-" + b + " ends before it starts; a window can't cross midnight.")
	}
	return from, to, nil
}

// parseHours reads every's step, such as 3h: 1 to 23 hours.
func parseHours(s string) (int, error) {
	n, ok := digits(strings.TrimSuffix(s, "h"))
	if !ok || !strings.HasSuffix(s, "h") || n < 1 || n > 23 {
		return 0, ReadError(quote(s) + " is not a number of hours like 3h.")
	}
	return n, nil
}

// parseDate reads YYYY-MM-DD, a day that exists.
func parseDate(s string) (Date, error) {
	bad := ReadError(quote(s) + " is not a date like 2026-12-18.")
	parts := strings.Split(s, "-")
	if len(parts) != 3 || len(parts[0]) != 4 || len(parts[1]) != 2 || len(parts[2]) != 2 {
		return Date{}, bad
	}
	y, ok1 := digits(parts[0])
	m, ok2 := digits(parts[1])
	d, ok3 := digits(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return Date{}, bad
	}
	// time.Date moves 2026-02-30 to March; a day that moved isn't one.
	t := time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.UTC)
	if t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return Date{}, bad
	}
	return Date{Year: y, Month: time.Month(m), Day: d}, nil
}

// noMore refuses words left after a complete when.
func noMore(words []string) error {
	if len(words) == 0 {
		return nil
	}
	return ReadError(quote(strings.Join(words, " ")) + " is left over after the time.")
}

// digits reads s as a number of ASCII digits only.
func digits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

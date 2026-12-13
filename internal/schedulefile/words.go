package schedulefile

import (
	"fmt"
	"strings"
	"time"
)

// Words is the when in plain words for the app: "Weekdays, sometime
// 08:00 to 10:00", "Mon and Thu at 17:00", "Daily, every 3 hours from
// 09:00 to 18:00", "Once, Fri 18 Dec 2026 at 09:00".
func (w When) Words() string {
	switch w.Kind {
	case KindAt:
		return w.Days.Words() + " at " + clock(w.From)
	case KindSometime:
		return w.Days.Words() + ", sometime " + clock(w.From) + " to " + clock(w.To)
	case KindEvery:
		step := "every hour"
		if w.Hours > 1 {
			step = fmt.Sprintf("every %d hours", w.Hours)
		}
		return w.Days.Words() + ", " + step + " from " + clock(w.From) + " to " + clock(w.To)
	case KindOnce:
		day := time.Date(w.Date.Year, w.Date.Month, w.Date.Day, 12, 0, 0, 0, time.UTC)
		return "Once, " + day.Format("Mon 2 Jan 2006") + " at " + clock(w.From)
	}
	return ""
}

// Words is the days in plain words: Daily, Weekdays, Weekends, or a list
// from Monday such as "Mon, Wed and Fri".
func (d Days) Words() string {
	switch d {
	case Daily:
		return "Daily"
	case Weekdays:
		return "Weekdays"
	case Weekends:
		return "Weekends"
	}
	var names []string
	for _, n := range dayNames {
		if d.Has(n.day) {
			names = append(names, strings.ToUpper(n.name[:1])+n.name[1:])
		}
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// clock is minutes after midnight as HH:MM.
func clock(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

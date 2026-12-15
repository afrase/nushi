package assistant

import (
	"testing"
	"time"
	_ "time/tzdata" // Europe/Berlin on a system without its zone files
)

// The day turns at 04:00 on the wall clock, on a night whose clocks
// change too.
func TestDayOf(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 12, 15, 3, 59, 0, 0, zone), "2026-12-14"},
		{time.Date(2026, 12, 15, 4, 0, 0, 0, zone), "2026-12-15"},
		{time.Date(2026, 12, 15, 0, 30, 0, 0, zone), "2026-12-14"},
		{time.Date(2027, 1, 1, 2, 0, 0, 0, zone), "2026-12-31"},
		// Spring: 02:00 jumps to 03:00, so 04:00 comes three hours after
		// midnight.
		{time.Date(2026, 3, 29, 3, 59, 0, 0, berlin), "2026-03-28"},
		{time.Date(2026, 3, 29, 4, 0, 0, 0, berlin), "2026-03-29"},
		// Autumn: 03:00 goes back to 02:00, an hour lived twice.
		{time.Date(2026, 10, 25, 2, 30, 0, 0, berlin).Add(time.Hour), "2026-10-24"},
		{time.Date(2026, 10, 25, 3, 59, 0, 0, berlin), "2026-10-24"},
		{time.Date(2026, 10, 25, 4, 0, 0, 0, berlin), "2026-10-25"},
	} {
		if got := dayOf(c.at, berlin); c.at.Location() == berlin && got != c.want {
			t.Errorf("%v: %s, want %s", c.at, got, c.want)
		}
		if got := dayOf(c.at, zone); c.at.Location() == zone && got != c.want {
			t.Errorf("%v: %s, want %s", c.at, got, c.want)
		}
	}
}

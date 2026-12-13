package schedulefile

import (
	"errors"
	"testing"
	"time"
)

func TestParseWhen(t *testing.T) {
	monThu := Days(1<<time.Monday | 1<<time.Thursday)
	tests := []struct {
		in   string
		want When
	}{
		{"daily 07:30", When{Kind: KindAt, Days: Daily, From: 7*60 + 30}},
		{"weekdays 09:00", When{Kind: KindAt, Days: Weekdays, From: 9 * 60}},
		{"weekends 10:00", When{Kind: KindAt, Days: Weekends, From: 10 * 60}},
		{"mon,thu 17:00", When{Kind: KindAt, Days: monThu, From: 17 * 60}},
		{"thu,mon,thu 17:00", When{Kind: KindAt, Days: monThu, From: 17 * 60}},
		{"mon, thu 17:00", When{Kind: KindAt, Days: monThu, From: 17 * 60}},
		{"sun 00:00", When{Kind: KindAt, Days: 1 << time.Sunday, From: 0}},
		{"Daily 23:59", When{Kind: KindAt, Days: Daily, From: 23*60 + 59}},
		{"  daily   7:05  ", When{Kind: KindAt, Days: Daily, From: 7*60 + 5}},
		{"weekdays sometime 08:00-10:00", When{Kind: KindSometime, Days: Weekdays, From: 8 * 60, To: 10 * 60}},
		{"weekdays sometime 08:00 - 10:00", When{Kind: KindSometime, Days: Weekdays, From: 8 * 60, To: 10 * 60}},
		{"daily every 3h 09:00-18:00", When{Kind: KindEvery, Days: Daily, From: 9 * 60, To: 18 * 60, Hours: 3}},
		{"sat,sun every 1h 10:00-12:30", When{Kind: KindEvery, Days: Weekends, From: 10 * 60, To: 12*60 + 30, Hours: 1}},
		{"once 2026-12-18 09:00", When{Kind: KindOnce, From: 9 * 60, Date: Date{2026, time.December, 18}}},
		{"once 2028-02-29 18:45", When{Kind: KindOnce, From: 18*60 + 45, Date: Date{2028, time.February, 29}}},
	}
	for _, tt := range tests {
		got, err := ParseWhen(tt.in)
		if err != nil {
			t.Errorf("ParseWhen(%q): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseWhen(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestParseWhenErrors(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", "The when is empty."},
		{"   ", "The when is empty."},
		{"daily 5am", "'5am' is not a time like 05:00."},
		{"daily 24:00", "'24:00' is not a time like 05:00."},
		{"daily 07:60", "'07:60' is not a time like 05:00."},
		{"daily 07:5", "'07:5' is not a time like 05:00."},
		{"daily 007:30", "'007:30' is not a time like 05:00."},
		{"daily +7:30", "'+7:30' is not a time like 05:00."},
		{"at 07:30 daily", "'at' is not a day; use daily, weekdays, weekends, or mon to sun with commas."},
		{"tues 07:30", "'tues' is not a day; use daily, weekdays, weekends, or mon to sun with commas."},
		{"mon,,thu 07:30", "'mon,,thu' has an extra comma."},
		{"weekdays", "'weekdays' needs a time, like weekdays 09:00."},
		{"mon,", "'mon,' has an extra comma."},
		{",mon 07:30", "',mon' has an extra comma."},
		{"daily 07:30 and 19:30", "'and 19:30' is left over after the time."},
		{"weekdays sometime", "A window is missing, like 08:00-10:00."},
		{"weekdays sometime 08:00", "'08:00' is not a window like 08:00-10:00."},
		{"weekdays sometime 08:00-", "'' is not a time like 05:00."},
		{"weekdays sometime 8am-10am", "'8am' is not a time like 05:00."},
		{"weekdays sometime 10:00-08:00", "The window 10:00-08:00 ends before it starts; a window can't cross midnight."},
		{"weekdays sometime 22:00-02:00", "The window 22:00-02:00 ends before it starts; a window can't cross midnight."},
		{"weekdays sometime 09:00-09:00", "The window 09:00-09:00 ends before it starts; a window can't cross midnight."},
		{"daily every", "Every needs hours and a window, like every 3h 09:00-18:00."},
		{"daily every 3h", "A window is missing, like 08:00-10:00."},
		{"daily every 3 09:00-18:00", "'3' is not a number of hours like 3h."},
		{"daily every 0h 09:00-18:00", "'0h' is not a number of hours like 3h."},
		{"daily every 24h 09:00-18:00", "'24h' is not a number of hours like 3h."},
		{"daily every 90m 09:00-18:00", "'90m' is not a number of hours like 3h."},
		{"once", "'once' needs a date and a time, like once 2026-12-18 09:00."},
		{"once 2026-12-18", "'once 2026-12-18' needs a date and a time, like once 2026-12-18 09:00."},
		{"once 18-12-2026 09:00", "'18-12-2026' is not a date like 2026-12-18."},
		{"once 2026-02-30 09:00", "'2026-02-30' is not a date like 2026-12-18."},
		{"once 2026-13-01 09:00", "'2026-13-01' is not a date like 2026-12-18."},
		{"once 2026-12-18 9am", "'9am' is not a time like 05:00."},
		{"once 2026-12-18 09:00 daily", "'daily' is left over after the time."},
	}
	for _, tt := range tests {
		_, err := ParseWhen(tt.in)
		if err == nil {
			t.Errorf("ParseWhen(%q) took it", tt.in)
			continue
		}
		if err.Error() != tt.want {
			t.Errorf("ParseWhen(%q) = %q\nwant %q", tt.in, err, tt.want)
		}
		if _, ok := errors.AsType[ReadError](err); !ok {
			t.Errorf("ParseWhen(%q) = %T, want a ReadError", tt.in, err)
		}
	}
}

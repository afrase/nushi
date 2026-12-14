package assistant

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // Europe/Berlin on a system without its zone files

	"github.com/afrase/nushi/internal/model"
)

// modelChange is a change that names no item.
func modelChange(op, value string) model.TodoChange { return model.TodoChange{Op: op, Value: value} }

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

// picked are the texts of list's items with today: day, joined by ",".
func picked(list, day string) string {
	var out []string
	for _, it := range parseTodo([]byte(list)).items {
		if it.Keys.Today == day {
			out = append(out, it.Text)
		}
	}
	return strings.Join(out, ",")
}

// The rule picks in its order: overdue (oldest first), due on the day,
// yesterday's picks, due within three days, by from's date, the undated
// last; never a waiting, snoozed, Someday or done item; old today: keys
// go in the same write.
func TestPickOrder(t *testing.T) {
	const list = `# To do
- [ ] Undated
- [ ] From late (from: me 2026-12-10)
- [ ] From early (from: chat 2026-12-01)
- [ ] Due in two (due 2026-12-16)
- [ ] Yesterday (today: 2026-12-13)
- [ ] Due today (due 2026-12-14)
- [ ] Late one (due 2026-12-12)
- [ ] Late three (due 2026-12-10)
- [ ] Waits (due 2026-12-01; waiting: Theo)
- [ ] Snoozed (due 2026-12-01; snooze: 2026-12-15)
- [ ] Snooze over (due 2026-12-20; snooze: 2026-12-14)
- [x] Done (due 2026-12-01; today: 2026-12-13)

## Someday
- [ ] Later (due 2026-12-01)
`
	d := parseTodo([]byte(list))
	var got []string
	for _, it := range pickOrder(d, "2026-12-14") {
		got = append(got, it.Text)
	}
	want := "Late three,Late one,Due today,Yesterday,Due in two,From early,From late,Undated,Snooze over"
	if strings.Join(got, ",") != want {
		t.Errorf("order %q", got)
	}
	edits, n := pickEdits(d, "2026-12-14", 3)
	out := string(d.bytes())
	if n != 3 || picked(out, "2026-12-14") != "Due today,Late one,Late three" {
		t.Errorf("picked %d: %s", n, picked(out, "2026-12-14"))
	}
	if !strings.Contains(out, "- [ ] Yesterday\n") || !strings.Contains(out, "- [x] Done (due 2026-12-01; today: 2026-12-13)") {
		t.Errorf("old keys: %s", out)
	}
	if len(edits) != 4 {
		t.Errorf("%d edits", len(edits))
	}
}

// At the day's first check the rule picks three, once: a later check,
// a pick taken off, or a day someone picked first (the dream, by hand)
// changes nothing.
func TestPickToday(t *testing.T) {
	r := newRig(t) // 09:00 on 2026-12-14
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] A (due 2026-12-14)\n- [ ] B (today: 2026-12-13)\n- [ ] C\n- [ ] D\n")
	r.s.Check(t.Context())
	if got := picked(r.readList(t), "2026-12-14"); got != "A,B,C" {
		t.Fatalf("picked %q\n%s", got, r.readList(t))
	}
	if r.s.current().TodoPicked != "2026-12-14" {
		t.Error("the rule's day isn't kept")
	}
	l := r.list(t)
	r.change(t, l, 1, "not_today", "")
	r.change(t, r.list(t), 2, "not_today", "")
	r.change(t, r.list(t), 3, "not_today", "")
	r.s.Check(t.Context())
	if got := picked(r.readList(t), "2026-12-14"); got != "" {
		t.Errorf("picked again the same day: %q", got)
	}
	// 03:59: still the 14th; 04:00: the 15th, but the dream picked first.
	r.clock.add(18*time.Hour + 59*time.Minute)
	r.s.Check(t.Context())
	r.writeList(t, "# To do\n- [ ] A (due 2026-12-14)\n- [ ] B\n- [ ] C\n- [ ] D (today: 2026-12-15)\n")
	r.clock.add(time.Minute)
	r.s.Check(t.Context())
	if got := picked(r.readList(t), "2026-12-15"); got != "D" {
		t.Errorf("the dream's pick changed: %q", got)
	}
}

// A dream running, or an Undo, skips the rule's tick; the next tick
// picks.
func TestPickTodayWaitsForADream(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] A\n")
	r.s.undo.mu.Lock()
	r.s.Check(t.Context())
	r.s.undo.mu.Unlock()
	if got := picked(r.readList(t), "2026-12-14"); got != "" {
		t.Fatalf("picked during a dream: %q", got)
	}
	r.s.Check(t.Context())
	if got := picked(r.readList(t), "2026-12-14"); got != "A" {
		t.Errorf("not picked after it: %q", got)
	}
}

// Pick three and Pick one more pick by the rule beyond the open picks;
// with three open, or nothing left, they are refused in words.
func TestPickOp(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] A\n- [ ] B (waiting: Theo)\n- [ ] C\n\n## Done\n- [x] D (today: 2026-12-14; done 2026-12-14)\n")
	out := r.change(t, r.list(t), 0, "pick", "3")
	if out.Undo == "" || picked(r.readList(t), "2026-12-14") != "A,C,D" {
		t.Fatalf("pick three: %+v\n%s", out, r.readList(t))
	}
	if out := r.change(t, r.list(t), 0, "pick", "1"); out.Refused != nothingToPick {
		t.Errorf("nothing left: %+v", out)
	}
	r.writeList(t, "- [ ] A (today: 2026-12-14)\n- [ ] B (today: 2026-12-14)\n- [ ] C (today: 2026-12-14)\n- [ ] E\n")
	if out := r.change(t, r.list(t), 0, "pick", "1"); out.Refused != todayFull {
		t.Errorf("three open: %+v", out)
	}
	if _, err := r.s.ChangeTodo(t.Context(), modelChange("pick", "4")); err == nil {
		t.Error("pick 4")
	}
}

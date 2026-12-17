package schedule

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestRanOn(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	testcheck.NoErr(t, err)
	// run is a row of bakery.md run by hand at started, its Due, and
	// ended as outcome; "", waiting and stalled are a run going now.
	run := func(started time.Time, outcome model.RunOutcome) *model.ScheduleRun {
		r := &model.ScheduleRun{File: "bakery.md", Due: started, Started: started, Outcome: outcome}
		if outcome != "" && outcome != model.OutcomeStalled && outcome != model.OutcomeWaiting {
			r.Ended = started.Add(5 * time.Minute)
		}
		return r
	}
	nyAt := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, ny)
	}
	// slotRun is a row of bakery.md's slot due, whose turn started at
	// started and ended done.
	slotRun := func(due, started time.Time) *model.ScheduleRun {
		return &model.ScheduleRun{File: "bakery.md", Due: due, Started: started, Ended: started.Add(5 * time.Minute), Outcome: model.OutcomeDone}
	}
	tomorrow := func(t time.Time) time.Time { return t.AddDate(0, 0, 1) }
	tests := []struct {
		name string
		runs []*model.ScheduleRun
		now  time.Time
		loc  *time.Location
		want string    // the note, "" when nothing holds the slot back
		slot time.Time // the slot judged; now when zero
	}{
		{"no runs", nil, at(9, 0), zone, "", time.Time{}},
		{"done earlier today", []*model.ScheduleRun{run(at(7, 12), model.OutcomeDone)}, at(9, 0), zone, "already ran at 07:12", time.Time{}},
		{"quiet earlier today", []*model.ScheduleRun{run(at(7, 12), model.OutcomeQuiet)}, at(9, 0), zone, "already ran at 07:12", time.Time{}},
		{"still running", []*model.ScheduleRun{run(at(7, 12), "")}, at(9, 0), zone, "already running since 07:12", time.Time{}},
		{"waiting on the user", []*model.ScheduleRun{run(at(7, 12), model.OutcomeWaiting)}, at(9, 0), zone, "already running since 07:12", time.Time{}},
		{"failed", []*model.ScheduleRun{run(at(7, 12), model.OutcomeFailed)}, at(9, 0), zone, "", time.Time{}},
		{"refused", []*model.ScheduleRun{run(at(7, 12), model.OutcomeRefused)}, at(9, 0), zone, "", time.Time{}},
		{"stalled", []*model.ScheduleRun{run(at(7, 12), model.OutcomeStalled)}, at(9, 0), zone, "", time.Time{}},
		{"interrupted", []*model.ScheduleRun{run(at(7, 12), model.OutcomeInterrupted)}, at(9, 0), zone, "", time.Time{}},
		{"missed", []*model.ScheduleRun{{File: "bakery.md", Due: at(7, 0), Ended: at(7, 12), Outcome: model.OutcomeMissed}}, at(9, 0), zone, "", time.Time{}},
		{"skipped", []*model.ScheduleRun{{File: "bakery.md", Due: at(7, 0), Ended: at(7, 0), Outcome: model.OutcomeSkipped}}, at(9, 0), zone, "", time.Time{}},
		{"queued, not started", []*model.ScheduleRun{{File: "bakery.md", Due: at(7, 12)}}, at(9, 0), zone, "", time.Time{}},
		{"another schedule's", []*model.ScheduleRun{{File: "garden.md", Started: at(7, 12), Ended: at(7, 20), Outcome: model.OutcomeDone}}, at(9, 0), zone, "", time.Time{}},
		{"yesterday's", []*model.ScheduleRun{run(at(7, 12).AddDate(0, 0, -1), model.OutcomeDone)}, at(9, 0), zone, "", time.Time{}},
		{"just before midnight, then just after", []*model.ScheduleRun{run(at(23, 58).AddDate(0, 0, -1), model.OutcomeDone)}, at(0, 1), zone, "", time.Time{}},
		{"late in the evening, then before midnight", []*model.ScheduleRun{run(at(23, 30), model.OutcomeDone)}, at(23, 59), zone, "already ran at 23:30", time.Time{}},
		{"started after now: the clock was set back", []*model.ScheduleRun{run(at(10, 0), model.OutcomeDone)}, at(9, 0), zone, "", time.Time{}},
		{
			"the newest of several that count",
			[]*model.ScheduleRun{run(at(6, 0), model.OutcomeDone), run(at(7, 12), model.OutcomeFailed), run(at(8, 0), model.OutcomeQuiet)},
			at(9, 0), zone, "already ran at 08:00", time.Time{},
		},
		// 2026-03-08: 02:00 EST to 03:00 EDT, a 23-hour day.
		{"spring forward: a run before the change", []*model.ScheduleRun{run(nyAt(time.March, 8, 1, 30), model.OutcomeDone)}, nyAt(time.March, 8, 23, 0), ny, "already ran at 01:30", time.Time{}},
		{"spring forward: the evening before", []*model.ScheduleRun{run(nyAt(time.March, 7, 23, 30), model.OutcomeDone)}, nyAt(time.March, 8, 0, 30), ny, "", time.Time{}},
		// 2026-11-01: 02:00 EDT back to 01:00 EST, a 25-hour day: a run
		// 24 hours earlier was still that day.
		{"fall back: 24 hours before is the same day", []*model.ScheduleRun{run(nyAt(time.November, 1, 0, 30), model.OutcomeDone)}, nyAt(time.November, 1, 0, 30).Add(24 * time.Hour), ny, "already ran at 00:30", time.Time{}},
		{"fall back: the evening before", []*model.ScheduleRun{run(nyAt(time.October, 31, 23, 30), model.OutcomeDone)}, nyAt(time.November, 1, 0, 30), ny, "", time.Time{}},
		// A run counts for its slot's day, not the day its turn started.
		{
			"a 23:55 slot whose turn started after midnight: the next day's slot",
			[]*model.ScheduleRun{slotRun(at(23, 55), tomorrow(at(0, 3)))},
			tomorrow(at(23, 55)), zone, "", time.Time{},
		},
		{
			"a 23:55 slot whose turn started after midnight: its own day's slot",
			[]*model.ScheduleRun{slotRun(at(23, 55), tomorrow(at(0, 3)))},
			tomorrow(at(0, 10)), zone, "already ran at 00:03", at(23, 0),
		},
		{
			"a late catch-up of yesterday's slot this morning: today's slot",
			[]*model.ScheduleRun{slotRun(at(9, 0), tomorrow(at(8, 2)))},
			tomorrow(at(9, 0)), zone, "", time.Time{},
		},
		{
			"yesterday's slot found today, after a run by hand yesterday",
			[]*model.ScheduleRun{run(at(7, 12), model.OutcomeDone)},
			tomorrow(at(8, 0)), zone, "already ran at 07:12", at(9, 0),
		},
		{
			"yesterday's slot found today, after a run by hand today",
			[]*model.ScheduleRun{run(tomorrow(at(7, 12)), model.OutcomeDone)},
			tomorrow(at(8, 0)), zone, "", at(9, 0),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slot := tt.slot
			if slot.IsZero() {
				slot = tt.now
			}
			r, ok := ranOn(tt.runs, "bakery.md", slot, tt.now, tt.loc)
			got := ""
			if ok {
				got = onceNote(r, tt.loc)
			}
			if got != tt.want {
				t.Errorf("ranOn's note = %q, want %q", got, tt.want)
			}
		})
	}
}

// bakery is a rig with a daily 09:00 schedule that runs once a day,
// started at 07:00 and read once, the clock at 07:01.
func bakery(t *testing.T, when string, more ...string) *rig {
	t.Helper()
	r := newRig(t, at(7, 0))
	head := append([]string{"name: Bakery orders", "when: " + when, "on: true", "once a day: true"}, more...)
	r.home.put("bakery.md", strings.Join(head, "\n")+"\n---\nSum up the orders.\n")
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	return r
}

// byHand runs bakery.md by hand now, and ends its turn as end.
func (r *rig) byHand(end model.ScheduledEnd) {
	r.t.Helper()
	testcheck.NoErr(r.t, r.s.RunNow(context.Background(), "bakery.md"))
	i := len(r.chat.sent()) - 1
	r.started(i)
	r.end(i, end)
}

// skipped is runs.json's skipped rows, oldest first, as "09:00 <note>".
func (r *rig) skipped() []string {
	var out []string
	for _, row := range r.runs() {
		if row.Outcome == model.OutcomeSkipped {
			out = append(out, row.Due.In(zone).Format("15:04")+" "+row.Note)
		}
	}
	return out
}

func TestOnceADayRunByHandThenTheSlotIsOneSkippedRow(t *testing.T) {
	r := bakery(t, "daily 09:00")
	r.until(at(7, 12))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	if next := r.listed()["bakery.md"].Next; !next.Equal(at(9, 0).AddDate(0, 0, 1)) {
		t.Fatalf("next after the run by hand = %v, want tomorrow's 09:00", next)
	}
	r.until(at(9, 0))
	for range 15 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the run by hand alone", n)
	}
	if got := r.skipped(); !slices.Equal(got, []string{"09:00 already ran at 07:12"}) {
		t.Fatalf("skipped = %q", got)
	}
	if got := r.missed(); len(got) != 0 {
		t.Fatalf("missed = %q", got)
	}
	sc := r.listed()["bakery.md"]
	if !sc.OnceADay || sc.Last == nil || sc.Last.Outcome != model.OutcomeSkipped || !sc.Next.Equal(at(9, 0).AddDate(0, 0, 1)) {
		t.Fatalf("row = %+v, last %+v", sc, sc.Last)
	}
	// The next day's slot runs.
	r.until(at(9, 0).AddDate(0, 0, 1))
	r.tick()
	if sent := r.chat.sent(); len(sent) != 2 || !sent[1].due.Equal(at(9, 0).AddDate(0, 0, 1)) {
		t.Fatalf("prompts = %+v, want tomorrow's 09:00", sent)
	}
}

func TestWithoutOnceADayTheSlotRunsAfterARunByHand(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("bakery.md", schedule("Bakery orders", "daily 09:00", "Sum up the orders."))
	testcheck.NoErr(t, r.s.Start())
	r.until(at(7, 12))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	if next := r.listed()["bakery.md"].Next; !next.Equal(at(9, 0)) {
		t.Fatalf("next = %v, want today's 09:00", next)
	}
	r.until(at(9, 0))
	r.tick()
	if n := len(r.chat.sent()); n != 2 {
		t.Fatalf("%d prompts, want the slot too", n)
	}
}

func TestOnceADayRunsAfterARunThatDidNotCount(t *testing.T) {
	for _, end := range []model.ScheduledEnd{
		{End: model.TurnFailed, Failure: "the agent's server was down"},
		{End: model.TurnStopped},
	} {
		r := bakery(t, "daily 09:00")
		r.until(at(7, 12))
		r.byHand(end)
		if next := r.listed()["bakery.md"].Next; !next.Equal(at(9, 0)) {
			t.Fatalf("%v: next = %v, want today's 09:00", end, next)
		}
		r.until(at(9, 0))
		r.tick()
		if n := len(r.chat.sent()); n != 2 {
			t.Fatalf("%v: %d prompts, want the slot to run", end, n)
		}
	}
}

func TestOnceADayLetsOnlyTheFirstSlotOfADayRun(t *testing.T) {
	r := bakery(t, "daily every 3h 09:00-18:00")
	r.until(at(9, 0))
	r.started(0)
	r.end(0, model.ScheduledEnd{End: model.TurnDone, Quiet: true})
	r.until(at(18, 0))
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want 09:00's alone", n)
	}
	want := []string{"12:00 already ran at 09:00", "15:00 already ran at 09:00", "18:00 already ran at 09:00"}
	if got := r.skipped(); !slices.Equal(got, want) {
		t.Fatalf("skipped = %q, want %q", got, want)
	}
}

func TestOnceADaySkipsASometimeWindow(t *testing.T) {
	r := bakery(t, "daily sometime 08:00-10:00")
	r.until(at(7, 12))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	sc := r.listed()["bakery.md"]
	tomorrow := at(8, 0).AddDate(0, 0, 1)
	if !sc.Next.Equal(tomorrow) || !sc.NextEnd.Equal(at(10, 0).AddDate(0, 0, 1)) {
		t.Fatalf("next = %v to %v, want tomorrow's window", sc.Next, sc.NextEnd)
	}
	r.until(at(10, 30))
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the run by hand alone", n)
	}
	if got := r.skipped(); len(got) != 1 {
		t.Fatalf("skipped = %q, want today's slot", got)
	}
}

// A late: run slot caught up later that day is judged by its own day: a
// run by hand earlier that day holds it back, and it is skipped, not
// missed nor offered.
func TestOnceADaySkipsALateCatchUp(t *testing.T) {
	r := bakery(t, "daily 09:00", "late: run")
	o := r.offering()
	r.until(at(7, 12))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	r.until(at(8, 50))
	r.wakeAt(at(11, 0))
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the run by hand alone", n)
	}
	if got := r.skipped(); !slices.Equal(got, []string{"09:00 already ran at 07:12"}) {
		t.Fatalf("skipped = %q", got)
	}
	if got := o.notices(); len(got) != 0 {
		t.Fatalf("notices = %q", got)
	}
}

// Without late: run, a slot found late on a day it already ran is
// skipped too: there is no miss to offer.
func TestOnceADaySkipsRatherThanMisses(t *testing.T) {
	r := bakery(t, "daily 09:00")
	o := r.offering()
	r.until(at(7, 12))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	r.until(at(8, 50))
	r.wakeAt(at(9, 30))
	for range 5 {
		r.tick()
	}
	if got := r.skipped(); !slices.Equal(got, []string{"09:00 already ran at 07:12"}) {
		t.Fatalf("skipped = %q", got)
	}
	if got := r.missed(); len(got) != 0 {
		t.Fatalf("missed = %q", got)
	}
	if got := o.notices(); len(got) != 0 {
		t.Fatalf("notices = %q", got)
	}
}

// A sleep across days: yesterday's slot, after a run by hand that day,
// is skipped; today's, with no run today, is missed as any.
func TestOnceADayJudgesEachSlotByItsOwnDay(t *testing.T) {
	r := bakery(t, "daily 09:00")
	r.until(at(7, 12))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	r.until(at(8, 50))
	r.wakeAt(at(9, 30).AddDate(0, 0, 1))
	for range 5 {
		r.tick()
	}
	if got := r.skipped(); !slices.Equal(got, []string{"09:00 already ran at 07:12"}) {
		t.Fatalf("skipped = %q", got)
	}
	if got := r.missed(); !slices.Equal(got, []string{"09:00 " + asleep()}) {
		t.Fatalf("missed = %q, want today's", got)
	}
	rows := r.runs()
	if last := rows[len(rows)-1]; last.Outcome != model.OutcomeMissed || !last.Due.Equal(at(9, 0).AddDate(0, 0, 1)) {
		t.Fatalf("last row = %+v, want today's slot missed", last)
	}
}

// A sleep that ends before the next day's slot: yesterday's slot, after
// a run by hand that day, is skipped, not missed nor offered, and today's
// runs at its time, with or without late: run.
func TestOnceADayWakingBeforeTheNextDaysSlot(t *testing.T) {
	for _, late := range []bool{false, true} {
		var more []string
		if late {
			more = append(more, "late: run")
		}
		r := bakery(t, "daily 09:00", more...)
		o := r.offering()
		r.until(at(7, 12))
		r.byHand(model.ScheduledEnd{End: model.TurnDone})
		r.until(at(8, 50))
		r.wakeAt(at(8, 0).AddDate(0, 0, 1))
		for range 5 {
			r.tick()
		}
		if got := r.skipped(); !slices.Equal(got, []string{"09:00 already ran at 07:12"}) {
			t.Fatalf("late %v: skipped = %q", late, got)
		}
		if got := r.missed(); len(got) != 0 {
			t.Fatalf("late %v: missed = %q", late, got)
		}
		if got := o.notices(); len(got) != 0 {
			t.Fatalf("late %v: notices = %q", late, got)
		}
		if n := len(r.chat.sent()); n != 1 {
			t.Fatalf("late %v: %d prompts, want the run by hand alone", late, n)
		}
		if next := r.listed()["bakery.md"].Next; !next.Equal(at(9, 0).AddDate(0, 0, 1)) {
			t.Fatalf("late %v: next = %v, want today's 09:00", late, next)
		}
		r.until(at(9, 0).AddDate(0, 0, 1))
		r.tick()
		if sent := r.chat.sent(); len(sent) != 2 || !sent[1].due.Equal(at(9, 0).AddDate(0, 0, 1)) {
			t.Fatalf("late %v: prompts = %+v, want today's 09:00", late, sent)
		}
	}
}

// A 23:55 slot whose turn waits past midnight counts for its own day: the
// next day's 23:55 still runs, and the row shows it.
func TestOnceADayCountsARunPastMidnightForItsSlotsDay(t *testing.T) {
	r := bakery(t, "daily 23:55")
	r.until(at(23, 55))
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want 23:55's", n)
	}
	r.until(at(0, 3).AddDate(0, 0, 1))
	r.started(0)
	tonight := at(23, 55).AddDate(0, 0, 1)
	if next := r.listed()["bakery.md"].Next; !next.Equal(tonight) {
		t.Fatalf("next while it runs = %v, want tonight's 23:55", next)
	}
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	if next := r.listed()["bakery.md"].Next; !next.Equal(tonight) {
		t.Fatalf("next = %v, want tonight's 23:55", next)
	}
	r.until(tonight)
	r.tick()
	if sent := r.chat.sent(); len(sent) != 2 || !sent[1].due.Equal(tonight) {
		t.Fatalf("prompts = %+v, want tonight's 23:55", sent)
	}
	if got := r.skipped(); len(got) != 0 {
		t.Fatalf("skipped = %q", got)
	}
}

// The check reads runs.json: a daemon started again after the run by
// hand still skips the slot.
func TestOnceADayHoldsAcrossARestart(t *testing.T) {
	r := bakery(t, "daily 09:00")
	r.until(at(7, 12))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	r.restart(30 * time.Minute)
	r.until(at(9, 0))
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts after a restart, want the run by hand alone", n)
	}
	if got := r.skipped(); !slices.Equal(got, []string{"09:00 already ran at 07:12"}) {
		t.Fatalf("skipped = %q", got)
	}
}

func TestOnceADayNeverHoldsBackARunByHand(t *testing.T) {
	r := bakery(t, "daily 09:00")
	r.until(at(9, 0))
	r.started(0)
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.until(at(10, 0))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	if n := len(r.chat.sent()); n != 2 {
		t.Fatalf("%d prompts, want the run by hand after the slot", n)
	}
}

func TestOnceADayRunsJustAfterMidnight(t *testing.T) {
	r := bakery(t, "daily 00:00")
	r.until(at(23, 58))
	r.byHand(model.ScheduledEnd{End: model.TurnDone})
	if next := r.listed()["bakery.md"].Next; !next.Equal(at(24, 0)) {
		t.Fatalf("next = %v, want midnight", next)
	}
	r.until(at(24, 0))
	r.tick()
	if sent := r.chat.sent(); len(sent) != 2 || !sent[1].due.Equal(at(24, 0)) {
		t.Fatalf("prompts = %+v, want midnight's slot", sent)
	}
}

func TestOnceADayMeansNothingForTheDream(t *testing.T) {
	r := newRig(t, at(1, 0))
	r.home.put(dreamFile, "name: Dream\nwhen: daily 03:00\non: true\nonce a day: true\n---\n")
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	if sc := r.listed()[dreamFile]; sc.OnceADay || sc.Problem != "" {
		t.Fatalf("dream row = %+v", sc)
	}
}

func TestSaveWritesOnceADay(t *testing.T) {
	r := morning(t)
	ctx := context.Background()
	on, off := true, false
	e := morningEdit()
	e.OnceADay = &on
	sc, err := r.s.Save(ctx, e, false)
	testcheck.NoErr(t, err)
	want := "name: Morning prep\nwhen: daily 09:00\non: true\nonce a day: true\n---\nLook over the day.\n"
	if got, _ := r.file("morning.md"); got != want || !sc.OnceADay {
		t.Fatalf("file = %q, row %+v", got, sc)
	}
	// An app before API 178 sends none: the line stays.
	e.OnceADay, e.Task = nil, "Look over the day and the post."
	sc, err = r.s.Save(ctx, e, false)
	testcheck.NoErr(t, err)
	want = "name: Morning prep\nwhen: daily 09:00\non: true\nonce a day: true\n---\nLook over the day and the post.\n"
	if got, _ := r.file("morning.md"); got != want || !sc.OnceADay {
		t.Fatalf("file = %q, row %+v", got, sc)
	}
	e.OnceADay = &off
	sc, err = r.s.Save(ctx, e, false)
	testcheck.NoErr(t, err)
	want = "name: Morning prep\nwhen: daily 09:00\non: true\n---\nLook over the day and the post.\n"
	if got, _ := r.file("morning.md"); got != want || sc.OnceADay {
		t.Fatalf("file = %q, row %+v", got, sc)
	}
}

func TestSaveOfTheDreamKeepsNoOnceADayLine(t *testing.T) {
	r := dreamy(t)
	on := true
	e := model.ScheduleEdit{File: dreamFile, Name: "Dream", When: "daily 04:00", Task: "Keep notes on the roses short.", On: true, OnceADay: &on}
	sc, err := r.s.Save(context.Background(), e, false)
	testcheck.NoErr(t, err)
	want := "name: Dream\nwhen: daily 04:00\non: true\n---\nKeep notes on the roses short.\n"
	if got, _ := r.file(dreamFile); got != want || sc.OnceADay {
		t.Fatalf("file = %q, row %+v", got, sc)
	}
}

// The day a once a day schedule ran is judged in the zone the computer
// is in when its next slot comes: after a move from +09:00 to UTC the
// 23:30 run of the 14th (14:30 in UTC) holds back the UTC 23:30 slot of
// the same UTC day.
func TestOnceADayJudgesTheDayInTheZoneOfNow(t *testing.T) {
	r := bakery(t, "daily 23:30")
	r.until(at(23, 30))
	r.started(0)
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.clock.travel(time.UTC)
	r.until(time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC))
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the 23:30 run alone", n)
	}
	if got := r.skipped(); !slices.Equal(got, []string{"08:30 already ran at 14:30"}) {
		t.Fatalf("skipped = %q, want the UTC 23:30 slot (08:30 in +09:00) skipped", got)
	}
}

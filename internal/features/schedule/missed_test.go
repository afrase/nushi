package schedule

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
	"github.com/afrase/nushi/internal/testcheck"
)

// asleep is the reason a slot slept through is missed, on this system.
func asleep() string {
	if runtime.GOOS == "darwin" {
		return "the Mac was asleep"
	}
	return "the computer was asleep"
}

// wakeAt has the computer sleep from a tick until t, then ticks there.
func (r *rig) wakeAt(t time.Time) {
	r.clock.sleep(t.Sub(r.clock.Now()))
	r.step()
}

// missed is runs.json's missed rows' notes, oldest first.
func (r *rig) missed() []string {
	var out []string
	for _, row := range r.runs() {
		if row.Outcome == model.OutcomeMissed {
			out = append(out, row.Due.In(zone).Format("15:04")+" "+row.Note)
		}
	}
	return out
}

func TestAWakeNineMinutesLateFiresAfterTheSettle(t *testing.T) {
	r := morning(t)
	r.until(at(8, 50))
	r.wakeAt(at(9, 9))
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts during the settle", n)
	}
	r.tick()
	sent := r.chat.sent()
	if len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
		t.Fatalf("prompts = %+v at 09:11, want the 09:00 slot", sent)
	}
	if got := r.missed(); len(got) != 0 {
		t.Fatalf("missed = %q", got)
	}
}

func TestAWakeElevenMinutesLateIsMissed(t *testing.T) {
	r := morning(t)
	r.until(at(8, 50))
	r.wakeAt(at(9, 11))
	for range 15 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts for a slot found 11 minutes late", n)
	}
	if got := r.missed(); !slices.Equal(got, []string{"09:00 " + asleep()}) {
		t.Fatalf("missed = %q", got)
	}
	if got := r.slots().Schedules["morning.md"].Handled; !got.Equal(at(9, 0)) {
		t.Fatalf("handled = %v, want 09:00", got)
	}
}

func TestEightHoursOnTheWallAndAMinuteOnTheMonotonicClockSettles(t *testing.T) {
	r := morning(t)
	r.home.put("afternoon.md", schedule("Afternoon", "daily 15:00", "Plan the evening."))
	r.tick() // 07:02, the new file read
	r.clock.sleep(8*time.Hour - time.Minute)
	r.tick() // wall +8h, monotonic +1m: 15:02
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts during the settle", n)
	}
	r.tick()
	sent := r.chat.sent()
	if len(sent) != 1 || sent[0].name != "Afternoon" {
		t.Fatalf("prompts = %+v at 15:04, want Afternoon", sent)
	}
	if got := r.missed(); !slices.Equal(got, []string{"09:00 " + asleep()}) {
		t.Fatalf("missed = %q", got)
	}
}

func TestASometimeWindowStillOpenFires(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("loose.md", schedule("Loose", "daily sometime 08:00-10:00", "Tidy the list."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(7, 50))
	r.wakeAt(at(9, 59))
	r.tick()
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts with the window open at the wake, want 1", n)
	}
	placed := schedulefile.Sometime("loose.md", time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), 8*60, 10*60)
	if got := r.chat.sent()[0].due; !got.Equal(at(placed/60, placed%60)) {
		t.Fatalf("due = %v, want the placed minute %d", got, placed)
	}
}

func TestASometimeWindowClosedIsMissed(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("loose.md", schedule("Loose", "daily sometime 08:00-10:00", "Tidy the list."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(7, 50))
	r.wakeAt(at(10, 1))
	r.tick()
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts after the window closed", n)
	}
	if got := r.missed(); len(got) != 1 {
		t.Fatalf("missed = %q, want one", got)
	}
}

func TestASlotWhileTheDaemonWasDownIsMissed(t *testing.T) {
	r := morning(t)
	r.until(at(8, 30))
	r.restart(49 * time.Minute) // 09:19
	r.tick()
	r.tick()
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts", n)
	}
	if got := r.missed(); !slices.Equal(got, []string{"09:00 Nushi was not running"}) {
		t.Fatalf("missed = %q", got)
	}
}

func TestAStartNineMinutesLateFiresAfterTheSettle(t *testing.T) {
	r := morning(t)
	r.until(at(8, 30))
	r.restart(38 * time.Minute) // 09:08
	r.tick()                    // 09:09: found, the settle runs to 09:10
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts during the settle", n)
	}
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts at 09:10, want 1", n)
	}
}

func TestSlotsSleptThroughAreEachMissed(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("hourly.md", schedule("Inbox", "daily every 1h 09:00-12:00", "Check the inbox."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(8, 50))
	r.wakeAt(at(12, 30))
	r.tick()
	r.tick()
	r.tick()
	want := []string{"09:00 " + asleep(), "10:00 " + asleep(), "11:00 " + asleep(), "12:00 " + asleep()}
	if got := r.missed(); !slices.Equal(got, want) {
		t.Fatalf("missed = %q, want %q", got, want)
	}
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts", n)
	}
}

func TestARestartRefusalPastTenMinutesIsMissed(t *testing.T) {
	r := morning(t)
	r.chat.setResting(true, nil)
	r.until(at(9, 0))
	r.clock.pass(9 * time.Minute)
	r.tick() // 09:10, still refused
	r.chat.setResting(false, nil)
	r.tick() // 09:11
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts after the restart backed out too late", n)
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"refused", "missed"}) {
		t.Fatalf("outcomes = %q", got)
	}
	if got := r.missed(); !slices.Equal(got, []string{"09:00 Nushi was restarting"}) {
		t.Fatalf("missed = %q", got)
	}
}

func TestARestartThatBacksOutInTimeFires(t *testing.T) {
	r := morning(t)
	r.chat.setResting(true, nil)
	r.until(at(9, 0))
	r.clock.pass(4 * time.Minute)
	r.tick() // 09:05
	r.chat.setResting(false, nil)
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts at 09:06, want 1", n)
	}
}

func TestARefusedSlotTheNextDaemonFindsTooLateIsMissed(t *testing.T) {
	r := morning(t)
	r.chat.setResting(true, nil)
	r.until(at(9, 0))
	r.chat.setResting(false, nil)
	r.restart(12 * time.Minute)
	r.tick()
	if got := r.missed(); !slices.Equal(got, []string{"09:00 Nushi was not running"}) {
		t.Fatalf("missed = %q", got)
	}
}

// crashed writes the state a daemon left as it crashed at 09:01, with one
// run of the 09:00 slot open: started or still queued.
func crashed(t *testing.T, started bool) *rig {
	t.Helper()
	r := morning(t)
	r.s.Close()
	st := r.slots()
	sl := st.Schedules["morning.md"]
	sl.Handled = at(9, 0)
	st.Schedules["morning.md"], st.LastTick = sl, at(9, 1)
	testcheck.Write(t, filepath.Join(r.dir, slotsName), testcheck.JSON(t, st))
	row := runRow{ID: "r_crashed", Schedule: "morning.md", Name: "Morning prep", Due: at(9, 0)}
	if started {
		row.Started = at(9, 0)
	}
	testcheck.Write(t, filepath.Join(r.dir, runsName), testcheck.JSON(t, []runRow{row}))
	r.clock.pass(at(9, 1).Sub(r.clock.Now()))
	return r
}

func TestARunStartedBeforeACrashIsInterruptedAndNotFiredAgain(t *testing.T) {
	r := crashed(t, true)
	r.restart(2 * time.Minute) // 09:03
	for range 10 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts: an interrupted run fired again", n)
	}
	rows := r.runs()
	if len(rows) != 1 || rows[0].Outcome != model.OutcomeInterrupted || !rows[0].Ended.Equal(at(9, 3)) {
		t.Fatalf("runs = %+v", rows)
	}
}

func TestARunQueuedButNeverStartedRefiresOnTime(t *testing.T) {
	r := crashed(t, false)
	r.restart(2 * time.Minute) // 09:03
	r.tick()                   // 09:04, the settle runs to 09:05
	r.tick()
	sent := r.chat.sent()
	if len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
		t.Fatalf("prompts = %+v, want the 09:00 slot again", sent)
	}
	rows := r.runs()
	if len(rows) != 1 || rows[0].ID == "r_crashed" {
		t.Fatalf("runs = %+v, want the open row gone and one new", rows)
	}
}

func TestARunQueuedButNeverStartedIsMissedWhenTooLate(t *testing.T) {
	r := crashed(t, false)
	r.restart(20 * time.Minute)
	r.tick()
	r.tick()
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts", n)
	}
	if got := r.missed(); !slices.Equal(got, []string{"09:00 Nushi was not running"}) {
		t.Fatalf("missed = %q", got)
	}
}

// A sometime window that ends in a spring-forward gap ends past the gap,
// as its slots are placed: 02:30 on 2026-03-08 in New York is 03:30 EDT,
// not the 01:30 EST time.Date gives, so no slot of the window is found
// after its own end.
func TestASometimeWindowEndingInTheSpringGapStaysOpen(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	testcheck.NoErr(t, err)
	w, err := schedulefile.ParseWhen("daily sometime 01:00-02:30")
	testcheck.NoErr(t, err)
	evening := time.Date(2026, 3, 8, 23, 0, 0, 0, ny)
	for i := range 40 {
		file := fmt.Sprintf("look-%d.md", i)
		slot, ok := w.Latest(file, evening, ny)
		if !ok {
			t.Fatalf("%s: no slot", file)
		}
		if end := limit(w, slot, ny); end.Before(slot) {
			t.Errorf("%s: the window ends at %v, before its slot at %v", file, end, slot)
		}
	}
	if end := limit(w, time.Date(2026, 3, 8, 1, 10, 0, 0, ny), ny); !end.Equal(time.Date(2026, 3, 8, 3, 30, 0, 0, ny)) {
		t.Errorf("the window ends at %v, want 03:30 EDT", end)
	}
}

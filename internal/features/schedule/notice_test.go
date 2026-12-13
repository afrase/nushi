package schedule

import (
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// notice is how fakeChat records a schedule notice.
func notice(text string) string {
	return "c_test " + model.NoticeSchedule + " " + text
}

func TestATickMidTurnStillGivesTheNoticeAtTheTurnsEnd(t *testing.T) {
	r := morning(t)
	r.working()
	r.home.put("evening.md", schedule("Evening", "daily 18:00", "Wrap up."))
	r.tick()
	if got := r.home.committed(); !slices.Equal(got, []string{"Schedules changed", "Schedules changed"}) {
		t.Fatalf("commits = %q: the change mid-turn is committed at once", got)
	}
	if got := r.chat.noticed(); len(got) != 0 {
		t.Fatalf("notices before the turn's end: %q", got)
	}
	r.tick()
	r.done()
	if got := r.chat.noticed(); !slices.Equal(got, []string{notice("Schedule added: Evening")}) {
		t.Fatalf("notices = %q", got)
	}
	r.working()
	r.done()
	if got := r.chat.noticed(); len(got) != 1 {
		t.Fatalf("notices = %q after a second turn, want the one", got)
	}
}

func TestAChangeFoundAtTheTurnsEndGetsANotice(t *testing.T) {
	r := morning(t)
	r.home.put("evening.md", schedule("Evening", "daily 18:00", "Wrap up."))
	r.working()
	r.home.put("morning.md", schedule("Morning prep", "weekdays 08:30", "Look over the day."))
	r.done()
	want := []string{notice("Schedule added: Evening"), notice("Schedule changed: Morning prep")}
	if got := r.chat.noticed(); !slices.Equal(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	r.working()
	r.home.remove("evening.md")
	r.done()
	if got := r.chat.noticed(); !slices.Equal(got, append(want, notice("Schedule removed: Evening"))) {
		t.Fatalf("notices = %q after the removal", got)
	}
}

func TestAnIdleEditGetsNoNotice(t *testing.T) {
	r := morning(t)
	r.home.put("evening.md", schedule("Evening", "daily 18:00", "Wrap up."))
	r.tick()
	r.working()
	r.done()
	if got := r.chat.noticed(); len(got) != 0 {
		t.Fatalf("notices = %q for an edit made while idle", got)
	}
	if got := r.home.committed(); len(got) != 2 {
		t.Fatalf("commits = %q: the idle edit is still committed", got)
	}
}

func TestAFileThatDoesNotReadIsNamedByItsFile(t *testing.T) {
	r := morning(t)
	r.working()
	r.home.put("broken.md", "name: Broken\nwhen: daily 5am\n---\n")
	r.done()
	if got := r.chat.noticed(); !slices.Equal(got, []string{notice("Schedule added: broken")}) {
		t.Fatalf("notices = %q", got)
	}
}

func TestATurnsEndWhileOffReadsNothing(t *testing.T) {
	r := newRig(t, at(7, 0))
	testcheck.NoErr(t, r.s.Start())
	r.s.TurnedOff()
	r.working()
	r.home.put("evening.md", schedule("Evening", "daily 18:00", "Wrap up."))
	r.done()
	if got := r.chat.noticed(); len(got) != 0 {
		t.Fatalf("notices = %q while off", got)
	}
	if got := r.home.committed(); len(got) != 0 {
		t.Fatalf("commits = %q while off", got)
	}
}

// Turn on takes schedules/ as it finds it: the starter dream.md is no
// change, so the first turn's end, before any tick, adds no notice and
// commits nothing.
func TestTurnOnTakesTheStarterFilesAsTheyAre(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("dream.md", schedule("Dream", "daily 03:00", "Dream."))
	testcheck.NoErr(t, r.s.TurnedOn())
	r.working()
	r.clock.pass(30 * time.Second)
	r.done()
	if got := r.chat.noticed(); len(got) != 0 {
		t.Fatalf("notices = %q for a starter file", got)
	}
	if got := r.home.committed(); len(got) != 0 {
		t.Fatalf("commits = %q for a starter file", got)
	}
	st := r.slots().Schedules["dream.md"]
	if !st.Added.Equal(at(7, 0)) || !st.NotBefore.Equal(at(7, 0)) || st.Sum == "" {
		t.Fatalf("slot = %+v, want added and notBefore at Turn on", st)
	}
	r.home.put("dream.md", schedule("Dream", "daily 04:00", "Dream."))
	r.tick()
	if got := r.home.committed(); !slices.Equal(got, []string{"Schedules changed"}) {
		t.Fatalf("commits = %q after an edit", got)
	}
}

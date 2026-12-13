package schedule

import (
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// lateMorning is morning's schedule with a late line: "run", "skip" or
// none.
func lateMorning(t *testing.T, late string) *rig {
	t.Helper()
	r := newRig(t, at(7, 0))
	text := "name: Morning prep\nwhen: daily 09:00\non: true\n"
	if late != "" {
		text += "late: " + late + "\n"
	}
	r.home.put("morning.md", text+"---\nLook over the day.\n")
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	return r
}

// settled ticks through the settle after a wake or a start.
func (r *rig) settled() {
	r.tick()
	r.tick()
}

func TestLateRunFiresASlotFoundElevenMinutesLateAfterTheSettle(t *testing.T) {
	r := lateMorning(t, "run")
	r.until(at(8, 50))
	r.wakeAt(at(9, 11))
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts during the settle", n)
	}
	r.tick()
	sent := r.chat.sent()
	if len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
		t.Fatalf("prompts = %+v at 09:13, want the 09:00 slot", sent)
	}
	if got := r.missed(); len(got) != 0 {
		t.Fatalf("missed = %q", got)
	}
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the late slot once", n)
	}
}

func TestLateRunFiresHoursLate(t *testing.T) {
	r := lateMorning(t, "run")
	r.until(at(8, 50))
	r.wakeAt(at(15, 30))
	r.settled()
	if sent := r.chat.sent(); len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
		t.Fatalf("prompts = %+v, want the 09:00 slot", sent)
	}
}

func TestLateSkipIsMissedAsWithNoLine(t *testing.T) {
	for _, late := range []string{"skip", ""} {
		r := lateMorning(t, late)
		r.until(at(8, 50))
		r.wakeAt(at(9, 11))
		for range 15 {
			r.tick()
		}
		if n := len(r.chat.sent()); n != 0 {
			t.Fatalf("late %q: %d prompts for a slot found 11 minutes late", late, n)
		}
		if got := r.missed(); !slices.Equal(got, []string{"09:00 " + asleep()}) {
			t.Fatalf("late %q: missed = %q", late, got)
		}
	}
}

func TestLateRunFiresOnlyTheLatestMissedSlot(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("hourly.md", "name: Inbox\nwhen: daily every 1h 09:00-12:00\non: true\nlate: run\n---\nCheck the inbox.\n")
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(8, 50))
	r.wakeAt(at(12, 30))
	r.settled()
	r.tick()
	sent := r.chat.sent()
	if len(sent) != 1 || !sent[0].due.Equal(at(12, 0)) {
		t.Fatalf("prompts = %+v, want the 12:00 slot alone", sent)
	}
	want := []string{"09:00 " + asleep(), "10:00 " + asleep(), "11:00 " + asleep()}
	if got := r.missed(); !slices.Equal(got, want) {
		t.Fatalf("missed = %q, want %q", got, want)
	}
}

func TestLateRunFiresASlotPassedWhileTheDaemonWasDown(t *testing.T) {
	r := lateMorning(t, "run")
	r.until(at(8, 30))
	r.restart(2 * time.Hour) // 10:30
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts during the start's settle", n)
	}
	r.tick()
	if sent := r.chat.sent(); len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
		t.Fatalf("prompts = %+v, want the 09:00 slot", sent)
	}
}

func TestLateRunWaitsOutARestartRefusal(t *testing.T) {
	r := lateMorning(t, "run")
	r.chat.setResting(true, nil)
	r.until(at(9, 0))
	for range 20 {
		r.tick()
	}
	r.chat.setResting(false, nil)
	r.tick() // 09:21
	if sent := r.chat.sent(); len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
		t.Fatalf("prompts = %+v, want the refused 09:00 slot", sent)
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"refused", ""}) {
		t.Fatalf("outcomes = %q", got)
	}
}

func TestLateRunWaitsOutARestartToTheNextDaemon(t *testing.T) {
	r := lateMorning(t, "run")
	r.chat.setResting(true, nil)
	r.until(at(9, 0))
	r.chat.setResting(false, nil)
	r.restart(30 * time.Minute)
	r.settled()
	if sent := r.chat.sent(); len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
		t.Fatalf("prompts = %+v, want the refused 09:00 slot", sent)
	}
}

func TestListCarriesLate(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("late.md", "name: Late\nwhen: daily 09:00\non: true\nlate: run\n---\nGo.\n")
	r.home.put("skip.md", "name: Skip\nwhen: daily 09:00\non: true\nlate: skip\n---\nGo.\n")
	r.home.put("plain.md", schedule("Plain", "daily 09:00", "Go."))
	testcheck.NoErr(t, r.s.Start())
	list, err := r.s.List()
	testcheck.NoErr(t, err)
	var got []string
	for _, sc := range list {
		if sc.Late {
			got = append(got, sc.File)
		}
	}
	if !slices.Equal(got, []string{"late.md"}) {
		t.Fatalf("late = %q, want late.md alone", got)
	}
}

// An edit of a schedule's task alone keeps a due slot: only when and on
// set notBefore (spec 6.4), so a late slot still fires once.
func TestEditingOnlyTheTaskKeepsALateSlot(t *testing.T) {
	r := lateMorning(t, "run")
	r.until(at(8, 50))
	r.wakeAt(at(11, 0))
	r.home.put("morning.md", "name: Morning prep\nwhen: daily 09:00\non: true\nlate: run\n---\nLook over the day, and the mail.\n")
	r.settled()
	r.tick()
	sent := r.chat.sent()
	if len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) || sent[0].text != "Look over the day, and the mail." {
		t.Fatalf("prompts = %+v, want the 09:00 slot with the new task", sent)
	}
	if got := r.home.committed(); !slices.Contains(got, "Schedules changed") {
		t.Fatalf("commits = %q: the edit is still committed", got)
	}
}

// An edit of when still sets notBefore: 09:00 moved to 10:00 at 11:00
// doesn't fire 10:00.
func TestEditingWhenStillSetsNotBefore(t *testing.T) {
	r := lateMorning(t, "run")
	r.until(at(8, 50))
	r.wakeAt(at(11, 0))
	r.home.put("morning.md", "name: Morning prep\nwhen: daily 10:00\non: true\nlate: run\n---\nLook over the day.\n")
	r.settled()
	r.tick()
	if sent := r.chat.sent(); len(sent) != 0 {
		t.Fatalf("prompts = %+v after moving the time", sent)
	}
}

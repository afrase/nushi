package schedule

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/schedulefile"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestReadingAScheduleAddsIt(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	st := r.slots().Schedules["morning.md"]
	if !st.Added.Equal(at(7, 1)) || !st.NotBefore.Equal(at(7, 0)) || st.Sum == "" || !st.Handled.IsZero() {
		t.Fatalf("slot = %+v, want added 07:01 and notBefore the start's 07:00", st)
	}
	if got := r.home.committed(); !slices.Equal(got, []string{"Schedules changed"}) {
		t.Fatalf("commits = %q", got)
	}
	if r.published() != 1 {
		t.Fatalf("published %d SchedulesChanged, want 1", r.published())
	}
	if !r.slots().LastTick.Equal(at(7, 1)) {
		t.Fatalf("lastTick = %v", r.slots().LastTick)
	}
}

func TestAnUnchangedFolderCommitsNothing(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.tick()
	r.tick()
	if got := r.home.committed(); len(got) != 1 {
		t.Fatalf("commits = %q, want one", got)
	}
}

func TestAnEditSetsNotBeforeAndKeepsAdded(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.home.put("morning.md", schedule("Morning prep", "daily 08:00", "Look over the day."))
	r.tick()
	st := r.slots().Schedules["morning.md"]
	if !st.Added.Equal(at(7, 1)) || !st.NotBefore.Equal(at(7, 1)) {
		t.Fatalf("slot = %+v, want added 07:01, notBefore the last read's 07:01", st)
	}
	if got := r.home.committed(); len(got) != 2 {
		t.Fatalf("commits = %q, want two", got)
	}
}

func TestARemovedScheduleIsForgotten(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.home.remove("morning.md")
	r.tick()
	if _, ok := r.slots().Schedules["morning.md"]; ok {
		t.Fatal("a removed schedule is still in slots.json")
	}
	if got := r.home.committed(); len(got) != 2 {
		t.Fatalf("commits = %q, want two", got)
	}
}

func TestAnEditWhileTheDaemonWasDownCounts(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.s.Close()

	r.home.put("morning.md", schedule("Morning prep", "daily 08:00", "Look over the day."))
	r.clock.pass(time.Hour)
	r.s = r.build()
	t.Cleanup(r.s.Close)
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	st := r.slots().Schedules["morning.md"]
	if !st.NotBefore.Equal(at(8, 1)) || !st.Added.Equal(at(7, 1)) {
		t.Fatalf("slot = %+v, want notBefore the start's 08:01 and added kept", st)
	}
}

func TestAScheduleWrittenSecondsBeforeItsSlotFires(t *testing.T) {
	for _, when := range []string{"once 2026-12-14 09:00", "daily 09:00"} {
		t.Run(when, func(t *testing.T) {
			r := newRig(t, at(7, 0))
			testcheck.NoErr(t, r.s.Start())
			r.tick()
			r.clock.pass(at(8, 59).Add(10*time.Second).Sub(r.clock.Now()) - time.Minute)
			r.tick() // the last read before the write, at 08:59:10
			r.clock.pass(30 * time.Second)
			r.home.put("bread.md", schedule("Bread order", when, "Order the flour."))
			r.clock.pass(30 * time.Second)
			r.step() // 09:00:10
			sent := r.chat.sent()
			if len(sent) != 1 || !sent[0].due.Equal(at(9, 0)) {
				t.Fatalf("prompts = %d, want the 09:00 slot fired", len(sent))
			}
			if got := r.slots().Schedules["bread.md"].NotBefore; !got.Equal(at(8, 59).Add(10 * time.Second)) {
				t.Fatalf("notBefore = %v, want the last read's 08:59:10", got)
			}
		})
	}
}

func TestAScheduleWrittenBeforeTheFirstTickAfterAStartFires(t *testing.T) {
	r := newRig(t, at(8, 59))
	testcheck.NoErr(t, r.s.Start())
	r.home.put("bread.md", schedule("Bread order", "once 2026-12-14 09:00", "Order the flour."))
	r.clock.pass(70 * time.Second)
	r.step() // 09:00:10, the first read since the start
	r.clock.pass(settleFor)
	r.step() // past the start's settle
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the 09:00 slot fired", n)
	}
}

func TestAnEditJustAfterAWakeDoesNotCountTheSleep(t *testing.T) {
	for _, wake := range []time.Time{at(9, 31), at(10, 0)} {
		t.Run(wake.Format("15:04"), func(t *testing.T) {
			r := newRig(t, at(7, 0))
			testcheck.NoErr(t, r.s.Start())
			r.home.put("bread.md", schedule("Bread order", "daily 08:00", "Order the flour."))
			r.tick()
			r.tick() // the last read before the sleep, at 07:02
			r.clock.sleep(wake.Sub(r.clock.Now()))
			r.home.put("bread.md", schedule("Bread order", "daily 09:30", "Order the flour."))
			r.clock.pass(10 * time.Second)
			r.step() // the wake's tick sees the edit made after it
			if got := r.slots().Schedules["bread.md"].NotBefore; !got.Equal(wake) {
				t.Fatalf("notBefore = %v, want the wake's %v", got, wake)
			}
			for range 4 {
				r.tick()
			}
			if n := len(r.chat.sent()); n != 0 {
				t.Fatalf("%d prompts: 09:30, set after it passed, fired", n)
			}
			if got := r.missed(); len(got) != 0 {
				t.Fatalf("missed = %q: 09:30, set after it passed, was missed", got)
			}
		})
	}
}

func TestAnEditSeenAfterTheClockWentBackIsNotBeforeNow(t *testing.T) {
	r := newRig(t, at(9, 30))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.clock.pass(-time.Hour)
	r.home.put("bread.md", schedule("Bread order", "daily 08:00", "Order the flour."))
	r.step()
	if got := r.slots().Schedules["bread.md"].NotBefore; !got.Equal(at(8, 31)) {
		t.Fatalf("notBefore = %v, want now, 08:31", got)
	}
}

func TestDueIsTheLatestSlotAfterHandledAndNotBefore(t *testing.T) {
	when, err := schedulefile.ParseWhen("daily 09:00")
	testcheck.NoErr(t, err)
	for _, c := range []struct {
		name string
		st   slot
		now  time.Time
		want time.Time
	}{
		{"a slot just passed", slot{NotBefore: at(7, 0)}, at(9, 0), at(9, 0)},
		{"handled already", slot{NotBefore: at(7, 0), Handled: at(9, 0)}, at(9, 5), time.Time{}},
		{"yesterday's handled, today's due", slot{NotBefore: at(7, 0), Handled: at(9, 0).AddDate(0, 0, -1)}, at(9, 1), at(9, 0)},
		{"before notBefore", slot{NotBefore: at(9, 1)}, at(9, 5), time.Time{}},
		{"at notBefore", slot{NotBefore: at(9, 0)}, at(9, 5), at(9, 0)},
		{"a minute before", slot{NotBefore: at(7, 0)}, at(8, 59), time.Time{}},
	} {
		got, ok := due(when, "morning.md", c.st, c.now, zone)
		if ok != !c.want.IsZero() || !got.Equal(c.want) {
			t.Errorf("%s: due = %v, %v; want %v", c.name, got, ok, c.want)
		}
	}
}

func TestNineMovedToEightAtHalfPastEightIsNotDue(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.clock.pass(89 * time.Minute)
	r.home.put("morning.md", schedule("Morning prep", "daily 08:00", "Look over the day."))
	r.tick()
	st := r.slots().Schedules["morning.md"]
	when, err := schedulefile.ParseWhen("daily 08:00")
	testcheck.NoErr(t, err)
	if slot, ok := due(when, "morning.md", st, r.clock.Now(), zone); ok {
		t.Fatalf("08:00 is due at 08:31 after the move: %v", slot)
	}
}

func TestAHandledTimeLaterThanNowIsClamped(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.s.Close()
	r.s = r.build()
	t.Cleanup(r.s.Close)
	st := r.slots()
	s := st.Schedules["morning.md"]
	s.Handled = at(9, 0).AddDate(0, 0, 1)
	st.Schedules["morning.md"] = s
	testcheck.Write(t, filepath.Join(r.dir, slotsName), testcheck.JSON(t, st))

	testcheck.NoErr(t, r.s.Start())
	r.tick()
	if got := r.slots().Schedules["morning.md"].Handled; !got.Equal(at(7, 2)) {
		t.Fatalf("handled = %v, want clamped to 07:02", got)
	}
}

func TestTurnedOnSetsEveryNotBefore(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	r.home.put("evening.md", schedule("Evening", "daily 18:00", "Wrap up."))
	testcheck.NoErr(t, r.s.TurnedOn())
	r.tick()
	r.s.TurnedOff()
	r.clock.pass(3 * time.Hour)
	testcheck.NoErr(t, r.s.TurnedOn())
	for file, st := range r.slots().Schedules {
		if !st.NotBefore.Equal(at(10, 1)) {
			t.Errorf("%s: notBefore = %v, want 10:01", file, st.NotBefore)
		}
	}
}

func TestTicksRunOnlyWhileOn(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	r.tick()
	if _, err := os.Stat(filepath.Join(r.dir, slotsName)); err == nil {
		t.Fatal("a tick before Start wrote slots.json")
	}
	testcheck.NoErr(t, r.s.Start())
	r.s.TurnedOff()
	r.tick()
	if got := r.home.committed(); len(got) != 0 {
		t.Fatalf("a tick after Turn off read the folder: %q", got)
	}
	testcheck.NoErr(t, r.s.TurnedOn())
	r.home.put("morning.md", schedule("Morning prep", "daily 08:00", "Look over the day."))
	r.tick()
	if got := r.home.committed(); len(got) != 1 {
		t.Fatalf("commits = %q for an edit after Turn on, want one", got)
	}
}

func TestAnUnreadableSlotsFileIsSetAside(t *testing.T) {
	r := newRig(t, at(7, 0))
	testcheck.Write(t, filepath.Join(r.dir, slotsName), "{not json")
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	entries, err := os.ReadDir(r.dir)
	testcheck.NoErr(t, err)
	aside := false
	for _, e := range entries {
		aside = aside || strings.HasPrefix(e.Name(), slotsName+".unreadable-")
	}
	if !aside {
		t.Fatalf("no set-aside copy in %v", entries)
	}
	if _, ok := r.slots().Schedules["morning.md"]; !ok {
		t.Fatal("slots.json was not written afresh")
	}
}

func TestRunStepsOnEachTick(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan chan struct{})
	ran := make(chan struct{})
	go func() {
		r.s.Run(ctx, ticks)
		close(ran)
	}()
	done := make(chan struct{})
	ticks <- done
	<-done
	if got := r.home.committed(); len(got) != 1 {
		t.Fatalf("commits = %q after a tick", got)
	}
	cancel()
	<-ran
}

// Turn off waits out a tick in flight: a prompt it sent is reported live,
// for the assistant to stop, and nothing fires after.
func TestTurnOffWaitsOutATickInFlight(t *testing.T) {
	r := newRig(t, at(8, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	testcheck.NoErr(t, r.s.TurnedOn())
	r.clock.pass(59 * time.Minute)
	r.home.hold, r.home.held = make(chan struct{}), make(chan struct{}, 1)
	stepped := make(chan struct{})
	go func() {
		defer close(stepped)
		r.tick()
	}()
	<-r.home.held
	off := make(chan bool, 1)
	go func() { off <- r.s.TurnedOff() }()
	testcheck.Wait(t, "Turn off to begin", func() bool { return !r.s.ticking() })
	select {
	case <-off:
		t.Fatal("Turn off returned while a tick was sending")
	default:
	}
	close(r.home.hold)
	<-stepped
	if live := <-off; !live {
		t.Error("Turn off did not report the prompt the tick sent")
	}
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the one sent before Turn off", n)
	}
}

// Turn off during a tick that is about to start the dream: no dream
// starts.
func TestTurnOffBeforeTheDreamStartsStopsIt(t *testing.T) {
	r := newRig(t, at(2, 0))
	r.home.put(dreamFile, dreamText)
	testcheck.NoErr(t, r.s.TurnedOn())
	r.clock.pass(59 * time.Minute)
	r.dreams.mu.Lock()
	r.dreams.hold, r.dreams.held = make(chan struct{}), make(chan struct{}, 1)
	r.dreams.mu.Unlock()
	stepped := make(chan struct{})
	go func() {
		defer close(stepped)
		r.tick()
	}()
	<-r.dreams.held
	off := make(chan bool, 1)
	go func() { off <- r.s.TurnedOff() }()
	testcheck.Wait(t, "Turn off to begin", func() bool { return !r.s.ticking() })
	close(r.dreams.hold)
	<-stepped
	<-off
	if n := len(r.dreams.calls); n != 0 || r.s.Busy() {
		t.Fatalf("%d dreams started across Turn off, dreaming %v", n, r.s.Busy())
	}
}

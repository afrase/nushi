package schedule

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// fakeOffers are the assistant's offers: its switch, and the notices
// posted, as "chatID file name: text". Each post checks the scheduler's
// lock is free: the scheduler must never call out while holding it.
type fakeOffers struct {
	r      *rig
	mu     sync.Mutex
	off    bool
	posted []string
}

func (o *fakeOffers) OffersOn() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return !o.off
}

func (o *fakeOffers) AddRunOffer(chatID, file, name, text string) error {
	// Nothing else takes the scheduler's lock while a test's tick or a
	// run's end posts, so a lock taken means the caller holds it.
	if o.r.s.mu.TryLock() {
		o.r.s.mu.Unlock()
	} else {
		o.r.t.Error("AddRunOffer called under the scheduler's lock")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.posted = append(o.posted, chatID+" "+file+" "+name+": "+text)
	return nil
}

func (o *fakeOffers) notices() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.posted...)
}

// offering gives the rig's scheduler fake offers, on.
func (r *rig) offering() *fakeOffers {
	o := &fakeOffers{r: r}
	r.s.UseOffers(o)
	return o
}

func TestAMissedRunIsOffered(t *testing.T) {
	r := morning(t)
	o := r.offering()
	r.until(at(8, 50))
	r.wakeAt(at(9, 11))
	for range 5 {
		r.tick()
	}
	want := []string{"c_test morning.md Morning prep: Morning prep did not run at 09:00. Run it now?"}
	if got := o.notices(); !slices.Equal(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts: a notice ran something", n)
	}
	if got := r.missed(); !slices.Equal(got, []string{"09:00 " + asleep()}) {
		t.Fatalf("missed = %q", got)
	}
}

func TestAMissedRunFromAnotherDaySaysTheDay(t *testing.T) {
	if got, want := missedText("Morning prep", at(8, 47), at(8, 58), zone), "Morning prep did not run at 08:47. Run it now?"; got != want {
		t.Errorf("today: %q, want %q", got, want)
	}
	if got, want := missedText("Morning prep", at(8, 47), at(7, 0).AddDate(0, 0, 1), zone), "Morning prep did not run on Mon 14 Dec at 08:47. Run it now?"; got != want {
		t.Errorf("yesterday: %q, want %q", got, want)
	}
	// The day is the zone's: 23:30 UTC on the 13th is 08:30 on the 14th
	// in the tests' zone.
	utc := time.Date(2026, 12, 13, 23, 30, 0, 0, time.UTC)
	if got, want := missedText("Morning prep", utc, at(9, 0), zone), "Morning prep did not run at 08:30. Run it now?"; got != want {
		t.Errorf("in the zone: %q, want %q", got, want)
	}
}

// A night asleep misses several slots of an hourly schedule: one notice,
// for the newest.
func TestOneNoticePerScheduleForItsNewestMiss(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("hourly.md", schedule("Inbox", "daily every 1h 09:00-12:00", "Check the inbox."))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:30", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	o := r.offering()
	r.tick()
	r.until(at(8, 50))
	r.wakeAt(at(12, 30))
	r.tick()
	want := []string{
		"c_test hourly.md Inbox: Inbox did not run at 12:00. Run it now?",
		"c_test morning.md Morning prep: Morning prep did not run at 09:30. Run it now?",
	}
	if got := o.notices(); !slices.Equal(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	if got := len(r.missed()); got != 5 {
		t.Fatalf("%d missed rows, want each slot's", got)
	}
}

func TestNoNoticeWhileOffersAreOff(t *testing.T) {
	r := morning(t)
	o := r.offering()
	o.off = true
	r.until(at(8, 50))
	r.wakeAt(at(9, 11))
	r.tick()
	if got := o.notices(); len(got) != 0 {
		t.Fatalf("notices = %q with offers off", got)
	}
	if got := r.missed(); len(got) != 1 {
		t.Fatalf("missed = %q, want the row kept", got)
	}
}

// The dream runs late, and so does a "late: run" schedule: neither is
// offered, nor the older slots a late run's newest one stands for.
func TestNoNoticeForTheDreamOrALateRun(t *testing.T) {
	r := lateMorning(t, "run")
	r.home.put(dreamFile, dreamText)
	o := r.offering()
	r.tick()
	r.wakeAt(at(10, 0).AddDate(0, 0, 1)) // asleep past two 09:00s and a 03:00
	r.settled()
	r.tick()
	if got := o.notices(); len(got) != 0 {
		t.Fatalf("notices = %q", got)
	}
	if got := r.missed(); len(got) == 0 {
		t.Fatal("no older slot missed: the test lost its point")
	}
}

func TestASlotMissedWhileTheDaemonWasDownIsOffered(t *testing.T) {
	r := morning(t)
	r.until(at(8, 30))
	r.restart(49 * time.Minute) // 09:19
	o := r.offering()
	r.tick()
	want := []string{"c_test morning.md Morning prep: Morning prep did not run at 09:00. Run it now?"}
	if got := o.notices(); !slices.Equal(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	r.tick()
	if got := o.notices(); len(got) != 1 {
		t.Fatalf("notices = %q, want it once", got)
	}
}

// A failure with no time left for a retry is offered as its run ends.
func TestAFailureWithNoTimeLeftIsOffered(t *testing.T) {
	r := prep(t)
	o := r.offering()
	r.clock.pass(9 * time.Minute)
	r.end(0, failed)
	want := []string{"c_test prep.md Morning prep: Morning prep did not run at 08:47. Run it now?"}
	if got := o.notices(); !slices.Equal(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	for range 3 {
		r.tick()
	}
	if got := o.notices(); len(got) != 1 {
		t.Fatalf("notices = %q, want one", got)
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts: the notice ran something", n)
	}
}

// A retry waiting is not offered: the run may still go.
func TestAWaitingRetryIsNotOffered(t *testing.T) {
	r := prep(t)
	o := r.offering()
	r.end(0, failed)
	r.tick()
	if got := o.notices(); len(got) != 0 {
		t.Fatalf("notices = %q while the retry waits", got)
	}
	r.tick()
	r.end(1, model.ScheduledEnd{End: model.TurnDone})
	if got := o.notices(); len(got) != 0 {
		t.Fatalf("notices = %q after the retry ran", got)
	}
}

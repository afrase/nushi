package schedule

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// prep is a rig with a daily 08:47 schedule, started at 07:00 and read
// once, its slot fired: the clock at 08:47.
func prep(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, at(7, 0))
	r.home.put("prep.md", schedule("Morning prep", "daily 08:47", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(8, 47))
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts at 08:47, want 1", n)
	}
	return r
}

// failed is a turn that ended with an error before any tool call.
var failed = model.ScheduledEnd{End: model.TurnFailed, Failure: "the network is down"}

// dues are the sent prompts' slots, as "15:04".
func (r *rig) dues() []string {
	var out []string
	for _, p := range r.chat.sent() {
		out = append(out, p.due.In(zone).Format("15:04"))
	}
	return out
}

// retrying says the scheduler holds a retry for file.
func (r *rig) retrying(file string) bool {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	_, ok := r.s.retries[file]
	return ok
}

func TestAFailedRunIsTriedAgainTwoMinutesLater(t *testing.T) {
	r := prep(t)
	r.started(0)
	r.end(0, failed)
	r.tick() // 08:48
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts a minute after the failure, want 1", n)
	}
	r.tick() // 08:49
	if got := r.dues(); !slices.Equal(got, []string{"08:47", "08:47"}) {
		t.Fatalf("prompts' slots = %q, want the 08:47 slot again", got)
	}
	r.started(1)
	r.end(1, model.ScheduledEnd{End: model.TurnDone})
	if got := r.outcomes(); !slices.Equal(got, []string{"failed", "done"}) {
		t.Fatalf("outcomes = %q, want each try its own row", got)
	}
	for range 9 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 2 {
		t.Fatalf("%d prompts, want the retry once", n)
	}
}

// Only a run that did nothing yet goes again.
func TestWhichEndsAreTriedAgain(t *testing.T) {
	for _, c := range []struct {
		name  string
		end   model.ScheduledEnd
		again bool
	}{
		{"failed before a tool", failed, true},
		{"the send or the reopen failed", model.ScheduledEnd{Failure: "Couldn't reopen the chat: gone"}, true},
		{"failed after a tool", model.ScheduledEnd{End: model.TurnFailed, Acted: true, Failure: "the network is down"}, false},
		{"stopped", model.ScheduledEnd{End: model.TurnStopped}, false},
		{"refused or out of tokens", model.ScheduledEnd{End: model.TurnDone}, false},
		{"quiet", model.ScheduledEnd{End: model.TurnDone, Quiet: true}, false},
		{"taken out of the queue", model.ScheduledEnd{Failure: "It was taken out of the queue.", Unqueued: true}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := prep(t)
			r.end(0, c.end)
			for range 3 {
				r.tick()
			}
			want := 1
			if c.again {
				want = 2
			}
			if n := len(r.chat.sent()); n != want {
				t.Fatalf("%d prompts, want %d", n, want)
			}
			if !c.again && len(r.runs()) != 1 {
				t.Fatalf("runs = %+v, want its one row", r.runs())
			}
		})
	}
}

func TestAFailedSendIsTriedAgain(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("prep.md", schedule("Morning prep", "daily 08:47", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.chat.setResting(false, errors.New("the chat is gone"))
	r.until(at(8, 47))
	r.chat.setResting(false, nil)
	r.tick()
	r.tick()
	if got := r.dues(); !slices.Equal(got, []string{"08:47"}) {
		t.Fatalf("prompts' slots = %q, want the retry at 08:49", got)
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"failed", ""}) {
		t.Fatalf("outcomes = %q", got)
	}
}

// A send the restart refuses is no failure: the slot is given back for
// the claim, never a retry.
func TestARestartsRefusalIsNotTriedAgain(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("prep.md", schedule("Morning prep", "daily 08:47", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.chat.mu.Lock()
	r.chat.refuse, r.chat.restOnRefuse = errors.New("restarting"), true
	r.chat.mu.Unlock()
	r.until(at(8, 47))
	if r.retrying("prep.md") {
		t.Fatal("a retry for a refused send")
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"refused"}) {
		t.Fatalf("outcomes = %q", got)
	}
}

func TestAFailureAt0855IsTriedAgainAt0857(t *testing.T) {
	r := prep(t)
	r.clock.pass(8 * time.Minute)
	r.end(0, failed)
	r.tick() // 08:56
	r.tick() // 08:57, the slot's last on-time minute
	if got := r.dues(); !slices.Equal(got, []string{"08:47", "08:47"}) {
		t.Fatalf("prompts' slots = %q", got)
	}
}

func TestAFailureWithNoTimeLeftIsMissed(t *testing.T) {
	r := prep(t)
	r.clock.pass(9 * time.Minute) // 08:56: a retry at 08:58 would be late
	r.end(0, failed)
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want no retry", n)
	}
	if got := r.missed(); !slices.Equal(got, []string{"08:47 the network is down"}) {
		t.Fatalf("missed = %q", got)
	}
	if got := r.slots().Schedules["prep.md"].Handled; !got.Equal(at(8, 47)) {
		t.Fatalf("handled = %v", got)
	}
}

func TestAFailedRetryIsMissed(t *testing.T) {
	r := prep(t)
	r.end(0, failed)
	r.tick()
	r.tick()
	r.end(1, model.ScheduledEnd{End: model.TurnFailed, Failure: "the model is overloaded"})
	for range 3 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 2 {
		t.Fatalf("%d prompts, want one retry only", n)
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"failed", "failed", "missed"}) {
		t.Fatalf("outcomes = %q", got)
	}
	if got := r.missed(); !slices.Equal(got, []string{"08:47 the model is overloaded"}) {
		t.Fatalf("missed = %q", got)
	}
}

// The Mac slept through the retry's two minutes and past the slot's
// limit: the slot is missed with the failure's words.
func TestARetrySleptPastItsLimitIsMissed(t *testing.T) {
	r := prep(t)
	r.end(0, failed)
	r.wakeAt(at(9, 30))
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want no late retry", n)
	}
	if got := r.missed(); !slices.Equal(got, []string{"08:47 the network is down"}) {
		t.Fatalf("missed = %q", got)
	}
}

func TestASometimeWindowKeepsItsRetryUntilItsEnd(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("loose.md", schedule("Loose", "daily sometime 08:00-10:00", "Tidy the list."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(10, 0))
	sent := r.chat.sent()
	if len(sent) != 1 {
		t.Fatalf("%d prompts by 10:00", len(sent))
	}
	slot := sent[0].due
	// The file's name and the date place the slot, the same on every run;
	// it fails at 09:57, more than 10 minutes past it, and the window's
	// end still has room for the retry.
	if slot.After(at(9, 46)) {
		t.Fatalf("slot %v leaves no room to tell the window from 10 minutes", slot)
	}
	r.clock.pass(at(9, 57).Sub(r.clock.Now()))
	r.end(0, failed)
	r.tick()
	r.tick() // 09:59
	if n := len(r.chat.sent()); n != 2 || !r.chat.sent()[1].due.Equal(slot) {
		t.Fatalf("prompts = %q, want the slot again within its window", r.dues())
	}
}

func TestRunNowIsNotTriedAgain(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("prep.md", schedule("Morning prep", "daily 08:47", "Look over the day."))
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.tick()
	r.tick()
	testcheck.NoErr(t, r.s.RunNow(t.Context(), "prep.md"))
	r.end(0, failed)
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want Run now's alone", n)
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"failed"}) {
		t.Fatalf("outcomes = %q", got)
	}
}

// Run now while a retry waits takes its place: one run, not two.
func TestRunNowDropsAWaitingRetry(t *testing.T) {
	r := prep(t)
	r.end(0, failed)
	testcheck.NoErr(t, r.s.RunNow(t.Context(), "prep.md"))
	r.end(1, model.ScheduledEnd{End: model.TurnDone})
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 2 {
		t.Fatalf("%d prompts, want the first and Run now's", n)
	}
}

func TestAScheduleTurnedOffDropsItsRetry(t *testing.T) {
	r := prep(t)
	r.end(0, failed)
	testcheck.NoErr(t, r.s.SetOn(t.Context(), "prep.md", false))
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want no retry of an off schedule", n)
	}
	if r.retrying("prep.md") {
		t.Fatal("the retry is still kept")
	}
	if got := r.missed(); len(got) != 0 {
		t.Fatalf("missed = %q", got)
	}
}

// A "late: run" schedule has no on-time limit, so its run fired late is
// tried again too.
func TestALateRunIsTriedAgain(t *testing.T) {
	r := lateMorning(t, "run")
	r.until(at(8, 50))
	r.wakeAt(at(10, 0))
	r.settled()
	r.end(0, failed)
	r.tick()
	r.tick()
	if got := r.dues(); !slices.Equal(got, []string{"09:00", "09:00"}) {
		t.Fatalf("prompts' slots = %q", got)
	}
}

// A retry due while the dream runs waits for it, past the slot's own
// limit, as a first fire does.
func TestARetryWaitsForTheDream(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("prep.md", schedule("Morning prep", "daily 08:47", "Look over the day."))
	r.home.put(dreamFile, "name: Dream\nwhen: daily 08:48\non: true\n---\n")
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	r.until(at(8, 47))
	r.end(0, failed)
	r.tick() // 08:48: the dream starts
	c := <-r.dreams.calls
	for range 12 {
		r.tick() // to 09:00, past 08:57
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts while the dream runs", n)
	}
	r.endDream(c, "", nil)
	r.tick()
	if got := r.dues(); !slices.Equal(got, []string{"08:47", "08:47"}) {
		t.Fatalf("prompts' slots = %q, want the retry after the dream", got)
	}
}

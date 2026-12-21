package schedule

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

const dreamText = "name: Dream\nwhen: daily 03:00\non: true\n---\n"

// dreamy is a rig with the default dream, started at 01:00 and read once.
func dreamy(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, at(1, 0))
	r.home.put(dreamFile, dreamText)
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	return r
}

// endDream ends the running dream's call and waits for the scheduler to
// keep it.
func (r *rig) endDream(c *dreamCall, report string, err error) {
	c.end <- dreamEnd{report: report, err: err}
	r.s.dreamers.Wait()
}

func TestTheDreamRunsAtItsTime(t *testing.T) {
	r := dreamy(t)
	r.until(at(2, 59))
	if r.s.Busy() {
		t.Fatal("dreaming before 03:00")
	}
	r.tick()
	c := <-r.dreams.calls
	if c.today {
		t.Fatal("a scheduled dream took today")
	}
	if !r.s.Busy() {
		t.Fatal("Busy is false while the dream runs: a restart would stop it")
	}
	if got := r.s.Running(); !slices.Equal(got, []model.Hold{{ChatID: "c_test", Why: "consolidating memory"}}) {
		t.Fatalf("Running = %+v", got)
	}
	r.clock.pass(5 * time.Minute)
	r.endDream(c, "Merged two notes.", nil)
	row := r.runs()[0]
	if row.Outcome != model.OutcomeDone || row.Report != "Merged two notes." || !row.Started.Equal(at(3, 0)) || !row.Ended.Equal(at(3, 5)) {
		t.Fatalf("run = %+v", row)
	}
	if r.s.Busy() || r.s.Running() != nil {
		t.Fatal("still busy after the dream ended")
	}
	r.tick()
	// The fake's call comes from the dream's goroutine, maybe after the
	// tick returns: Busy is set within it.
	if r.s.Busy() || r.s.Running() != nil || len(r.dreams.calls) != 0 {
		t.Fatal("a second dream on the same slot")
	}
}

func TestTheDreamRunsLateWithNoAgeLimit(t *testing.T) {
	r := dreamy(t)
	r.wakeAt(at(9, 0))
	r.tick()
	if r.s.Busy() || r.s.Running() != nil || len(r.dreams.calls) != 0 {
		t.Fatal("dreaming during the settle")
	}
	r.tick()
	c := <-r.dreams.calls
	r.endDream(c, "", nil)
	if got := r.outcomes(); !slices.Equal(got, []string{"done"}) {
		t.Fatalf("outcomes = %q", got)
	}
}

func TestNothingToDreamIsLoggedAndHandled(t *testing.T) {
	r := dreamy(t)
	r.dreams.set(false)
	r.until(at(3, 0))
	r.tick()
	if r.s.Busy() || r.s.Running() != nil || len(r.dreams.calls) != 0 {
		t.Fatal("dreamed with nothing to dream")
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"nothing"}) {
		t.Fatalf("outcomes = %q", got)
	}
	if got := r.slots().Schedules[dreamFile].Handled; !got.Equal(at(3, 0)) {
		t.Fatalf("handled = %v", got)
	}
}

func TestTheDreamWaitsForATurnToEnd(t *testing.T) {
	r := dreamy(t)
	r.working()
	r.until(at(3, 0))
	r.tick()
	if r.s.Busy() {
		t.Fatal("the dream started during a turn")
	}
	r.done()
	r.tick()
	if !r.s.Busy() {
		t.Fatal("the dream didn't start once the turn ended")
	}
	r.endDream(<-r.dreams.calls, "", nil)
}

// A focus chat's turn, which the scheduler doesn't follow, holds the
// dream as the chat's own turn does.
func TestTheDreamWaitsForAFocusChatsTurnToEnd(t *testing.T) {
	r := dreamy(t)
	r.dreams.setBusy(true)
	r.until(at(3, 0))
	r.tick()
	if r.s.Busy() || r.s.Running() != nil {
		t.Fatal("the dream started during a focus chat's turn")
	}
	r.dreams.setBusy(false)
	r.tick()
	if !r.s.Busy() {
		t.Fatal("the dream didn't start once the focus chat's turn ended")
	}
	r.endDream(<-r.dreams.calls, "", nil)
}

// Dream now during a long turn waits for it with no sign of life: that
// is no stall. Its count starts once the chats are quiet.
func TestADreamWaitingOnABusyChatIsNotStalled(t *testing.T) {
	r := dreamy(t)
	r.until(at(1, 30))
	r.dreams.setBusy(true)
	testcheck.NoErr(t, r.s.RunNow(t.Context(), dreamFile))
	c := <-r.dreams.calls
	r.until(at(2, 10))
	if !r.s.Busy() || r.runs()[0].Outcome != "" {
		t.Fatalf("run = %+v after a 40 minute wait: a wait is not a stall", r.runs()[0])
	}
	r.wantHolds(1, 1)
	r.dreams.setBusy(false)
	r.until(at(2, 24))
	if !r.s.Busy() {
		t.Fatal("stalled before 15 minutes of quiet")
	}
	r.tick()
	if r.s.Busy() || r.runs()[0].Outcome != model.OutcomeStalled {
		t.Fatalf("run = %+v, want stalled 15 minutes after the chats went quiet", r.runs()[0])
	}
	r.endDream(c, "", nil)
}

func TestTheDreamGoesFirstAndThePromptWaits(t *testing.T) {
	r := dreamy(t)
	r.home.put(dreamFile, "name: Dream\nwhen: daily 09:00\non: true\n---\n")
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	r.tick()
	r.until(at(9, 0))
	c := <-r.dreams.calls
	for range 5 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts while the dream ran", n)
	}
	r.endDream(c, "", nil)
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts after the dream, want 1", n)
	}
}

func TestAPromptWaitsForTheDreamTwentyMinutesAtMost(t *testing.T) {
	r := dreamy(t)
	r.home.put(dreamFile, "name: Dream\nwhen: daily 09:00\non: true\n---\n")
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	r.tick()
	r.until(at(9, 0))
	c := <-r.dreams.calls
	r.until(at(9, 19))
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts before 20 minutes", n)
	}
	r.tick()
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts at 09:20, want 1: it goes anyway", n)
	}
	if got := r.missed(); len(got) != 0 {
		t.Fatalf("missed = %q: the wait is the dream's, not late", got)
	}
	r.endDream(c, "", nil)
}

func TestTurningOffStopsTheDream(t *testing.T) {
	r := dreamy(t)
	r.until(at(3, 0))
	<-r.dreams.calls
	r.s.TurnedOff()
	r.s.dreamers.Wait()
	if r.s.Busy() {
		t.Fatal("busy after Turn off")
	}
	if row := r.runs()[0]; row.Outcome != model.OutcomeInterrupted {
		t.Fatalf("run = %+v", row)
	}
}

func TestClosingStopsTheDream(t *testing.T) {
	r := dreamy(t)
	r.until(at(3, 0))
	<-r.dreams.calls
	r.s.Close()
	if row := r.runs()[0]; row.Outcome != model.OutcomeInterrupted {
		t.Fatalf("run = %+v", row)
	}
}

func TestAFailedDreamKeepsItsError(t *testing.T) {
	r := dreamy(t)
	r.until(at(3, 0))
	r.endDream(<-r.dreams.calls, "", errors.New("the session could not start"))
	if row := r.runs()[0]; row.Outcome != model.OutcomeFailed || row.Note != "the session could not start" {
		t.Fatalf("run = %+v", row)
	}
}

func TestADreamOffNeverRuns(t *testing.T) {
	r := dreamy(t)
	r.home.put(dreamFile, "name: Dream\nwhen: daily 03:00\non: false\n---\n")
	r.until(at(4, 0))
	if r.s.Busy() || len(r.dreams.calls) != 0 {
		t.Fatal("a dream that is off ran")
	}
}

// A turn's end that comes after Turn off, while the scheduler no longer
// follows the chat, doesn't leave it busy: the dream still runs after
// Turn on.
func TestATurnEndMissedAcrossTurnOffDoesNotHoldTheDream(t *testing.T) {
	r := newRig(t, at(1, 0))
	r.home.put(dreamFile, dreamText)
	testcheck.NoErr(t, r.s.TurnedOn())
	r.working()
	r.s.TurnedOff()
	r.home.mu.Lock()
	r.home.chat = ""
	r.home.mu.Unlock()
	r.done()
	r.home.mu.Lock()
	r.home.chat = "c_test"
	r.home.mu.Unlock()
	testcheck.NoErr(t, r.s.TurnedOn())
	r.until(at(3, 0))
	// The tick starts the dream before it returns, but the dream's call
	// reaches the fake from its own goroutine, maybe later.
	if r.s.Running() == nil {
		t.Fatal("no dream at 03:00: the scheduler still thinks a turn runs")
	}
	r.endDream(<-r.dreams.calls, "", nil)
}

// A prompt held for the dream, then run by Run now, leaves no stale
// mark: the next day's slot waits for that day's dream again.
func TestAHeldPromptRunByHandWaitsForTheNextDream(t *testing.T) {
	r := dreamy(t)
	r.home.put(dreamFile, "name: Dream\nwhen: daily 09:00\non: true\n---\n")
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	r.tick()
	r.until(at(9, 0))
	c := <-r.dreams.calls
	r.tick()
	testcheck.NoErr(t, r.s.RunNow(t.Context(), "morning.md"))
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.endDream(c, "", nil)
	r.until(at(9, 0).AddDate(0, 0, 1))
	c = <-r.dreams.calls
	for range 3 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want the next day's to wait for its dream", n)
	}
	r.endDream(c, "", nil)
}

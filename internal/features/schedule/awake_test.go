package schedule

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// wantHolds fails the test unless held and started are as given.
func (r *rig) wantHolds(held, started int) {
	r.t.Helper()
	if h, s := r.holds(); h != held || s != started {
		r.t.Fatalf("keep-awake: %d held, %d taken; want %d and %d", h, s, held, started)
	}
}

func TestAPromptRunKeepsTheComputerAwakeUntilItsEnd(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.wantHolds(1, 1)
	r.started(0)
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.wantHolds(0, 1)
}

func TestWaitingOnTheUserLetsTheComputerSleep(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.started(0)
	r.s.Follow(model.Event{ChatID: "c_test", Status: &model.Status{Busy: true, Waiting: true}})
	r.wantHolds(0, 1)
	if got := r.runs()[0].Outcome; got != model.OutcomeWaiting {
		t.Fatalf("outcome = %q while waiting", got)
	}
	r.clock.pass(time.Hour)
	r.tick()
	if got := r.runs()[0].Outcome; got != model.OutcomeWaiting {
		t.Fatalf("outcome = %q after an hour's wait: a wait is not a stall", got)
	}
	r.s.Follow(model.Event{ChatID: "c_test", Status: &model.Status{Busy: true}})
	r.wantHolds(1, 2)
	if got := r.runs()[0].Outcome; got != "" {
		t.Fatalf("outcome = %q once answered", got)
	}
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.wantHolds(0, 2)
}

func TestFifteenMinutesWithNoSignOfLifeLetTheComputerSleep(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	r.started(0)
	r.until(at(9, 14))
	r.wantHolds(1, 1)
	r.tick()
	r.wantHolds(0, 1)
	if got := r.runs()[0].Outcome; got != model.OutcomeStalled {
		t.Fatalf("outcome = %q, want stalled", got)
	}
	r.s.Follow(model.Event{ChatID: "c_test", Item: &model.Item{ID: "a1", Kind: model.AgentMessage, Text: "Still reading."}})
	r.wantHolds(1, 2)
	if got := r.runs()[0].Outcome; got != "" {
		t.Fatalf("outcome = %q after a sign of life", got)
	}
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.wantHolds(0, 2)
	if got := r.runs()[0].Outcome; got != model.OutcomeDone {
		t.Fatalf("outcome = %q at the end", got)
	}
}

func TestAStalledDreamLetsTheRestartGo(t *testing.T) {
	r := dreamy(t)
	r.until(at(3, 0))
	c := <-r.dreams.calls
	r.wantHolds(1, 1)
	r.until(at(3, 15))
	if r.s.Busy() || r.s.Running() != nil {
		t.Fatal("a stalled dream still holds the restart")
	}
	r.wantHolds(0, 1)
	c.updated()
	if !r.s.Busy() {
		t.Fatal("a dream that went on doesn't hold the restart again")
	}
	r.wantHolds(1, 2)
	r.endDream(c, "", nil)
	r.wantHolds(0, 2)
}

// A sign of life can arrive as the tick logs a stall. Whichever gets
// the lock first, the dream is active once both have finished.
func TestADreamReportsActivityAsTheSchedulerChecksForStalls(t *testing.T) {
	r := dreamy(t)
	r.until(at(3, 0))
	c := <-r.dreams.calls
	r.clock.pass(stallAfter)
	var wg sync.WaitGroup
	wg.Go(c.updated)
	r.s.stalls(r.clock.Now())
	wg.Wait()
	if !r.s.Busy() {
		t.Error("the dream is still stalled after reporting activity")
	}
	r.endDream(c, "", nil)
}

func TestASendThatFailsLetsTheComputerSleep(t *testing.T) {
	r := morning(t)
	r.chat.setResting(false, errors.New("the chat is gone"))
	r.until(at(9, 0))
	r.wantHolds(0, 1)
}

package schedule

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// errDream is a dream's failure.
var errDream = errors.New("the model is overloaded")

// dreamStarts ticks until t, failing the test unless a dream starts
// there and not before, and answers its call.
func (r *rig) dreamStarts(t time.Time) *dreamCall {
	r.t.Helper()
	r.until(t.Add(-time.Minute))
	if r.s.Busy() {
		r.t.Fatalf("dreaming before %v", t.Format("15:04"))
	}
	r.tick()
	if !r.s.Busy() {
		r.t.Fatalf("no dream at %v", t.Format("15:04"))
	}
	return <-r.dreams.calls
}

func TestAFailedDreamStartsAgainAfter15MinutesThenAnHour(t *testing.T) {
	r := dreamy(t)
	r.endDream(r.dreamStarts(at(3, 0)), "", errDream)
	r.endDream(r.dreamStarts(at(3, 15)), "", errDream)
	r.endDream(r.dreamStarts(at(4, 15)), "", errDream)
	// Then its next slot, the next day.
	next := at(3, 0).AddDate(0, 0, 1)
	r.endDream(r.dreamStarts(next), "", nil)
	if got := r.outcomes(); !slices.Equal(got, []string{"failed", "failed", "failed", "done"}) {
		t.Fatalf("outcomes = %q", got)
	}
	for i, row := range r.runs()[:3] {
		if !row.Due.Equal(at(3, 0)) {
			t.Fatalf("run %d due %v, want each try of the 03:00 slot", i, row.Due)
		}
	}
}

func TestADreamThatEndsWellClearsTheCount(t *testing.T) {
	r := dreamy(t)
	r.endDream(r.dreamStarts(at(3, 0)), "", errDream)
	r.endDream(r.dreamStarts(at(3, 15)), "Merged two notes.", nil)
	r.until(at(5, 0))
	if r.s.Busy() {
		t.Fatal("dreaming after a dream that ended well")
	}
	// The next night's failure starts again at the first wait.
	r.endDream(r.dreamStarts(at(3, 0).AddDate(0, 0, 1)), "", errDream)
	r.endDream(r.dreamStarts(at(3, 15).AddDate(0, 0, 1)), "", nil)
}

func TestAStoppedDreamIsNotStartedAgain(t *testing.T) {
	r := dreamy(t)
	r.dreamStarts(at(3, 0))
	r.s.stopDream()
	r.s.dreamers.Wait()
	r.until(at(5, 0))
	if r.s.Busy() {
		t.Fatal("dreaming after a stop")
	}
	if got := r.outcomes(); !slices.Equal(got, []string{"interrupted"}) {
		t.Fatalf("outcomes = %q", got)
	}
}

func TestDreamNowsFailureIsNotRetried(t *testing.T) {
	r := dreamy(t)
	r.tick()
	r.tick() // past the start's settle
	testcheck.NoErr(t, r.s.RunNow(t.Context(), dreamFile))
	r.endDream(<-r.dreams.calls, "", errDream)
	r.until(at(2, 59))
	if r.s.Busy() {
		t.Fatal("dreaming after Dream now failed")
	}
}

// A retry waits as a slot does, for a turn that runs to end.
func TestADreamRetryWaitsForAQuietChat(t *testing.T) {
	r := dreamy(t)
	r.endDream(r.dreamStarts(at(3, 0)), "", errDream)
	r.until(at(3, 10))
	r.working()
	r.until(at(3, 20))
	if r.s.Busy() {
		t.Fatal("dreaming while a turn runs")
	}
	r.done()
	r.tick()
	c := <-r.dreams.calls
	r.endDream(c, "", nil)
	if row := r.runs()[1]; !row.Due.Equal(at(3, 0)) || row.Outcome != model.OutcomeDone {
		t.Fatalf("run = %+v, want the 03:00 slot done", row)
	}
}

func TestADreamTurnedOffDropsItsRetry(t *testing.T) {
	r := dreamy(t)
	r.endDream(r.dreamStarts(at(3, 0)), "", errDream)
	testcheck.NoErr(t, r.s.SetOn(t.Context(), dreamFile, false))
	r.tick()
	testcheck.NoErr(t, r.s.SetOn(t.Context(), dreamFile, true))
	r.until(at(4, 0))
	if r.s.Busy() {
		t.Fatal("dreaming: a retry outlived its schedule turned off")
	}
}

// Dream now that ends well while a retry waits leaves nothing to retry.
func TestDreamNowThatEndsWellDropsAWaitingRetry(t *testing.T) {
	r := dreamy(t)
	r.endDream(r.dreamStarts(at(3, 0)), "", errDream)
	r.tick()
	testcheck.NoErr(t, r.s.RunNow(t.Context(), dreamFile))
	r.endDream(<-r.dreams.calls, "", nil)
	r.until(at(3, 30))
	if r.s.Busy() {
		t.Fatal("dreaming again after Dream now ended well")
	}
}

// The assistant turned off and on again lets a waiting retry go, as it
// lets every slot before it go.
func TestTurningTheAssistantOnAgainDropsADreamRetry(t *testing.T) {
	r := dreamy(t)
	r.endDream(r.dreamStarts(at(3, 0)), "", errDream)
	r.s.TurnedOff()
	r.clock.pass(2 * time.Minute)
	testcheck.NoErr(t, r.s.TurnedOn())
	r.until(at(3, 30))
	if r.s.Busy() {
		t.Fatal("dreaming: a retry from before Turn on")
	}
}

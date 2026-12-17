package schedule

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/api"
	"github.com/afrase/nushi/internal/features/restart"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The scheduler is the API's schedules and one of the restart's runners.
var (
	_ api.Schedules   = (*Service)(nil)
	_ restart.Runners = (*Service)(nil)
)

// listed is the schedules List gives, by file.
func (r *rig) listed() map[string]model.Schedule {
	r.t.Helper()
	list, err := r.s.List()
	testcheck.NoErr(r.t, err)
	out := map[string]model.Schedule{}
	for _, sc := range list {
		out[sc.File] = sc
	}
	return out
}

func TestListShowsEachSchedule(t *testing.T) {
	r := newRig(t, at(7, 0))
	r.home.put("morning.md", schedule("Morning prep", "daily 09:00", "Look over the day."))
	r.home.put("loose.md", schedule("Loose", "weekdays sometime 10:00-12:00", "Tidy the list."))
	r.home.put("off.md", "name: Off\nwhen: daily 09:00\non: false\n---\nNothing.\n")
	r.home.put("broken.md", "name: Broken\nwhen: daily 5am\non: true\n---\nNothing.\n")
	r.home.put(dreamFile, dreamText)
	testcheck.NoErr(t, r.s.Start())
	r.tick()
	got := r.listed()
	if len(got) != 5 {
		t.Fatalf("listed %d schedules, want 5", len(got))
	}
	m := got["morning.md"]
	if m.Name != "Morning prep" || m.When != "daily 09:00" || m.Words != "Daily at 09:00" || !m.On || m.Dream ||
		!m.Next.Equal(at(9, 0)) || !m.NextEnd.IsZero() || !m.Added.Equal(at(7, 1)) || m.Last != nil || m.Running != nil {
		t.Fatalf("morning = %+v", m)
	}
	if l := got["loose.md"]; !l.Next.Equal(at(10, 0)) || !l.NextEnd.Equal(at(12, 0)) || l.Words != "Weekdays, sometime 10:00 to 12:00" {
		t.Fatalf("loose = %+v, want its window", l)
	}
	if o := got["off.md"]; o.On || !o.Next.IsZero() {
		t.Fatalf("off = %+v, want no next run", o)
	}
	if b := got["broken.md"]; b.Name != "broken" || !strings.HasPrefix(b.Problem, "Can't read schedules/broken.md: ") || !b.Next.IsZero() {
		t.Fatalf("broken = %+v", b)
	}
	if d := got[dreamFile]; !d.Dream || !d.Next.Equal(at(3, 0).AddDate(0, 0, 1)) {
		t.Fatalf("dream = %+v", d)
	}
}

func TestListShowsTheRunGoingAndTheLastOne(t *testing.T) {
	r := morning(t)
	r.until(at(9, 0))
	m := r.listed()["morning.md"]
	if m.Running == nil || !m.Running.Due.Equal(at(9, 0)) || m.Last != nil {
		t.Fatalf("morning = %+v, want it running", m)
	}
	r.started(0)
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	m = r.listed()["morning.md"]
	if m.Running != nil || m.Last == nil || m.Last.Outcome != model.OutcomeDone || !m.Next.Equal(at(9, 0).AddDate(0, 0, 1)) {
		t.Fatalf("morning = %+v, want its last run done", m)
	}
}

func TestListCarriesTheLatestMissedRun(t *testing.T) {
	r := morning(t)
	r.until(at(8, 50))
	r.wakeAt(at(9, 30))
	m := r.listed()["morning.md"]
	if m.Last == nil || m.Last.Outcome != model.OutcomeMissed || m.Last.Note != asleep() || !m.Last.Due.Equal(at(9, 0)) {
		t.Fatalf("last = %+v, want the missed 09:00", m.Last)
	}
}

func TestTheSwitchWritesTheFileWithNoNotice(t *testing.T) {
	r := morning(t)
	r.working()
	testcheck.NoErr(t, r.s.SetOn(context.Background(), "morning.md", false))
	r.home.mu.Lock()
	text := r.home.files["morning.md"]
	r.home.mu.Unlock()
	if !strings.Contains(text, "on: false") || !strings.Contains(text, "Look over the day.") {
		t.Fatalf("file = %q", text)
	}
	if got := r.home.committed(); len(got) != 2 {
		t.Fatalf("commits = %q, want the switch committed", got)
	}
	r.done()
	if got := r.chat.noticed(); len(got) != 0 {
		t.Fatalf("notices = %q for the app's switch", got)
	}
	r.until(at(9, 1))
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts from a schedule switched off", n)
	}
	testcheck.NoErr(t, r.s.SetOn(context.Background(), "morning.md", true))
	if got := r.slots().Schedules["morning.md"].NotBefore; !got.Equal(at(9, 1)) {
		t.Fatalf("notBefore = %v: 09:00 would fire at once", got)
	}
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts: switching on fired a past slot", n)
	}
}

func TestTheSwitchSetsNotBeforeToItsOwnWrite(t *testing.T) {
	r := morning(t)
	testcheck.NoErr(t, r.s.SetOn(context.Background(), "morning.md", false))
	r.clock.pass(at(8, 59).Add(50*time.Second).Sub(r.clock.Now()) - time.Minute)
	r.tick() // the last read, at 08:59:50
	r.clock.pass(40 * time.Second)
	testcheck.NoErr(t, r.s.SetOn(context.Background(), "morning.md", true))
	if got := r.slots().Schedules["morning.md"].NotBefore; !got.Equal(at(9, 0).Add(30 * time.Second)) {
		t.Fatalf("notBefore = %v, want the switch's 09:00:30", got)
	}
	r.tick()
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts: switching on at 09:00:30 fired 09:00", n)
	}
}

func TestTheSwitchKeepsTheAgentsNoticesOfOtherFiles(t *testing.T) {
	r := morning(t)
	r.working()
	r.home.put("evening.md", schedule("Evening", "daily 18:00", "Wrap up."))
	testcheck.NoErr(t, r.s.SetOn(context.Background(), "morning.md", false))
	r.done()
	if got := r.chat.noticed(); !slices.Equal(got, []string{notice("Schedule added: Evening")}) {
		t.Fatalf("notices = %q", got)
	}
}

func TestTheSwitchRefusesWhatItCannotWrite(t *testing.T) {
	r := morning(t)
	r.home.put("broken.md", "name: Broken\nwhen: daily 5am\non: true\n---\nNothing.\n")
	ctx := context.Background()
	if err := r.s.SetOn(ctx, "gone.md", false); err == nil {
		t.Fatal("switched a schedule that isn't there")
	}
	if err := r.s.SetOn(ctx, "broken.md", false); err == nil || !strings.HasPrefix(err.Error(), "Can't read schedules/broken.md: ") {
		t.Fatalf("err = %v", err)
	}
	r.s.TurnedOff()
	if err := r.s.SetOn(ctx, "morning.md", false); err == nil {
		t.Fatal("switched with the assistant off")
	}
}

func TestRunNowThenNoCatchUp(t *testing.T) {
	r := morning(t)
	r.until(at(8, 50))
	r.wakeAt(at(9, 5)) // 09:00 claimed, the settle runs to 09:07
	testcheck.NoErr(t, r.s.RunNow(context.Background(), "morning.md"))
	sent := r.chat.sent()
	if len(sent) != 1 || !sent[0].due.Equal(at(9, 5)) {
		t.Fatalf("prompts = %+v, want one at once", sent)
	}
	r.started(0)
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	for range 10 {
		r.tick()
	}
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts: the 09:00 slot caught up after Run now", n)
	}
}

func TestRunNowAfterAMissedRun(t *testing.T) {
	r := morning(t)
	r.until(at(8, 50))
	r.wakeAt(at(9, 30))
	testcheck.NoErr(t, r.s.RunNow(context.Background(), "morning.md"))
	if n := len(r.chat.sent()); n != 1 {
		t.Fatalf("%d prompts, want 1", n)
	}
}

func TestRunNowRefusesASecondRunAndARestart(t *testing.T) {
	r := morning(t)
	ctx := context.Background()
	testcheck.NoErr(t, r.s.RunNow(ctx, "morning.md"))
	if err := r.s.RunNow(ctx, "morning.md"); err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("err = %v, want still running", err)
	}
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	r.chat.setResting(true, nil)
	if err := r.s.RunNow(ctx, "morning.md"); err == nil {
		t.Fatal("ran while the daemon restarts")
	}
	if err := r.s.RunNow(ctx, "gone.md"); err == nil {
		t.Fatal("ran a schedule that isn't there")
	}
}

func TestRunNowOnTheDreamIsDreamNow(t *testing.T) {
	r := dreamy(t)
	testcheck.NoErr(t, r.s.RunNow(context.Background(), dreamFile))
	c := <-r.dreams.calls
	if !c.today {
		t.Fatal("Dream now didn't take today")
	}
	if err := r.s.RunNow(context.Background(), dreamFile); err == nil {
		t.Fatal("a second dream started")
	}
	r.endDream(c, "", nil)
	r.until(at(3, 0))
	r.tick()
	if got := r.outcomes(); len(got) != 2 {
		t.Fatalf("outcomes = %q, want Dream now's and the 03:00 dream's", got)
	}
	r.endDream(<-r.dreams.calls, "", nil)
}

func TestDreamNowWithNothingToDream(t *testing.T) {
	r := dreamy(t)
	r.dreams.set(false)
	testcheck.NoErr(t, r.s.RunNow(context.Background(), dreamFile))
	if got := r.outcomes(); !slices.Equal(got, []string{"nothing"}) {
		t.Fatalf("outcomes = %q", got)
	}
	r.dreams.mu.Lock()
	asked := slices.Clone(r.dreams.asked)
	r.dreams.mu.Unlock()
	if !slices.Equal(asked, []bool{true}) {
		t.Fatalf("Dreamable asked %v, want today", asked)
	}
}

func TestRunNowWhileOffIsRefused(t *testing.T) {
	r := morning(t)
	r.s.TurnedOff()
	if err := r.s.RunNow(context.Background(), "morning.md"); err == nil {
		t.Fatal("ran with the assistant off")
	}
}

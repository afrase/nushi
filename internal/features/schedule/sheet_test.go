package schedule

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/api"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The scheduler is the API's schedule sheet.
var _ api.ScheduleSheet = (*Service)(nil)

// stopCall is one StopRun call.
type stopCall struct {
	chatID, name string
	due          time.Time
}

// fakeStopper records StopRun's calls and answers refuse. It fails the
// test when called with the scheduler's lock held.
type fakeStopper struct {
	t      *testing.T
	s      *Service
	mu     sync.Mutex
	calls  []stopCall
	refuse error
}

func (f *fakeStopper) StopRun(_ context.Context, chatID, name string, due time.Time) error {
	if !f.s.mu.TryLock() {
		f.t.Error("StopRun called under the scheduler's lock")
	} else {
		f.s.mu.Unlock()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, stopCall{chatID: chatID, name: name, due: due})
	return f.refuse
}

func (f *fakeStopper) called() []stopCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// stopper gives the rig's scheduler a fake Stopper.
func (r *rig) stopper() *fakeStopper {
	f := &fakeStopper{t: r.t, s: r.s}
	r.s.UseStopper(f)
	return f
}

// file is schedules/<name>'s text in the fake home.
func (r *rig) file(name string) (string, bool) {
	r.home.mu.Lock()
	defer r.home.mu.Unlock()
	text, ok := r.home.files[name]
	return text, ok
}

// morningEdit is the sheet's edit of morning.md, as it reads at first.
func morningEdit() model.ScheduleEdit {
	return model.ScheduleEdit{File: "morning.md", Name: "Morning prep", When: "daily 09:00", Task: "Look over the day.", On: true}
}

func TestSaveWritesTheSheet(t *testing.T) {
	r := morning(t)
	r.working()
	e := morningEdit()
	e.When, e.Task, e.Late = "weekdays 08:30", "Check the calendar for Mika's review.", true
	sc, err := r.s.Save(context.Background(), e, false)
	testcheck.NoErr(t, err)
	want := "name: Morning prep\nwhen: weekdays 08:30\non: true\nlate: run\n---\nCheck the calendar for Mika's review.\n"
	if got, _ := r.file("morning.md"); got != want {
		t.Fatalf("file = %q, want %q", got, want)
	}
	if sc.When != "weekdays 08:30" || sc.Words != "Weekdays at 08:30" || !sc.Late || !sc.On || sc.Problem != "" || !sc.Next.Equal(at(8, 30)) {
		t.Fatalf("row = %+v", sc)
	}
	if got := r.home.committed(); !slices.Equal(got, []string{"Schedules changed", "Schedules changed"}) {
		t.Fatalf("commits = %q, want the save committed", got)
	}
	if got := r.slots().Schedules["morning.md"].NotBefore; !got.Equal(r.clock.Now()) {
		t.Fatalf("notBefore = %v, want now: a new when sets it", got)
	}
	r.done()
	if got := r.chat.noticed(); len(got) != 0 {
		t.Fatalf("notices = %q for the sheet's save", got)
	}
}

func TestSaveOfTheTaskKeepsTheSlotDue(t *testing.T) {
	r := morning(t)
	before := r.slots().Schedules["morning.md"].NotBefore
	r.clock.pass(time.Hour)
	e := morningEdit()
	e.Task = "Look over the day, and Ben's notes."
	_, err := r.s.Save(context.Background(), e, false)
	testcheck.NoErr(t, err)
	if got := r.slots().Schedules["morning.md"].NotBefore; !got.Equal(before) {
		t.Fatalf("notBefore = %v, want %v: a task edit keeps the slot", got, before)
	}
}

func TestSaveKeepsTheFileWhenTheNameChanges(t *testing.T) {
	r := morning(t)
	e := morningEdit()
	e.Name = "Day prep"
	sc, err := r.s.Save(context.Background(), e, false)
	testcheck.NoErr(t, err)
	if sc.File != "morning.md" || sc.Name != "Day prep" {
		t.Fatalf("row = %+v", sc)
	}
	if got, _ := r.file("morning.md"); !strings.HasPrefix(got, "name: Day prep\n") {
		t.Fatalf("file = %q", got)
	}
	if n := len(r.listed()); n != 1 {
		t.Fatalf("%d schedules after a rename, want 1", n)
	}
}

func TestSaveRefusesWhatWouldNotRead(t *testing.T) {
	r := morning(t)
	ctx := context.Background()
	before, _ := r.file("morning.md")
	commits := len(r.home.committed())
	e := morningEdit()
	e.When = "daily 5am"
	_, err := r.s.Save(ctx, e, false)
	if err == nil || !strings.Contains(err.Error(), "5am") {
		t.Fatalf("err = %v, want the when's parse words", err)
	}
	e = morningEdit()
	e.Name = " \n"
	if _, err := r.s.Save(ctx, e, false); err == nil || err.Error() != "The name is empty." {
		t.Fatalf("err = %v, want the name refused", err)
	}
	e = morningEdit()
	e.File = "gone.md"
	if _, err := r.s.Save(ctx, e, false); !errors.Is(err, errNoSchedule) {
		t.Fatalf("err = %v: the sheet made a file", err)
	}
	if got, _ := r.file("gone.md"); got != "" {
		t.Fatalf("gone.md = %q", got)
	}
	if got, _ := r.file("morning.md"); got != before {
		t.Fatalf("file = %q, want it untouched", got)
	}
	if n := len(r.home.committed()); n != commits {
		t.Fatalf("%d commits, want %d", n, commits)
	}
}

func TestSaveMakesANameOfOneLine(t *testing.T) {
	r := morning(t)
	e := morningEdit()
	e.Name = "Morning\nwhen: daily 01:00"
	sc, err := r.s.Save(context.Background(), e, false)
	testcheck.NoErr(t, err)
	if sc.Name != "Morning when: daily 01:00" || sc.When != "daily 09:00" {
		t.Fatalf("row = %+v: the name added a header line", sc)
	}
}

func TestSaveMendsAFileThatDoesNotRead(t *testing.T) {
	r := morning(t)
	r.home.put("morning.md", "name: Morning prep\nwhen: daily 5am\non: true\n---\nLook over the day.\n")
	r.tick()
	sc, err := r.s.Save(context.Background(), morningEdit(), false)
	testcheck.NoErr(t, err)
	if sc.Problem != "" || sc.Words != "Daily at 09:00" {
		t.Fatalf("row = %+v, want it mended", sc)
	}
}

func TestCheckOnlyWritesNothing(t *testing.T) {
	r := morning(t)
	before, _ := r.file("morning.md")
	commits := len(r.home.committed())
	e := morningEdit()
	e.When = "weekdays sometime 08:00-10:00"
	sc, err := r.s.Save(context.Background(), e, true)
	testcheck.NoErr(t, err)
	if sc.Words != "Weekdays, sometime 08:00 to 10:00" || sc.Problem != "" {
		t.Fatalf("row = %+v", sc)
	}
	e.When = "daily 5am"
	sc, err = r.s.Save(context.Background(), e, true)
	testcheck.NoErr(t, err)
	if sc.Words != "" || !strings.Contains(sc.Problem, "5am") || strings.HasPrefix(sc.Problem, "Can't read") {
		t.Fatalf("row = %+v, want the when's own words", sc)
	}
	if got, _ := r.file("morning.md"); got != before {
		t.Fatalf("file = %q, want it untouched", got)
	}
	if n := len(r.home.committed()); n != commits {
		t.Fatalf("%d commits, want %d", n, commits)
	}
}

// The sheet sends the name it shows, dreamName; the file keeps its own
// line, here an older home's "Dream".
func TestSaveOfTheDreamKeepsNoLateLine(t *testing.T) {
	r := dreamy(t)
	e := model.ScheduleEdit{File: dreamFile, Name: dreamName, When: "daily 04:00", Task: "Keep notes about Dana short.", On: true, Late: true}
	sc, err := r.s.Save(context.Background(), e, false)
	testcheck.NoErr(t, err)
	want := "name: Dream\nwhen: daily 04:00\non: true\n---\nKeep notes about Dana short.\n"
	if got, _ := r.file(dreamFile); got != want {
		t.Fatalf("file = %q, want %q", got, want)
	}
	if !sc.Dream || sc.Late || sc.Name != "Memory consolidation" {
		t.Fatalf("row = %+v", sc)
	}
}

func TestDeleteRemovesAndCommits(t *testing.T) {
	r := morning(t)
	r.working()
	r.home.put("evening.md", schedule("Evening", "daily 18:00", "Wrap up."))
	commits := len(r.home.committed())
	testcheck.NoErr(t, r.s.Delete(context.Background(), "morning.md"))
	if _, ok := r.file("morning.md"); ok {
		t.Fatal("morning.md is still there")
	}
	if got := r.home.committed(); len(got) != commits+1 || got[len(got)-1] != "Schedules changed" {
		t.Fatalf("commits = %q, want the removal committed", got)
	}
	if _, ok := r.listed()["morning.md"]; ok {
		t.Fatal("morning.md still listed")
	}
	r.done()
	if got := r.chat.noticed(); !slices.Equal(got, []string{notice("Schedule added: Evening")}) {
		t.Fatalf("notices = %q, want only the agent's", got)
	}
	r.until(at(9, 1))
	if n := len(r.chat.sent()); n != 0 {
		t.Fatalf("%d prompts from a deleted schedule", n)
	}
	if err := r.s.Delete(context.Background(), "morning.md"); !errors.Is(err, errNoSchedule) {
		t.Fatalf("err = %v deleting it twice", err)
	}
}

func TestTheDreamCannotBeDeleted(t *testing.T) {
	r := dreamy(t)
	err := r.s.Delete(context.Background(), dreamFile)
	if err == nil || err.Error() != "Memory consolidation can't be deleted. Turn it off instead." {
		t.Fatalf("err = %v", err)
	}
	if _, ok := r.file(dreamFile); !ok {
		t.Fatal("dream.md is gone")
	}
}

func TestStopTheDream(t *testing.T) {
	r := dreamy(t)
	r.until(at(3, 0))
	<-r.dreams.calls
	testcheck.NoErr(t, r.s.Stop(context.Background(), dreamFile))
	r.s.dreamers.Wait()
	rows := r.runs()
	if len(rows) != 1 || rows[0].Outcome != model.OutcomeInterrupted || rows[0].Note != "the consolidation was stopped" {
		t.Fatalf("runs = %+v", rows)
	}
	if err := r.s.Stop(context.Background(), dreamFile); err == nil || err.Error() != "the consolidation isn't running" {
		t.Fatalf("err = %v stopping no dream", err)
	}
}

func TestStopAStartedRun(t *testing.T) {
	r := morning(t)
	st := r.stopper()
	r.until(at(9, 0))
	r.started(0)
	testcheck.NoErr(t, r.s.Stop(context.Background(), "morning.md"))
	if got := st.called(); !slices.Equal(got, []stopCall{{chatID: "c_test", name: "Morning prep", due: at(9, 0)}}) {
		t.Fatalf("StopRun calls = %+v", got)
	}
}

func TestStopAQueuedRunSaysWhenItStarts(t *testing.T) {
	r := morning(t)
	st := r.stopper()
	r.until(at(9, 0))
	err := r.s.Stop(context.Background(), "morning.md")
	if err == nil || err.Error() != "It starts after the current turn." {
		t.Fatalf("err = %v", err)
	}
	if n := len(st.called()); n != 0 {
		t.Fatalf("%d StopRun calls for a queued run", n)
	}
}

func TestStopARunThatJustEnded(t *testing.T) {
	r := morning(t)
	st := r.stopper()
	st.refuse = errors.New("that run has ended")
	r.until(at(9, 0))
	r.started(0)
	if err := r.s.Stop(context.Background(), "morning.md"); err == nil || err.Error() != "that run has ended" {
		t.Fatalf("err = %v, want the chat's refusal", err)
	}
	if n := len(st.called()); n != 1 {
		t.Fatalf("%d StopRun calls, want the one the chat refused", n)
	}
	r.end(0, model.ScheduledEnd{End: model.TurnDone})
	if err := r.s.Stop(context.Background(), "morning.md"); err == nil || err.Error() != "Morning prep isn't running" {
		t.Fatalf("err = %v", err)
	}
	if n := len(st.called()); n != 1 {
		t.Fatalf("%d StopRun calls: a run that ended stopped a turn", n)
	}
}

func TestTheSheetIsRefusedWhileOff(t *testing.T) {
	r := morning(t)
	st := r.stopper()
	r.s.TurnedOff()
	ctx := context.Background()
	if _, err := r.s.Save(ctx, morningEdit(), false); !errors.Is(err, errOff) {
		t.Fatalf("Save err = %v", err)
	}
	if err := r.s.Delete(ctx, "morning.md"); !errors.Is(err, errOff) {
		t.Fatalf("Delete err = %v", err)
	}
	if err := r.s.Stop(ctx, "morning.md"); !errors.Is(err, errOff) {
		t.Fatalf("Stop err = %v", err)
	}
	if _, ok := r.file("morning.md"); !ok || len(st.called()) != 0 {
		t.Fatal("the sheet acted while off")
	}
}

// While the dream runs the sheet writes nothing: a save, a row's switch
// and a delete are refused, so none lands in the dream's commits for
// Undo last dream to take back. Once it ends they work again.
func TestTheSheetIsRefusedWhileTheDreamRuns(t *testing.T) {
	r := dreamy(t)
	evening := schedule("Evening", "daily 18:00", "Wrap up.")
	r.home.put("evening.md", evening)
	r.tick()
	r.until(at(3, 0))
	c := <-r.dreams.calls
	ctx := context.Background()
	e := model.ScheduleEdit{File: "evening.md", Name: "Evening", When: "daily 19:00", Task: "Wrap up.", On: true}
	if _, err := r.s.Save(ctx, e, false); !errors.Is(err, errDreaming) {
		t.Errorf("Save err = %v", err)
	}
	if sc, err := r.s.Save(ctx, e, true); err != nil || sc.Words != "Daily at 19:00" {
		t.Errorf("a check of the when: %+v, %v", sc, err)
	}
	if err := r.s.SetOn(ctx, "evening.md", false); !errors.Is(err, errDreaming) {
		t.Errorf("SetOn err = %v", err)
	}
	if err := r.s.SetOn(ctx, dreamFile, false); !errors.Is(err, errDreaming) {
		t.Errorf("SetOn of the dream err = %v", err)
	}
	if err := r.s.Delete(ctx, "evening.md"); !errors.Is(err, errDreaming) {
		t.Errorf("Delete err = %v", err)
	}
	if got, ok := r.file("evening.md"); !ok || got != evening {
		t.Errorf("evening.md = %q, %v", got, ok)
	}
	if got, _ := r.file(dreamFile); got != dreamText {
		t.Errorf("dream.md = %q", got)
	}
	r.endDream(c, "Tidied.", nil)
	testcheck.NoErr(t, r.s.SetOn(ctx, "evening.md", false))
	if got, _ := r.file("evening.md"); strings.Contains(got, "on: true") {
		t.Errorf("evening.md after the dream = %q", got)
	}
}

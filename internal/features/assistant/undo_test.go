package assistant

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// undoRig is a rig on a real store whose dream's turns run step, which
// each test sets before its dream.
type undoRig struct {
	*rig
	step func()
}

func newUndoRig(t *testing.T) *undoRig {
	t.Helper()
	u := &undoRig{}
	u.rig = storeRig(t, func(context.Context, string) (string, error) {
		u.step()
		return "Done.", nil
	})
	putHome(t, u.rig, memoryFile, memoryBefore)
	return u
}

// dream runs a dream whose turns run step, with the roll it marks taken
// as done, and answers its run.
func (u *undoRig) dream(t *testing.T, step func()) string {
	t.Helper()
	u.step = step
	if _, err := u.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	u.s.Rolled("chat-a1", nil)
	recs := readDreamsOf(t, u.rig)
	return runOf(recs[len(recs)-1])
}

// talk appends text to the day file of date, as Nushi does.
func (u *undoRig) talk(t *testing.T, date, text string) {
	t.Helper()
	name := "chat/" + date + ".md"
	was, err := os.ReadFile(filepath.Join(u.dir, homeDir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	putHome(t, u.rig, name, string(was)+text)
}

// undo undoes run, failing the test on an error.
func (u *undoRig) undo(t *testing.T, run string) model.Dream {
	t.Helper()
	d, err := u.s.Undo(t.Context(), run)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// next is the run Dreams names next.
func (u *undoRig) next(t *testing.T) string {
	t.Helper()
	d, err := u.s.Dreams(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return d.Next
}

// keptIn is the folder in the home a run of 2026-12-14 keeps its files
// aside in.
func keptIn(run string) string { return "restored/2026-12-14-" + run[len(run)-8:] }

// schedulesChanged counts the SchedulesChanged events published.
func (u *undoRig) schedulesChanged() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	n := 0
	for _, e := range u.events {
		if e.SchedulesChanged {
			n++
		}
	}
	return n
}

// A clean Undo puts back each file the run changed (a file it added is
// removed), commits, moves the offsets back, marks a roll and publishes
// the change; chat/ stays as the run left it, the dream's edit and the
// turn Nushi appended while it ran included.
func TestUndoStepsBackADream(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nCall the mill.\n\n")
	run := u.dream(t, func() {
		putHome(t, u.rig, memoryFile, "# Memory\n\n- Mika likes rye bread.\n- Ben calls on Fridays.\n")
		putHome(t, u.rig, "memory/mill.md", "# The mill\n\n- Cai owns it.\n")
		putHome(t, u.rig, "chat/2026-12-13.md", "## 10:30 User\nCalled the mill.\n\n")
		u.talk(t, "2026-12-13", "## 23:59 User\nLate.\n\n")
	})
	chatAfter := read(t, u.rig, "chat/2026-12-13.md")
	events := u.schedulesChanged()
	d := u.undo(t, run)
	if got := read(t, u.rig, memoryFile); got != memoryBefore {
		t.Errorf("MEMORY.md after the undo:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(u.dir, homeDir, "memory", "mill.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file the dream added is still there: %v", err)
	}
	if len(d.Kept) != 0 {
		t.Errorf("kept %v", d.Kept)
	}
	if got := read(t, u.rig, "chat/2026-12-13.md"); got != chatAfter {
		t.Errorf("chat/ changed by the undo:\n%s", got)
	}
	rec := readDreamsOf(t, u.rig)[0]
	head, _, err := storeOf(t, u.rig).Head(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !rec.Undone.Equal(u.clock.now()) || rec.UndoCommit == "" || rec.UndoCommit != head || !d.Undone.Equal(rec.Undone) || d.Run != run {
		t.Errorf("record %+v, answer %+v, head %s", rec, d, head)
	}
	st := u.s.current()
	if _, ok := st.Dreamed["chat/2026-12-13.md"]; ok || st.RollPending != rollUndo {
		t.Errorf("dreamed %v, roll %q", st.Dreamed, st.RollPending)
	}
	if u.schedulesChanged() != events+1 || u.next(t) != "" {
		t.Errorf("events %d (were %d), next %q", u.schedulesChanged(), events, u.next(t))
	}
}

// A run of two turns is undone at once, both turns' offsets back to
// where the run found them; the next press undoes the run before, and
// then none is left.
func TestUndoStepsBackRunByRun(t *testing.T) {
	u := newUndoRig(t)
	days := []string{"2026-12-10", "2026-12-11", "2026-12-12", "2026-12-13"}
	for _, day := range days {
		u.talk(t, day, "## 09:00 User\nHello.\n\n")
	}
	memoryFirst := memoryBefore + "- Dana bakes on Sundays.\n"
	first := u.dream(t, func() { putHome(t, u.rig, memoryFile, memoryFirst) })
	took := u.s.current().Dreamed
	for _, day := range days {
		u.talk(t, day, "## 10:00 User\nAgain.\n\n")
	}
	turn := 0
	second := u.dream(t, func() {
		turn++
		putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+"- Atlas ships in May.\n")
	})
	if turn != 2 || second == first || u.next(t) != second {
		t.Fatalf("%d turns, runs %q and %q, next %q", turn, first, second, u.next(t))
	}

	u.undo(t, second)
	if got := read(t, u.rig, memoryFile); got != memoryFirst {
		t.Errorf("MEMORY.md after the first press:\n%s", got)
	}
	if got := u.s.current().Dreamed; len(got) != len(took) || got["chat/2026-12-10.md"] != took["chat/2026-12-10.md"] || got["chat/2026-12-13.md"] != took["chat/2026-12-13.md"] {
		t.Errorf("offsets %v, want %v", got, took)
	}
	for _, rec := range readDreamsOf(t, u.rig) {
		if (rec.Run == second) == rec.Undone.IsZero() {
			t.Errorf("a turn's record after the first press: %+v", rec)
		}
	}
	if u.next(t) != first {
		t.Fatalf("next %q, want the run before, %q", u.next(t), first)
	}

	u.undo(t, first)
	if got := read(t, u.rig, memoryFile); got != memoryBefore || len(u.s.current().Dreamed) != 0 || u.next(t) != "" {
		t.Errorf("after the second press: MEMORY.md\n%s\noffsets %v, next %q", got, u.s.current().Dreamed, u.next(t))
	}
}

// A line the chat added since the dream stays through the Undo's merge.
func TestUndoMergesAroundALaterLine(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() {
		putHome(t, u.rig, memoryFile, "# Memory\n\n- Mika likes rye bread.\n- Ben calls on Fridays.\n")
	})
	putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+"- Dana visits in May.\n")
	u.undo(t, run)
	if got, want := read(t, u.rig, memoryFile), memoryBefore+"- Dana visits in May.\n"; got != want {
		t.Errorf("MEMORY.md\n%s\nwant\n%s", got, want)
	}
}

// An Undo that clashes changes nothing in place: the files from before
// the run go to its folder in restored/, the run names that folder, its
// offsets and the roll stay, and it is still the next to undo; a second
// press writes the same files again.
func TestUndoClashKeepsFilesAside(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() {
		putHome(t, u.rig, memoryFile, "# Memory\n\n- Mika likes rye bread.\n- Ben calls on Fridays.\n")
		putHome(t, u.rig, "memory/mill.md", "# The mill\n")
	})
	edited := "# Memory\n\n- Mika likes rye bread, not white.\n- Ben calls on Fridays.\n"
	putHome(t, u.rig, memoryFile, edited)
	took := u.s.current().Dreamed
	for press := range 2 {
		d := u.undo(t, run)
		if d.Restored != keptIn(run) || !d.Undone.IsZero() {
			t.Errorf("press %d: answer %+v", press, d)
		}
		if got := read(t, u.rig, memoryFile); got != edited {
			t.Errorf("press %d: MEMORY.md changed:\n%s", press, got)
		}
		if got := read(t, u.rig, keptIn(run)+"/MEMORY.md"); got != memoryBefore {
			t.Errorf("press %d: restored MEMORY.md:\n%s", press, got)
		}
		if _, err := os.Stat(filepath.Join(u.dir, homeDir, keptIn(run), "memory")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("press %d: a file the run added was kept aside: %v", press, err)
		}
		if read(t, u.rig, "memory/mill.md") != "# The mill\n" {
			t.Errorf("press %d: memory/mill.md changed", press)
		}
	}
	st := u.s.current()
	if st.Dreamed["chat/2026-12-13.md"] != took["chat/2026-12-13.md"] || st.RollPending != "" || u.next(t) != run {
		t.Errorf("offsets %v (were %v), roll %q, next %q", st.Dreamed, took, st.RollPending, u.next(t))
	}
	if recs := readDreamsOf(t, u.rig); recs[0].Restored != keptIn(run) || !recs[0].Undone.IsZero() {
		t.Errorf("record %+v", recs[0])
	}
}

// editingStore is the store, but its merge runs edit once it merged:
// a file written between an Undo's plan and its writes.
type editingStore struct {
	History
	edit func()
}

func (e editingStore) MergeFile(ctx context.Context, ours, base, theirs []byte) ([]byte, bool, error) {
	merged, clean, err := e.History.MergeFile(ctx, ours, base, theirs)
	e.edit()
	return merged, clean, err
}

// A file that changes between the Undo's plan and its write makes it a
// clash, and a file it wrote already is put back as it was.
func TestUndoFileChangedBeforeTheWrite(t *testing.T) {
	u := newUndoRig(t)
	putHome(t, u.rig, todoFile, "# To do\n\n- Call Ben.\n- Book the mill.\n\n## Done\n")
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() {
		putHome(t, u.rig, memoryFile, memoryBefore+"- Mika likes rye bread.\n")
		putHome(t, u.rig, todoFile, "# To do\n\n- Call Ben today.\n- Book the mill.\n\n## Done\n")
	})
	memoryAfter := read(t, u.rig, memoryFile)
	todoNow := read(t, u.rig, todoFile) + "- Ask Cai about flour.\n" // a merge, so the plan merges
	putHome(t, u.rig, todoFile, todoNow)
	todoLater := "# To do\n\n- Ask Cai about flour.\n"
	h := storeOf(t, u.rig)
	u.s.homeMu.Lock()
	u.s.history = editingStore{History: h, edit: func() { putHome(t, u.rig, todoFile, todoLater) }}
	u.s.homeMu.Unlock()
	d := u.undo(t, run)
	if d.Restored == "" || !d.Undone.IsZero() {
		t.Errorf("answer %+v", d)
	}
	if got := read(t, u.rig, todoFile); got != todoLater {
		t.Errorf("TODO.md:\n%s", got)
	}
	if got := read(t, u.rig, memoryFile); got != memoryAfter {
		t.Errorf("MEMORY.md wasn't put back as the undo found it:\n%s", got)
	}
}

// An Undo pressed while a turn runs waits for its end, then goes on.
func TestUndoWaitsForTheTurn(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() { putHome(t, u.rig, memoryFile, memoryBefore+"- Mika likes rye bread.\n") })
	waiting := make(chan struct{})
	u.s.undo.waits = func() { close(waiting) }
	u.status(model.Status{Busy: true})
	done := make(chan error, 1)
	go func() {
		_, err := u.s.Undo(context.Background(), run)
		done <- err
	}()
	<-waiting
	if got := read(t, u.rig, memoryFile); got == memoryBefore {
		t.Fatal("the undo wrote while a turn ran")
	}
	u.status(model.Status{})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := read(t, u.rig, memoryFile); got != memoryBefore {
		t.Errorf("MEMORY.md:\n%s", got)
	}
}

// Undo refuses a run that isn't the newest still in place, one undone
// already, and any press while a dream runs; the wait for a turn ends
// with its caller.
func TestUndoRefusals(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	first := u.dream(t, func() { putHome(t, u.rig, memoryFile, memoryBefore+"- Mika likes rye bread.\n") })
	u.talk(t, "2026-12-13", "## 11:00 User\nAnd Ben?\n\n")
	var during error
	second := u.dream(t, func() {
		_, during = u.s.Undo(t.Context(), first)
		putHome(t, u.rig, memoryFile, read(t, u.rig, memoryFile)+"- Ben calls on Mondays now.\n")
	})
	if !errors.Is(during, errDreamRuns) {
		t.Errorf("an undo during the dream: %v", during)
	}
	if _, err := u.s.Undo(t.Context(), first); !errors.Is(err, errNotNewest) {
		t.Errorf("an older run: %v", err)
	}
	u.undo(t, second)
	if _, err := u.s.Undo(t.Context(), second); !errors.Is(err, errNotNewest) {
		t.Errorf("a run undone already: %v", err)
	}
	u.status(model.Status{Busy: true})
	ctx, cancel := context.WithCancel(t.Context())
	u.s.undo.waits = cancel
	if _, err := u.s.Undo(ctx, first); !errors.Is(err, context.Canceled) {
		t.Errorf("an undo whose caller gave up: %v", err)
	}
	if got := read(t, u.rig, memoryFile); got != memoryBefore+"- Mika likes rye bread.\n" {
		t.Errorf("MEMORY.md:\n%s", got)
	}
}

// A file the run added and that was edited since has no earlier version
// to put back: it stays as it is, edits and all, and is no clash; the
// rest of the run is undone, and the answer names the file kept.
func TestUndoKeepsAnAddedFileEditedSince(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() {
		putHome(t, u.rig, memoryFile, memoryBefore+"- Mika likes rye bread.\n")
		putHome(t, u.rig, "memory/people.md", "# People\n\n- Mika bakes.\n")
	})
	edited := "# People\n\n- Mika bakes.\n- Ben joined the mill.\n"
	putHome(t, u.rig, "memory/people.md", edited)
	d := u.undo(t, run)
	if d.Restored != "" || d.Undone.IsZero() || !slices.Equal(d.Kept, []string{"memory/people.md"}) {
		t.Errorf("answer %+v", d)
	}
	if got := read(t, u.rig, memoryFile); got != memoryBefore {
		t.Errorf("MEMORY.md:\n%s", got)
	}
	if got := read(t, u.rig, "memory/people.md"); got != edited {
		t.Errorf("memory/people.md:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(u.dir, homeDir, restoredDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("restored/ was made: %v", err)
	}
}

// A clash with no file from before the run to keep aside (a file the
// run added, changed between the plan and the write) names no folder:
// the press fails and the run stays as it was.
func TestUndoClashWithNothingToKeepAside(t *testing.T) {
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nRye, please.\n\n")
	run := u.dream(t, func() { putHome(t, u.rig, "memory/mill.md", "# The mill\n") })
	recs := readDreamsOf(t, u.rig)
	h := storeOf(t, u.rig)
	u.s.homeMu.Lock()
	_, err := u.s.keepAsideLocked(t.Context(), h, run, recs, []*fileUndo{{path: "memory/mill.md", clash: true}})
	u.s.homeMu.Unlock()
	if !errors.Is(err, errUndoRace) {
		t.Errorf("keepAside: %v", err)
	}
	if rec := readDreamsOf(t, u.rig)[0]; rec.Restored != "" {
		t.Errorf("record %+v", rec)
	}
}

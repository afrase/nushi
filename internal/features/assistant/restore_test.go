package assistant

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// The dream's file comes back as the newest version in the history that
// reads; a good file is refused.
func TestRestoreDreamFile(t *testing.T) {
	u := newUndoRig(t)
	name := "schedules/dream.md"
	good := "name: Dream\nwhen: daily 04:00\non: true\n---\nKeep Ben's notes apart.\n"
	putHome(t, u.rig, name, good)
	if err := u.s.Changed(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := u.s.Restore(t.Context(), model.RestoreDream, ""); !errors.Is(err, errReadsFine) {
		t.Errorf("a file that reads: %v", err)
	}
	putHome(t, u.rig, name, "name: Dream\nwhen: at some point\n---\n")
	if err := u.s.Changed(t.Context()); err != nil { // the broken file is in the history too
		t.Fatal(err)
	}
	if err := u.s.Restore(t.Context(), model.RestoreDream, ""); err != nil {
		t.Fatal(err)
	}
	if got := read(t, u.rig, name); got != good {
		t.Errorf("dream.md:\n%s", got)
	}
	removeHome(t, u.rig, name)
	if err := u.s.Restore(t.Context(), model.RestoreDream, ""); err != nil {
		t.Fatal(err)
	}
	if got := read(t, u.rig, name); got != good {
		t.Errorf("a missing dream.md came back as:\n%s", got)
	}
}

// With no version in the history that reads, the default dream file is
// written and committed.
func TestRestoreDreamFileDefault(t *testing.T) {
	r, _, g := dreamRig(t, nil) // its store keeps no versions
	putHome(t, r, "schedules/dream.md", "when: never\n")
	if err := r.s.Restore(t.Context(), model.RestoreDream, ""); err != nil {
		t.Fatal(err)
	}
	if got := read(t, r, "schedules/dream.md"); got != defaultDream {
		t.Errorf("dream.md:\n%s", got)
	}
	if msgs := g.messages(); msgs[len(msgs)-1] != "Restore schedules/dream.md" {
		t.Errorf("commits %v", msgs)
	}
}

// The day before the tests' chat/ dreams, and the turns Nushi appends
// while the dream runs and after it.
const (
	dayBefore = "## 10:30 User\nCall the mill.\n\n## 10:31 Assistant\nSure.\n\n"
	dayDuring = "## 23:59 User\nLate.\n\n"
	dayAfter  = "## 23:59 Assistant\nNoted.\n\n"
)

// chatDream is a rig whose one dream edits chat/2026-12-13.md with edit
// while Nushi appends a turn, and one more turn after it; it answers the
// run.
func chatDream(t *testing.T, edit func(string) string) (*undoRig, string) {
	t.Helper()
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", dayBefore)
	run := u.dream(t, func() {
		putHome(t, u.rig, "chat/2026-12-13.md", edit(read(t, u.rig, "chat/2026-12-13.md")))
		u.talk(t, "2026-12-13", dayDuring)
	})
	u.talk(t, "2026-12-13", dayAfter)
	return u, run
}

// Restore puts back the dream's edit of a day file and keeps the turns
// Nushi appended while it ran and after.
func TestRestoreChat(t *testing.T) {
	u, run := chatDream(t, func(s string) string { return strings.Replace(s, "Call the mill.", "Called the mill.", 1) })
	if err := u.s.Restore(t.Context(), model.RestoreChat, run); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, u.rig, "chat/2026-12-13.md"), dayBefore+dayDuring+dayAfter; got != want {
		t.Errorf("chat/2026-12-13.md\n%s\nwant\n%s", got, want)
	}
}

// Once restored, the run no longer says it changed chat/, and a second
// Restore is refused without keeping anything aside.
func TestRestoreChatOnce(t *testing.T) {
	u, run := chatDream(t, func(s string) string { return strings.Replace(s, "Call the mill.", "Called the mill.", 1) })
	dreams, err := u.s.Dreams(t.Context())
	if err != nil || len(dreams.List) != 1 || !dreams.List[0].ChatChanged {
		t.Fatalf("before the restore: %+v, %v", dreams, err)
	}
	if err := u.s.Restore(t.Context(), model.RestoreChat, run); err != nil {
		t.Fatal(err)
	}
	if dreams, err = u.s.Dreams(t.Context()); err != nil || dreams.List[0].ChatChanged {
		t.Errorf("after the restore: %+v, %v", dreams.List, err)
	}
	if err := u.s.Restore(t.Context(), model.RestoreChat, run); !errors.Is(err, errChatBack) {
		t.Errorf("the second restore: %v", err)
	}
	if got, want := read(t, u.rig, "chat/2026-12-13.md"), dayBefore+dayDuring+dayAfter; got != want {
		t.Errorf("chat/2026-12-13.md\n%s\nwant\n%s", got, want)
	}
	if _, err := os.Stat(filepath.Join(u.dir, homeDir, restoredDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("restored/ was made: %v", err)
	}
}

// An edit the diff can't tell apart from the turn Nushi appended while
// the dream ran leaves the day file as it is: its text from before the
// dream goes to restored/, and the error says where.
func TestRestoreChatKeepsAClashAside(t *testing.T) {
	u, run := chatDream(t, func(s string) string { return strings.Replace(s, "Sure.", "Sure, done.", 1) })
	now := read(t, u.rig, "chat/2026-12-13.md")
	err := u.s.Restore(t.Context(), model.RestoreChat, run)
	if err == nil || !strings.Contains(err.Error(), keptIn(run)+"/chat/2026-12-13.md") {
		t.Fatalf("error %v", err)
	}
	if got := read(t, u.rig, "chat/2026-12-13.md"); got != now {
		t.Errorf("the day file changed:\n%s", got)
	}
	if got := read(t, u.rig, keptIn(run)+"/chat/2026-12-13.md"); !strings.HasPrefix(got, dayBefore) {
		t.Errorf("kept aside:\n%s", got)
	}
}

// Two runs of one date keep their files aside in folders of their own:
// the second run's Restore doesn't write over the first's copy.
func TestRestoreChatKeepsRunsApart(t *testing.T) {
	u, first := chatDream(t, func(s string) string { return strings.Replace(s, "Sure.", "Sure, done.", 1) })
	second := u.dream(t, func() {
		putHome(t, u.rig, "chat/2026-12-13.md", strings.Replace(read(t, u.rig, "chat/2026-12-13.md"), "Noted.", "Noted, done.", 1))
		u.talk(t, "2026-12-13", "## 23:59 User\nAgain.\n\n")
	})
	firstDir, secondDir := keptIn(first), keptIn(second)
	if firstDir == secondDir {
		t.Fatalf("both runs end %q", first[len(first)-8:])
	}
	for _, c := range []struct{ run, dir string }{{first, firstDir}, {second, secondDir}} {
		err := u.s.Restore(t.Context(), model.RestoreChat, c.run)
		if err == nil || !strings.Contains(err.Error(), c.dir+"/chat/2026-12-13.md") {
			t.Fatalf("restoring %s: %v", c.run, err)
		}
	}
	if got := read(t, u.rig, firstDir+"/chat/2026-12-13.md"); !strings.HasPrefix(got, dayBefore) {
		t.Errorf("the first run's copy:\n%s", got)
	}
	if got := read(t, u.rig, secondDir+"/chat/2026-12-13.md"); !strings.Contains(got, "Sure, done.") || strings.Contains(got, "Noted, done.") {
		t.Errorf("the second run's copy:\n%s", got)
	}
}

// A dream that only had Nushi's appends in chat/ leaves nothing to
// restore.
func TestRestoreChatNothing(t *testing.T) {
	u, run := chatDream(t, func(s string) string { return s })
	if err := u.s.Restore(t.Context(), model.RestoreChat, run); !errors.Is(err, errChatAsItWas) {
		t.Errorf("error %v", err)
	}
	if _, err := os.Stat(filepath.Join(u.dir, homeDir, restoredDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("restored/ was made: %v", err)
	}
}

// headingsLost tells a turn heading that a restore would drop.
func TestHeadingsLost(t *testing.T) {
	for _, c := range []struct {
		at, theirs string
		lost       bool
	}{
		{dayBefore + dayDuring, dayBefore + dayDuring, false},
		{dayBefore + dayDuring, dayBefore, true},
		{dayBefore, dayBefore + dayDuring, false},
		{"## 10:30 User\nHi.\n\n## 10:30 User\nHi.\n\n", "## 10:30 User\nHi.\n\n", true},
		{"## Not a turn\n", "", false},
	} {
		if got := headingsLost([]byte(c.at), []byte(c.theirs)); got != c.lost {
			t.Errorf("headingsLost(%q, %q) = %v", c.at, c.theirs, got)
		}
	}
}

// appendedDuring finds the lines a change inserts after the old text's
// end, and none when its last hunk is anything else.
func TestAppendedDuring(t *testing.T) {
	r := storeRig(t, nil)
	h := storeOf(t, r)
	for _, c := range []struct{ was, at, want string }{
		{dayBefore, strings.Replace(dayBefore, "Call", "Called", 1) + dayDuring, dayDuring},
		{dayBefore, dayBefore + dayDuring, dayDuring},
		{dayBefore, strings.Replace(dayBefore, "Call", "Called", 1), ""},
		{"no end", "no end\nmore\n", ""},
		{"", dayDuring, dayDuring},
	} {
		got, err := appendedDuring(t.Context(), h, []byte(c.was), []byte(c.at))
		if err != nil || string(got) != c.want {
			t.Errorf("appendedDuring(%q, %q) = %q, %v; want %q", c.was, c.at, got, err, c.want)
		}
	}
}

// Restore of chat/ waits for a running turn to end, as Undo does, and
// is refused while a dream runs.
func TestRestoreChatWaits(t *testing.T) {
	u, run := chatDream(t, func(s string) string { return strings.Replace(s, "Call the mill.", "Called the mill.", 1) })
	u.s.undo.dreaming.Store(true)
	if err := u.s.Restore(t.Context(), model.RestoreChat, run); !errors.Is(err, errDreamRuns) {
		t.Errorf("during a dream: %v", err)
	}
	u.s.undo.dreaming.Store(false)
	waiting := make(chan struct{})
	u.s.undo.waits = func() { close(waiting) }
	u.status(model.Status{Busy: true})
	done := make(chan error, 1)
	go func() { done <- u.s.Restore(context.Background(), model.RestoreChat, run) }()
	<-waiting
	if got := read(t, u.rig, "chat/2026-12-13.md"); !strings.Contains(got, "Called the mill.") {
		t.Fatal("restored while a turn ran")
	}
	u.status(model.Status{})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := read(t, u.rig, "chat/2026-12-13.md"); got != dayBefore+dayDuring+dayAfter {
		t.Errorf("chat/2026-12-13.md:\n%s", got)
	}
}

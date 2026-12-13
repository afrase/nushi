package assistant

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/gitstore"
)

// gitRig is a rig on a real git store (storeRig), turned on: its home
// committed as "Start". Its chats run no hidden turn. The tests on one
// run in parallel: each is a few dozen git processes, and the package
// is run many times over by make stress.
func gitRig(t *testing.T) *rig {
	t.Helper()
	if err := gitstore.Available(t.Context()); err != nil {
		t.Skip("git can't run:", err)
	}
	return storeRig(t, nil)
}

// home is the rig's home folder, and file name in it.
func (r *rig) home(name ...string) string {
	return filepath.Join(append([]string{r.dir, homeDir}, name...)...)
}

// write writes the rig's home file name, making its folder.
func (r *rig) write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(r.home(name)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.home(name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// remove removes the rig's home path name, whatever it holds.
func (r *rig) remove(t *testing.T, name ...string) {
	t.Helper()
	if err := os.RemoveAll(r.home(name...)); err != nil {
		t.Fatal(err)
	}
}

// head is the rig's store's last commit.
func (r *rig) head(t *testing.T) string {
	t.Helper()
	r.s.homeMu.Lock()
	defer r.s.homeMu.Unlock()
	h, err := r.s.historyLocked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	hash, _, err := h.Head(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

// A commit that would record the home as deleted is refused, whoever
// asks (a schedule's Before, the dream's own commit): the home removed
// and made again by a stray write, a kept starter gone. Nothing is
// committed.
func TestCommitNeverRecordsTheHomeDeleted(t *testing.T) {
	t.Parallel()
	cases := map[string]func(t *testing.T, r *rig){
		"home made again": func(t *testing.T, r *rig) {
			t.Helper()
			r.remove(t)
			r.write(t, "chat/2026-12-14.md", "## 09:14 User\n\nHello\n\n")
		},
		"a starter gone": func(t *testing.T, r *rig) {
			t.Helper()
			r.remove(t, memoryFile)
		},
	}
	for name, lose := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := gitRig(t)
			for _, topic := range []string{"people", "places", "teams", "projects", "travel", "health", "books"} {
				r.write(t, "memory/"+topic+".md", "# "+topic+"\n\n- 2026-12-14: Dana noted one.\n")
			}
			if err := r.s.Changed(t.Context()); err != nil {
				t.Fatal(err)
			}
			kept := r.head(t)
			lose(t, r)
			if err := r.s.Before(t.Context(), "Morning prep"); !errors.Is(err, errHomeGone) {
				t.Errorf("Before: %v, want errHomeGone", err)
			}
			if _, err := r.s.beginDream(t.Context(), dreamRecord{}); !errors.Is(err, errHomeGone) {
				t.Errorf("the dream's commit: %v, want errHomeGone", err)
			}
			if head := r.head(t); head != kept {
				t.Errorf("a commit was made: head %s, want %s", head, kept)
			}
		})
	}
}

// A dream that removes one memory file, or the user one schedule, is
// committed as any change is.
func TestCommitTakesAFewRemovals(t *testing.T) {
	t.Parallel()
	r := gitRig(t)
	r.write(t, "memory/people.md", "# People\n\n- Mika leads Atlas.\n")
	r.write(t, "schedules/standup.md", "name: Standup\nwhen: daily 09:00\non: true\n---\nWhat's on today?\n")
	if err := r.s.Changed(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := r.head(t)
	r.remove(t, "memory", "people.md")
	r.remove(t, "schedules", "standup.md")
	if err := r.s.Changed(t.Context()); err != nil {
		t.Fatalf("the removals weren't committed: %v", err)
	}
	if r.head(t) == before {
		t.Error("no commit took the removals")
	}
}

// A clean-up that removes most of the home's files while its starters
// stay (memory/'s topics folded into MEMORY.md) is committed, and so is
// every commit after it: the home's check never puts such a home back,
// so a refusal would last for good.
func TestCommitTakesACleanUp(t *testing.T) {
	t.Parallel()
	r := gitRig(t)
	for _, topic := range []string{"people", "places", "teams", "projects", "travel", "health", "books"} {
		r.write(t, "memory/"+topic+".md", "# "+topic+"\n\n- 2026-12-14: Dana noted one.\n")
	}
	if err := r.s.Changed(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := r.head(t)
	r.remove(t, "memory")
	r.write(t, memoryFile, "# Memory\n\n- Dana noted seven topics.\n")
	if err := r.s.Changed(t.Context()); err != nil {
		t.Fatalf("the clean-up wasn't committed: %v", err)
	}
	cleaned := r.head(t)
	if cleaned == before {
		t.Error("no commit took the clean-up")
	}
	r.write(t, "schedules/standup.md", "name: Standup\nwhen: daily 09:00\non: true\n---\nWhat's on today?\n")
	if err := r.s.Before(t.Context(), "Standup"); err != nil || r.head(t) == cleaned {
		t.Errorf("the next commit: %v", err)
	}
}

// An Undo of a dream that added more files than the home had is
// committed, and the home's history goes on after it.
func TestUndoOfADreamThatAddedMostFiles(t *testing.T) {
	t.Parallel()
	u := newUndoRig(t)
	u.talk(t, "2026-12-13", "## 10:30 User\nCall the mill.\n\n")
	run := u.dream(t, func() {
		for i := range 9 {
			putHome(t, u.rig, fmt.Sprintf("memory/topic%d.md", i), "# A topic\n\n- Cai noted it.\n")
		}
	})
	d := u.undo(t, run)
	if d.Undone.IsZero() || u.next(t) != "" {
		t.Errorf("answer %+v, next %q", d, u.next(t))
	}
	if _, err := os.Stat(u.home("memory", "topic0.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file the dream added is still there: %v", err)
	}
	if err := u.s.Before(t.Context(), "Morning"); err != nil {
		t.Errorf("the next commit: %v", err)
	}
}

// A dream that removes most of the home's files (one journal file a
// month, by a rule of the user's) ends: its commit is taken, it is no
// longer in progress, and Undo reaches it.
func TestDreamThatRemovesMostFiles(t *testing.T) {
	t.Parallel()
	u := newUndoRig(t)
	for day := 1; day <= 9; day++ {
		putHome(t, u.rig, fmt.Sprintf("journal/2026-11-%02d.md", day), "# A day\n\n- Ben called.\n")
	}
	if err := u.s.Changed(t.Context()); err != nil {
		t.Fatal(err)
	}
	u.talk(t, "2026-12-13", "## 10:30 User\nOne journal file a month, please.\n\n")
	run := u.dream(t, func() {
		u.remove(t, journalDir)
		putHome(t, u.rig, "journal/2026-11.md", "# November\n\n- Ben called.\n")
	})
	if u.s.current().DreamInProgress || u.next(t) != run {
		t.Fatalf("in progress %v, next %q, want %q", u.s.current().DreamInProgress, u.next(t), run)
	}
	u.undo(t, run)
	if got := read(t, u.rig, "journal/2026-11-05.md"); got != "# A day\n\n- Ben called.\n" {
		t.Errorf("a journal file after the undo:\n%s", got)
	}
}

// A commit whose store vanished opens a new store and commits there.
func TestCommitOpensAVanishedStore(t *testing.T) {
	t.Parallel()
	r := gitRig(t)
	if err := os.RemoveAll(filepath.Join(r.dir, storeDir)); err != nil {
		t.Fatal(err)
	}
	r.write(t, memoryFile, "# Memory\n\n- 2026-12-14: Cai moved to Dana's team.\n")
	if err := r.s.Changed(t.Context()); err != nil {
		t.Fatalf("Changed: %v", err)
	}
	if r.head(t) == "" {
		t.Error("the new store holds no commit")
	}
}

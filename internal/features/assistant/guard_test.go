package assistant

import (
	"errors"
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
// and made again by a stray write, more than half its files gone, a
// kept starter gone. Nothing is committed.
func TestCommitNeverRecordsTheHomeDeleted(t *testing.T) {
	t.Parallel()
	cases := map[string]func(t *testing.T, r *rig){
		"home made again": func(t *testing.T, r *rig) {
			t.Helper()
			r.remove(t)
			r.write(t, "chat/2026-12-14.md", "## 09:14 User\n\nHello\n\n")
		},
		// memory/'s 7 files: more than half, whatever starters the home has.
		"most files gone": func(t *testing.T, r *rig) {
			t.Helper()
			r.remove(t, "memory")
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

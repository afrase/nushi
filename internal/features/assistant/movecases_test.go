package assistant

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// The paths: ~/.nushi/assistant with the default data folder, the data
// folder's own place with NUSHI_DATA or no known home folder.
func TestHomeFolder(t *testing.T) {
	data, home := filepath.FromSlash("/x/data"), filepath.FromSlash("/x/home")
	for _, c := range []struct {
		user string
		own  bool
		want string
	}{
		{home, false, filepath.Join(home, ".nushi", "assistant")},
		{home, true, filepath.Join(data, "assistant", "home")},
		{"", false, filepath.Join(data, "assistant", "home")},
	} {
		if got := HomeFolder(data, c.user, c.own); got != c.want {
			t.Errorf("HomeFolder(%q, %v) = %q, want %q", c.user, c.own, got, c.want)
		}
	}
}

// On one volume the move is a rename: modes, times and links kept, the
// MCP configs still 0600; a second start says nothing more.
func TestTheHomeMovesOnOneVolume(t *testing.T) {
	r := newMoveRig(t)
	want := treeOf(t, r.o)
	s := r.moved(t, moveHooks{})
	r.isMoved(t, s, want)
	if fi, err := os.Stat(filepath.Join(r.n, ".pig", "mcp.json")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf(".pig/mcp.json: %v %v", fi.Mode(), err)
	}
	if fi, err := os.Stat(r.p); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("~/.nushi: %v", err)
	}
	if got := r.git.opened; len(got) != 1 {
		t.Errorf("the history was opened %d times", len(got))
	}
	r.isMoved(t, r.moved(t, moveHooks{}), want)
}

// Across volumes the copy keeps modes, times and links as links, and the
// set-aside old home goes once the copy is in place.
func TestTheHomeMovesAcrossVolumes(t *testing.T) {
	r := newMoveRig(t)
	want := treeOf(t, r.o)
	r.isMoved(t, r.moved(t, moveHooks{rename: r.crossVolume}), want)
}

// An empty ~/.nushi/assistant (Finder's .DS_Store aside) takes the home.
func TestAnEmptyNewPlaceTakesTheHome(t *testing.T) {
	r := newMoveRig(t)
	want := treeOf(t, r.o)
	testcheck.Write(t, filepath.Join(r.n, ".DS_Store"), "x")
	r.isMoved(t, r.moved(t, moveHooks{}), want)
}

// A home at both places: the new one is used, the old one left as it
// is, and the chat told once across two starts.
func TestAHomeAtBothPlacesIsLeft(t *testing.T) {
	r := newMoveRig(t)
	seedHome(t, r.n)
	testcheck.Write(t, filepath.Join(r.n, "MEMORY.md"), "# Memory\n\n- Newer.\n")
	old := treeOf(t, r.o)
	s := r.moved(t, moveHooks{})
	if s.homePath() != r.n || treeOf(t, r.o) != old {
		t.Errorf("home %q, old home changed", s.homePath())
	}
	r.moved(t, moveHooks{})
	if n := r.lines("An older home is still at"); n != 1 {
		t.Errorf("said %d times: %q", n, r.chats.notices)
	}
	if rec, _ := r.chats.Session("chat-a1"); rec.Folder != r.n {
		t.Errorf("the record's folder: %q", rec.Folder)
	}
}

// A ~/.nushi/assistant that holds other files, a ~/.nushi that is a file,
// a link to nothing, or one Nushi can't write in: the home stays where
// it was, whole, the chat says why once, and a start once it is cleared
// moves it.
func TestAHomeThatCantMoveStays(t *testing.T) {
	for _, c := range []struct {
		name, why string
		block     func(r *moveRig)
		clear     func(r *moveRig)
	}{
		{"other files", "~/.nushi/assistant holds other files",
			func(r *moveRig) { testcheck.Write(t, filepath.Join(r.n, "notes.txt"), "mine") },
			func(r *moveRig) { _ = os.RemoveAll(r.n) }},
		{"a file", "~/.nushi is a file, not a folder",
			func(r *moveRig) { testcheck.Write(t, r.p, "x") },
			func(r *moveRig) { _ = os.Remove(r.p) }},
		{"a link to nothing", "~/.nushi is a link to a folder that isn't there",
			func(r *moveRig) { testcheck.NoErr(t, os.Symlink(filepath.Join(r.user, "gone"), r.p)) },
			func(r *moveRig) { _ = os.Remove(r.p) }},
		{"unwritable", "Nushi can't write in ~/.nushi",
			func(r *moveRig) { testcheck.NoErr(t, os.Mkdir(r.p, 0o500)) },
			func(r *moveRig) { testcheck.NoErr(t, os.Chmod(r.p, 0o700)) }},
		{"others write", "other users can write in ~/.nushi",
			func(r *moveRig) { testcheck.NoErr(t, os.Mkdir(r.p, 0o700)); testcheck.NoErr(t, os.Chmod(r.p, 0o777)) },
			func(r *moveRig) { testcheck.NoErr(t, os.Chmod(r.p, 0o700)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			if runtime.GOOS == "windows" || c.name == "unwritable" && os.Getuid() == 0 {
				t.Skip("mode bits and links as on macOS and Linux")
			}
			r := newMoveRig(t)
			want := treeOf(t, r.o)
			c.block(r)
			s := r.moved(t, moveHooks{})
			if s.homePath() != r.o || s.held() || treeOf(t, r.o) != want {
				t.Fatalf("home %q held %v", s.homePath(), s.held())
			}
			r.moved(t, moveHooks{})
			if n := r.lines(c.why); n != 1 {
				t.Errorf("said %d times: %q", n, r.chats.notices)
			}
			if rec, _ := r.chats.Session("chat-a1"); rec.Folder != r.o {
				t.Errorf("the record moved to %q", rec.Folder)
			}
			c.clear(r)
			r.isMoved(t, r.moved(t, moveHooks{}), want)
		})
	}
}

// A copy that fails (a full disk, a fifo in the home, a copy that
// doesn't match) puts the old home back whole and leaves no copy.
func TestAFailedCopyPutsTheHomeBack(t *testing.T) {
	for _, c := range []struct {
		name, why string
		hooks     func(r *moveRig, h *moveHooks)
	}{
		{"full disk", "there isn't enough free space for a copy", func(_ *moveRig, h *moveHooks) {
			h.copyErr = func(name string) error {
				if name == "MEMORY.md" {
					return &os.PathError{Op: "write", Path: name, Err: syscall.ENOSPC}
				}
				return nil
			}
		}},
		{"fifo", "the home holds pipe, which isn't a file, a folder or a link", func(r *moveRig, _ *moveHooks) {
			testcheck.Fifo(t, filepath.Join(r.o, "pipe"))
		}},
		{"mismatch", "the copy didn't match the home", func(_ *moveRig, h *moveHooks) {
			h.tamper = func(tree string) { testcheck.Write(t, filepath.Join(tree, "TODO.md"), "changed") }
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newMoveRig(t)
			h := moveHooks{rename: r.crossVolume}
			c.hooks(r, &h)
			want := treeOf(t, r.o)
			s := r.moved(t, h)
			if s.homePath() != r.o || treeOf(t, r.o) != want || exists(r.o+asideSuffix) || exists(filepath.Join(r.p, partialHome)) || exists(r.n) {
				t.Errorf("home %q; aside %v, copy %v, N %v", s.homePath(), exists(r.o+asideSuffix), exists(filepath.Join(r.p, partialHome)), exists(r.n))
			}
			if r.lines(c.why) != 1 || r.journal(t).Move != nil {
				t.Errorf("notices %q, journal %+v", r.chats.notices, r.journal(t))
			}
		})
	}
}

// ~/.nushi locked by another Nushi: a home not yet moving stays where
// it was; one partway through its move holds the assistant, which runs
// nothing and says why, until a start that gets the lock finishes it.
func TestALockedHomeWaits(t *testing.T) {
	taken := func(string, time.Duration) (func(), error) {
		return nil, errors.New("the lock is held by another process")
	}
	r := newMoveRig(t)
	s := r.moved(t, moveHooks{lock: taken})
	if s.homePath() != r.o || r.lines("another Nushi uses ~/.nushi/assistant") != 1 {
		t.Errorf("home %q, notices %q", s.homePath(), r.chats.notices)
	}

	r = newMoveRig(t)
	want := treeOf(t, r.o)
	if !r.cutAt(t, 3, true, true) { // set aside, across volumes
		t.Fatal("the move wasn't cut short")
	}
	s = r.moved(t, moveHooks{lock: taken, rename: r.crossVolume})
	a := s.State()
	if !s.held() || !strings.Contains(a.Problem, "partway through its move") || a.Home != r.n {
		t.Fatalf("held %v, state %+v", s.held(), a)
	}
	s.Check(t.Context())
	s.Tick(t.Context(), r.clock.now())
	if _, ok := s.Active(); ok || exists(r.n) {
		t.Errorf("a held assistant ran: active %v, N made %v", ok, exists(r.n))
	}
	if _, err := s.Schedules(); !errors.Is(err, errHeld) {
		t.Errorf("schedules while held: %v", err)
	}
	s.Close()
	r.isMoved(t, r.moved(t, moveHooks{rename: r.crossVolume}), want)
}

// A home that is itself a link moves as one: N links to where it leads
// (by its absolute path), and the old link stays.
func TestALinkedHomeMovesAsALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links as on macOS and Linux")
	}
	r := newMoveRig(t)
	elsewhere := filepath.Join(r.data, "real-home")
	testcheck.NoErr(t, os.Rename(r.o, elsewhere))
	testcheck.NoErr(t, os.Symlink("../real-home", r.o))
	s := r.moved(t, moveHooks{})
	target, err := os.Readlink(r.n)
	if err != nil || target != realOf(t, elsewhere) || s.homePath() != r.n || !linksTo(r.o, r.n) {
		t.Errorf("N -> %q (%v), home %q", target, err, s.homePath())
	}
	if r.lines("moved to") != 1 {
		t.Errorf("notices %q", r.chats.notices)
	}
}

// realOf is path with its links resolved.
func realOf(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	testcheck.NoErr(t, err)
	return resolved
}

// ~/.nushi as a link to a folder elsewhere is used as it is.
func TestANushiFolderLinkedElsewhereIsUsed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links as on macOS and Linux")
	}
	r := newMoveRig(t)
	want := treeOf(t, r.o)
	elsewhere := filepath.Join(r.user, "sync", "nushi")
	testcheck.NoErr(t, os.MkdirAll(elsewhere, 0o700))
	testcheck.NoErr(t, os.Symlink(elsewhere, r.p))
	r.isMoved(t, r.moved(t, moveHooks{}), want)
	if !holdsHome(filepath.Join(elsewhere, nushiHome)) {
		t.Error("the home isn't in the linked folder")
	}
}

package assistant

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// After a move, the home's check says nothing of it; a home deleted by
// hand later is put back at N, never at the old place, whose link stays.
func TestAMovedHomeIsPutBackAtItsNewPlace(t *testing.T) {
	r := newMoveRig(t)
	s := r.moved(t, moveHooks{})
	s.Check(t.Context())
	if r.lines("was gone") != 0 {
		t.Fatalf("the move looked like a lost home: %q", r.chats.notices)
	}
	testcheck.NoErr(t, os.RemoveAll(r.n))
	s.Check(t.Context())
	if !holdsHome(r.n) || r.lines("home folder and its history were gone") != 1 {
		t.Errorf("N whole %v, notices %q", holdsHome(r.n), r.chats.notices)
	}
	if fi, err := os.Lstat(r.o); linksLeftBehind && (err != nil || fi.Mode()&fs.ModeSymlink == 0) {
		t.Errorf("the old place: %v %v", fi, err)
	}
}

// A home whose assistant is off moves too, its kept chat with it, and
// the line waits in the hidden chat; Turn on then finds it whole.
func TestAnOffAssistantsHomeMoves(t *testing.T) {
	r := newMoveRig(t)
	testcheck.NoErr(t, writeState(filepath.Join(r.data, "assistant", stateFile), state{Chat: "chat-a1", Agent: "claude", Written: fromStart}))
	want := treeOf(t, r.o)
	s := r.moved(t, moveHooks{})
	r.isMoved(t, s, want)
	if a, err := s.Set(t.Context(), true, "", ""); err != nil || !a.On || a.Home != r.n || a.Problem != "" {
		t.Fatalf("turned on: %+v %v", a, err)
	}
	if r.lines("was gone") != 0 || len(r.chats.started) != 0 {
		t.Errorf("notices %q, started %q", r.chats.notices, r.chats.started)
	}
}

// A Nushi whose assistant was never turned on makes no ~/.nushi at its
// start; Turn on makes it, 0700, with the home in it.
func TestANeverTurnedOnAssistantMovesNothing(t *testing.T) {
	data, user := t.TempDir(), t.TempDir()
	r := &moveRig{data: data, user: user, o: filepath.Join(data, "assistant", homeDir), p: filepath.Join(user, nushiDir),
		n: HomeFolder(data, user, false), git: &fakeGit{}, chats: &fakeChats{nextID: "chat-a1"}, clock: &clock{}}
	s := r.moved(t, moveHooks{})
	if exists(r.p) || exists(filepath.Join(data, "assistant")) {
		t.Fatal("a start made a folder")
	}
	if a, err := s.Set(t.Context(), true, "claude", "I paint."); err != nil || !a.On || a.Home != r.n {
		t.Fatalf("turned on: %+v %v", a, err)
	}
	fi, err := os.Stat(r.p)
	if err != nil || fi.Mode().Perm() != 0o700 || !holdsHome(r.n) || exists(r.o) {
		t.Errorf("~/.nushi %v %v, home %v", fi, err, holdsHome(r.n))
	}
	if r.lines("took up") != 0 {
		t.Errorf("a new home was taken up: %q", r.chats.notices)
	}
}

// A data folder of its own (NUSHI_DATA) keeps its home: nothing moves,
// nothing is made in the user's home folder.
func TestADataFolderOfItsOwnKeepsItsHome(t *testing.T) {
	data := t.TempDir()
	r := &moveRig{data: data, o: filepath.Join(data, "assistant", homeDir), n: HomeFolder(data, "", true), git: &fakeGit{},
		clock: &clock{}}
	r.chats = &fakeChats{nextID: "chat-a1", folder: r.o, session: "s0"}
	seedHome(t, r.o)
	testcheck.NoErr(t, writeState(filepath.Join(data, "assistant", stateFile), state{On: true, Chat: "chat-a1", Agent: "claude"}))
	s := r.moved(t, moveHooks{})
	if s.homePath() != r.o || s.held() || len(r.chats.notices) != 0 || len(r.chats.rehomed) != 0 || exists(filepath.Join(data, "assistant", moveFile)) {
		t.Errorf("home %q, notices %q, rehomed %q", s.homePath(), r.chats.notices, r.chats.rehomed)
	}
}

// A data folder of its own copied from a real one holds a link to the
// real home: the assistant is held and writes nothing there.
func TestACopiedDataFolderNeverReachesTheRealHome(t *testing.T) {
	if !linksLeftBehind {
		t.Skip("no link is left on Windows")
	}
	first := newMoveRig(t)
	first.moved(t, moveHooks{})
	data := t.TempDir()
	copied := filepath.Join(data, "assistant", homeDir)
	testcheck.NoErr(t, os.MkdirAll(filepath.Dir(copied), 0o700))
	testcheck.NoErr(t, os.Symlink(first.n, copied))
	before := treeOf(t, first.n)
	s, err := New(Deps{Dir: filepath.Join(data, "assistant"), DataPath: data, Chats: &fakeChats{nextID: "chat-b1"}, Git: &fakeGit{}})
	testcheck.NoErr(t, err)
	t.Cleanup(s.Close)
	testcheck.NoErr(t, s.MoveHome(t.Context()))
	a, _ := s.Set(t.Context(), true, "claude", "")
	if !s.held() || a.On || !strings.Contains(a.Problem, "leads out of this data folder") || treeOf(t, first.n) != before {
		t.Errorf("held %v, state %+v", s.held(), a)
	}
}

// Turn on that finds a home at its place no history knows keeps it, and
// counts its day files as dreamed, so the first dream takes only what is
// said from then on.
func TestTurnOnTakesUpAHomeNoHistoryKnows(t *testing.T) {
	data, user := t.TempDir(), t.TempDir()
	r := &moveRig{data: data, user: user, p: filepath.Join(user, nushiDir), n: HomeFolder(data, user, false), git: &fakeGit{},
		chats: &fakeChats{nextID: "chat-a1"}, clock: &clock{t: time.Date(2026, 12, 14, 9, 0, 0, 0, zone)}}
	seedHome(t, r.n)
	s := r.moved(t, moveHooks{})
	if a, err := s.Set(t.Context(), true, "claude", "I paint."); err != nil || !a.On {
		t.Fatalf("turned on: %+v %v", a, err)
	}
	day := filepath.Join(r.n, "chat", "2026-12-13.md")
	fi, err := os.Stat(day)
	testcheck.NoErr(t, err)
	if got := s.current().Dreamed["chat/2026-12-13.md"]; got != fi.Size() {
		t.Errorf("dreamed %d of %d", got, fi.Size())
	}
	if soul, _ := os.ReadFile(filepath.Join(r.n, "SOUL.md")); !strings.Contains(string(soul), "tomatoes") {
		t.Errorf("SOUL.md was replaced: %q", soul)
	}
	if r.lines("took up the home already at ~/.nushi/assistant") != 1 {
		t.Errorf("notices %q", r.chats.notices)
	}
}

// The journal is its own file: a beta 2 that rewrote assistant.json
// meanwhile, or a journal lost, still leaves a move set aside to finish.
func TestAMoveSetAsideFinishesWithoutItsJournal(t *testing.T) {
	r := newMoveRig(t)
	want := treeOf(t, r.o)
	if !r.cutAt(t, 3, true, true) || !exists(r.o+asideSuffix) {
		t.Fatal("the move wasn't cut short with the home set aside")
	}
	testcheck.NoErr(t, writeState(filepath.Join(r.data, "assistant", stateFile), state{On: true, Chat: "chat-a1", Agent: "claude"}))
	testcheck.NoErr(t, os.Remove(filepath.Join(r.data, "assistant", moveFile)))
	r.isMoved(t, r.moved(t, moveHooks{rename: r.crossVolume}), want)
}

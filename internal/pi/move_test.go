package pi

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/pi/pitest"
	"github.com/afrase/nushi/internal/testcheck"
)

// moving is a session of two turns in one folder, from, for a move to
// another, to: its id and file, and what its file held.
type moving struct {
	store    *pitest.Store
	from, to string
	id       acp.SessionID
	file     string
	before   []byte
}

func startMoving(t *testing.T, shape pitest.Shape) moving {
	t.Helper()
	m := moving{store: &pitest.Store{Sessions: t.TempDir(), Shape: shape}, from: t.TempDir(), to: t.TempDir()}
	c := start(t, m.store, io.Discard)
	m.id = openNew(t, c, m.from).SessionID
	c.Turn(t, m.id, "first")
	c.Turn(t, m.id, "second")
	m.file = filepath.Join(m.store.Sessions, string(m.id)+".jsonl")
	m.before = readFile(t, m.file)
	return m
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	return b
}

// sessionFiles are the store's session files but the one moved.
func (m moving) sessionFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(m.store.Sessions, "*.jsonl"))
	testcheck.NoErr(t, err)
	return slices.DeleteFunc(files, func(f string) bool { return f == m.file })
}

// A chat's move: a new bridge (the moved chat's agent) forks the session
// into the other folder with pi's --fork there, whole. The fork runs in
// the new folder and reopens there with the whole conversation; the
// original's file is as it was, and it still opens in its own folder.
func TestMoveForksIntoTheNewFolder(t *testing.T) { shapes(t, moveForks) }

func moveForks(t *testing.T, shape pitest.Shape) { //nolint:thelper // a test, run on each shape
	m := startMoving(t, shape)
	ctx := context.Background()
	c := start(t, m.store, io.Discard)
	if _, err := c.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: m.id, Cwd: m.to,
		Meta: Harness{Flavor: PiG}.ForkAt(&acp.InitializeResponse{AgentInfo: &acp.Implementation{Name: PiG.AgentName()}})("m1")}); err == nil {
		t.Error("forked at a message into another folder")
	}
	f, err := c.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: m.id, Cwd: m.to})
	testcheck.NoErr(t, err)
	// pi's --fork, not a clone of the session opened, which stays in its folder.
	h, ok := read(filepath.Join(m.store.Sessions, string(f.SessionID)+".jsonl"))
	if !ok || h.Cwd != m.to || h.Parent != m.file {
		t.Errorf("the fork's header = %+v", h)
	}
	if got := c.Turn(t, f.SessionID, "pwd"); got.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("turn = %+v", got)
	}
	if texts := c.Texts(f.SessionID); len(texts) == 0 || !strings.HasSuffix(texts[len(texts)-1], "cwd: "+m.to) {
		t.Errorf("the moved session runs in %q", texts)
	}
	if !bytes.Equal(readFile(t, m.file), m.before) {
		t.Error("the move changed the original")
	}

	// After a restart, each opens in its own folder: the fork with the
	// whole conversation, the original without what came after the move.
	c2 := start(t, m.store, io.Discard)
	if _, err := c2.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: f.SessionID, Cwd: m.to}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c2.Texts(f.SessionID), " | "); !strings.HasPrefix(got, "user::first | ") || !strings.Contains(got, "user::second | ") || !strings.HasSuffix(got, "cwd: "+m.to) {
		t.Errorf("the fork's replay = %s", got)
	}
	c2.Turn(t, f.SessionID, "pwd")
	if texts := c2.Texts(f.SessionID); !strings.HasSuffix(texts[len(texts)-1], "cwd: "+m.to) || strings.Count(strings.Join(texts, " | "), "cwd: "+m.to) != 2 {
		t.Errorf("the fork reopened runs in %q", texts[len(texts)-1])
	}
	if _, err := c2.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: m.id, Cwd: m.from}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c2.Texts(m.id), " | "); !strings.HasPrefix(got, "user::first | ") || strings.Contains(got, "pwd") {
		t.Errorf("the original's replay = %s", got)
	}
	c2.Turn(t, m.id, "pwd")
	if texts := c2.Texts(m.id); !strings.HasSuffix(texts[len(texts)-1], "cwd: "+m.from) {
		t.Errorf("the original runs in %q", texts[len(texts)-1])
	}
}

// A session whose last line was torn as pi wrote it moves without that
// line, as pi reads it, and its file stays as it was, torn.
func TestMoveATornSession(t *testing.T) {
	m := startMoving(t, pitest.PiG080)
	torn := append(bytes.Clone(m.before), []byte(`{"type":"message","id":"e9","parentId":"e4","mess`)...)
	testcheck.NoErr(t, os.WriteFile(m.file, torn, 0o600))
	c := start(t, m.store, io.Discard)
	f, err := c.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: m.id, Cwd: m.to})
	testcheck.NoErr(t, err)
	c.Turn(t, f.SessionID, "pwd")
	if texts := c.Texts(f.SessionID); !strings.HasSuffix(texts[len(texts)-1], "cwd: "+m.to) {
		t.Errorf("the moved session runs in %q", texts)
	}
	if !bytes.Equal(readFile(t, m.file), torn) {
		t.Error("the move changed the original")
	}
}

// A move that fails leaves no fork behind and the original as it was:
// pi can't write the fork (its sessions folder is read only), pi ends
// after writing it and before answering (the new folder's extensions
// failing at start), or the session changes under the copy (here it
// loses its last turn as pi reads it), so the copy lacks what the chat
// shows.
func TestAFailedMoveLeavesNothing(t *testing.T) {
	t.Run("unwritable", func(t *testing.T) {
		m := startMoving(t, pitest.PiG080)
		testcheck.NoErr(t, os.Chmod(m.store.Sessions, 0o500))
		t.Cleanup(func() { _ = os.Chmod(m.store.Sessions, 0o700) })
		c := start(t, m.store, io.Discard)
		if _, err := c.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: m.id, Cwd: m.to}); err == nil {
			t.Fatal("moved")
		}
		m.check(t)
	})
	t.Run("ended after the copy", func(t *testing.T) {
		m := startMoving(t, pitest.PiG080)
		m.store.EndAfterFork = true
		c := start(t, m.store, io.Discard)
		if _, err := c.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: m.id, Cwd: m.to}); err == nil {
			t.Fatal("moved")
		}
		m.check(t)
	})
	t.Run("changed under the copy", func(t *testing.T) {
		m := startMoving(t, pitest.PiG080)
		lines := strings.SplitAfter(string(m.before), "\n")
		shorter := strings.Join(lines[:3], "") // the header and the first turn's first entries
		m.store.Forking = func(file string) { testcheck.Write(t, file, shorter) }
		c := start(t, m.store, io.Discard)
		_, err := c.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: m.id, Cwd: m.to})
		if err == nil || !strings.Contains(err.Error(), "changed while it was copied") {
			t.Fatalf("move: %v", err)
		}
		m.before = []byte(shorter)
		m.check(t)
	})
}

// check says nothing is left of a failed move: no other session file,
// nothing in the new folder, and the original as it was.
func (m moving) check(t *testing.T) {
	t.Helper()
	if left := m.sessionFiles(t); len(left) != 0 {
		t.Errorf("left %v", left)
	}
	if in, _ := os.ReadDir(m.to); len(in) != 0 {
		t.Errorf("left %v in the new folder", in)
	}
	if !bytes.Equal(readFile(t, m.file), m.before) {
		t.Error("the original changed")
	}
}

// The original is known as a file, whatever its spelling: pi naming it
// through a link to the sessions folder (macOS's /tmp) didn't copy it,
// and a failed move removes what is new and names it as its parent by
// either spelling, but not the original, itself a fork, or another fork.
func TestAMoveKnowsTheOriginalByEitherSpelling(t *testing.T) {
	root := t.TempDir()
	d := Dirs{Sessions: filepath.Join(root, "sessions")}
	link := filepath.Join(root, "link")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(d.Sessions, "--a--"), 0o700))
	testcheck.NoErr(t, os.Symlink(d.Sessions, link))
	source := filepath.Join(d.Sessions, "--a--", "s1.jsonl")
	testcheck.Write(t, source, `{"type":"session","id":"s1","cwd":"/a","parentSession":"/elsewhere/s0.jsonl"}`+"\n")
	viaLink := filepath.Join(link, "--a--", "s1.jsonl")

	if err := copied(state{SessionID: "s1", SessionFile: viaLink}, source, "/b", "e1"); err == nil || !strings.Contains(err.Error(), "didn't copy") {
		t.Errorf("the original by another spelling: %v", err)
	}

	before := d.files()
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(d.Sessions, "--b--"), 0o700))
	made := filepath.Join(d.Sessions, "--b--", "s2.jsonl")
	testcheck.Write(t, made, `{"type":"session","id":"s2","cwd":"/b","parentSession":"`+viaLink+`"}`+"\n")
	other := filepath.Join(d.Sessions, "--b--", "s3.jsonl")
	testcheck.Write(t, other, `{"type":"session","id":"s3","cwd":"/b","parentSession":"/elsewhere/s0.jsonl"}`+"\n")
	d.dropCopies(source, before)
	for path, want := range map[string]bool{source: true, made: false, other: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s kept: %v, want %v", path, err == nil, want)
		}
	}
}

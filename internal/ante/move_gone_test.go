package ante

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/ante/antetest"
	"github.com/afrase/nushi/internal/testcheck"
)

// goneSession is a session of two turns saved in a folder that is then
// removed (a removed worktree), and its files' contents as they were.
func goneSession(t *testing.T, store *antetest.Store) (sid acp.SessionID, from string, files map[string]string) {
	t.Helper()
	from = filepath.Join(t.TempDir(), "gone")
	testcheck.NoErr(t, os.Mkdir(from, 0o700))
	c := start(t, store)
	s, err := c.NewSession(context.Background(), &acp.NewSessionRequest{Cwd: from})
	if err != nil {
		t.Fatal(err)
	}
	c.Turn(t, s.SessionID, "hello")
	c.Turn(t, s.SessionID, "pwd")
	testcheck.NoErr(t, os.RemoveAll(from))
	return s.SessionID, from, sessionFiles(t, store, s.SessionID)
}

// sessionFiles are the contents of a saved session's files, by name.
func sessionFiles(t *testing.T, store *antetest.Store, sid acp.SessionID) map[string]string {
	t.Helper()
	dir := filepath.Join(store.Home, "sessions", string(sid))
	entries, err := os.ReadDir(dir)
	testcheck.NoErr(t, err)
	out := map[string]string{}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		testcheck.NoErr(t, err)
		out[e.Name()] = string(raw)
	}
	return out
}

// A session whose folder is gone moves all the same: Ante won't resume it
// there to fork it, so the bridge copies it under a new id that names the
// new folder. The copy runs there with its whole conversation, names the
// original as the one it was forked from, and the original's files are
// left as they were.
func TestAMoveOutOfAGoneFolder(t *testing.T) {
	ctx := context.Background()
	store := &antetest.Store{Home: t.TempDir(), ChecksFolder: true}
	sid, from, kept := goneSession(t, store)
	to := t.TempDir()
	c := start(t, store)
	f, err := c.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: sid, Cwd: to})
	if err != nil {
		t.Fatal(err)
	}
	c.Turn(t, f.SessionID, "pwd")
	if got := lastText(c, f.SessionID); got != "cwd: "+to {
		t.Errorf("the moved session says %q", got)
	}
	if got := sessions(t, store); !slices.Equal(got, []string{string(sid), string(f.SessionID)}) {
		t.Errorf("sessions saved: %v, want the original and the moved one", got)
	}
	var m struct{ ID, Dir, Forked string }
	raw, _ := os.ReadFile(filepath.Join(store.Home, "sessions", string(f.SessionID), "meta.json"))
	if json.Unmarshal(raw, &m) != nil || m.ID != string(f.SessionID) || m.Dir != to {
		t.Errorf("the moved session's meta.json: %s", raw)
	}
	if now := sessionFiles(t, store, sid); !maps.Equal(now, kept) {
		t.Errorf("the move changed the original's files:\n%v\nwas\n%v", now, kept)
	}

	again := start(t, store) // reopened, as after a restart
	if _, err := again.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: f.SessionID, Cwd: to}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(again.Texts(f.SessionID), "\n")
	for _, want := range []string{":hello", "You said: hello", "cwd: " + from, "cwd: " + to} {
		if !strings.Contains(got, want) {
			t.Errorf("the moved session replays:\n%s\nwant %q in it", got, want)
		}
	}
}

// A copy that Ante opens in another folder, or without the turns it was
// copied with, is removed and the move fails, saying so: nothing is left
// but the original.
func TestAMoveOutOfAGoneFolderThatDoesntTakeFails(t *testing.T) {
	for name, tc := range map[string]struct {
		store *antetest.Store
		says  string
	}{
		"another folder": {&antetest.Store{KeepsFolder: true}, "nothing was moved"},
		"no turns":       {&antetest.Store{ForgetsLog: true}, "0 of its 2 turns"},
	} {
		t.Run(name, func(t *testing.T) {
			store := tc.store
			store.Home, store.ChecksFolder = t.TempDir(), true
			sid, _, kept := goneSession(t, store)
			to := t.TempDir()
			_, err := start(t, store).ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: sid, Cwd: to})
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("the move: %v, want it refused saying %q", err, tc.says)
			}
			if got := sessions(t, store); !slices.Equal(got, []string{string(sid)}) {
				t.Errorf("sessions saved: %v, want the original alone", got)
			}
			if now := sessionFiles(t, store, sid); !maps.Equal(now, kept) {
				t.Error("the failed move changed the original's files")
			}
		})
	}
}

// A fork at a message of a session whose folder is gone isn't a move:
// Ante's own refusal comes back, and nothing is copied.
func TestAForkAtAMessageOfAGoneFolderIsRefused(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), ChecksFolder: true}
	sid, _, _ := goneSession(t, store)
	c := start(t, store)
	_, err := c.ForkSession(context.Background(), &acp.ForkSessionRequest{SessionID: sid, Cwd: t.TempDir(), Meta: anteMeta(forkMeta{AfterMessage: "op_01M5PGWXGYZDBX24FTNTWH0001"})})
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("the fork: %v, want Ante's refusal", err)
	}
	if got := sessions(t, store); !slices.Equal(got, []string{string(sid)}) {
		t.Errorf("sessions saved: %v, want the original alone", got)
	}
}

// madeUpSession writes a session as Ante 0.4.1 saves one, its events
// two turns, a SessionEnd and a line that isn't an event, and a
// subagent's log; it returns the session's folder. Its id is the tests'
// from.
func madeUpSession(t *testing.T, home string) string {
	t.Helper()
	const id = "ses_01M5PGWXGYZDBX24FTNTWH0001"
	dir := filepath.Join(home, "sessions", id)
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, "subagents", "suba_01M5PGWXGYZDBX24FTNTWH0009"), 0o750))
	files := map[string]string{
		"meta.json":   `{"id":"` + id + `","dir":"/old/place","title":"tidy <the> list","usage":{"input_tokens":7}}`,
		"dialog.json": `{"system":["be brief"],"messages":[{"role":"User","content":{"Text":"one"}}]}`,
		"events.jsonl": `{"event":{"TurnStart":{"turn_id":"op_1"}},"parent":"op_1"}` + "\n" +
			`{"event":{"SessionEnd":{"session_id":"` + id + `"}},"parent":"op_2"}` + "\n" +
			"not an event\n" +
			`{"event":{"TurnStart":{"turn_id":"op_3"}},"parent":"op_3"}` + "\n",
		"subagents/suba_01M5PGWXGYZDBX24FTNTWH0009/events.jsonl": "{}\n",
	}
	for name, body := range files {
		testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o640))
	}
	return dir
}

// copySession copies a session as Ante's fork does: dialog.json as it is,
// events.jsonl without its SessionEnd, meta.json naming the copy, its
// folder and the original, the other keys kept; each file's mode kept,
// the subagents' logs left behind, the original as it was.
func TestCopySession(t *testing.T) {
	home := t.TempDir()
	const from, to = "ses_01M5PGWXGYZDBX24FTNTWH0001", "ses_01M5PGWXGYZDBX24FTNTWH0002"
	src := madeUpSession(t, home)
	read := func(dir, name string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, name))
		testcheck.NoErr(t, err)
		return string(raw)
	}
	before := map[string]string{"meta.json": read(src, "meta.json"), "dialog.json": read(src, "dialog.json"), "events.jsonl": read(src, "events.jsonl")}
	place := filepath.Join(t.TempDir(), "new place")
	b := &bridge{home: home}
	turns, err := b.copySession(from, to, place)
	if err != nil || turns != 2 {
		t.Fatalf("copySession: %d turns, %v", turns, err)
	}
	dst := filepath.Join(home, "sessions", to)
	if got := read(dst, "dialog.json"); got != before["dialog.json"] {
		t.Errorf("dialog.json %s", got)
	}
	if got, want := read(dst, "events.jsonl"), strings.Replace(before["events.jsonl"], `{"event":{"SessionEnd":{"session_id":"`+from+`"}},"parent":"op_2"}`+"\n", "", 1); got != want {
		t.Errorf("events.jsonl:\n%s\nwant\n%s", got, want)
	}
	var meta map[string]any
	testcheck.NoErr(t, json.Unmarshal([]byte(read(dst, "meta.json")), &meta))
	want := map[string]any{"id": to, "dir": place, "forked_from": from, "title": "tidy <the> list", "usage": map[string]any{"input_tokens": 7.0}}
	if !reflect.DeepEqual(meta, want) {
		t.Errorf("meta.json %v, want %v", meta, want)
	}
	if !strings.Contains(read(dst, "meta.json"), "<the>") {
		t.Error("meta.json escaped the title")
	}
	entries, _ := os.ReadDir(dst)
	if len(entries) != 3 {
		t.Errorf("the copy holds %v, want the three files", entries)
	}
	for _, name := range []string{"meta.json", "dialog.json", "events.jsonl"} {
		if fi, _ := os.Stat(filepath.Join(dst, name)); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
			t.Errorf("%s mode %v, want 0640 kept", name, fi.Mode().Perm())
		}
		if read(src, name) != before[name] {
			t.Errorf("the original's %s changed", name)
		}
	}
	if got := sessions(t, &antetest.Store{Home: home}); !slices.Equal(got, []string{from, to}) {
		t.Errorf("sessions folder: %v", got)
	}
}

// A copy that fails leaves nothing behind: here the original has no
// dialog.json, which Ante needs.
func TestAFailedCopyLeavesNothing(t *testing.T) {
	home := t.TempDir()
	const from, to = "ses_01M5PGWXGYZDBX24FTNTWH0001", "ses_01M5PGWXGYZDBX24FTNTWH0002"
	testcheck.NoErr(t, os.Remove(filepath.Join(madeUpSession(t, home), "dialog.json")))
	b := &bridge{home: home}
	if _, err := b.copySession(from, to, t.TempDir()); err == nil {
		t.Fatal("a session without its dialog.json was copied")
	}
	if got := sessions(t, &antetest.Store{Home: home}); !slices.Equal(got, []string{from}) {
		t.Errorf("sessions folder: %v, want the original alone", got)
	}
	if _, err := b.copySession(from, "../"+to, t.TempDir()); err == nil {
		t.Error("an id that isn't Ante's was taken")
	}
	if _, err := b.copySession(from, to, "new/place"); err == nil {
		t.Error("a relative folder was taken")
	}
}

// The list leaves out a copy still being made, whose folder isn't named
// for its session yet.
func TestTheListLeavesOutACopyBeingMade(t *testing.T) {
	home := t.TempDir()
	const id = "ses_01M5PGWXGYZDBX24FTNTWH0001"
	madeUpSession(t, home)
	testcheck.NoErr(t, os.Rename(filepath.Join(home, "sessions", id), filepath.Join(home, "sessions", ".nushi-move-"+id)))
	if got := (&bridge{home: home}).list("").Sessions; len(got) != 0 {
		t.Errorf("listed %v", got)
	}
}

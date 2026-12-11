package ante

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/ante/antetest"
	"github.com/afrase/nushi/internal/testcheck"
)

// lastText is the last agent message of a session the client has.
func lastText(c *peer, sid acp.SessionID) string {
	texts := c.Texts(sid)
	if len(texts) == 0 {
		return ""
	}
	_, text, _ := strings.Cut(strings.TrimPrefix(texts[len(texts)-1], "agent:"), ":")
	return text
}

// sessions are the ids of the sessions saved in the fake's home.
func sessions(t *testing.T, store *antetest.Store) []string {
	t.Helper()
	dirs, err := os.ReadDir(filepath.Join(store.Home, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range dirs {
		out = append(out, d.Name())
	}
	return out
}

// A fork into another folder runs there: the bridge sets the fork's saved
// folder before resuming it, as the fake Ante (like Ante) runs a resumed
// session in the folder its meta.json names. It works whether the source
// is open on this bridge or not, and the source's meta.json isn't written.
func TestAForkMovesToAnotherFolder(t *testing.T) {
	ctx := context.Background()
	store := &antetest.Store{Home: t.TempDir()}
	from, to := t.TempDir(), t.TempDir()
	c := start(t, store)
	s, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: from})
	if err != nil {
		t.Fatal(err)
	}
	sid := s.SessionID
	c.Turn(t, sid, "hello")
	c.Turn(t, sid, "pwd")
	if got := lastText(c, sid); got != "cwd: "+from {
		t.Fatalf("the session says %q", got)
	}
	srcMeta := filepath.Join(store.Home, "sessions", string(sid), "meta.json")
	kept, err := os.ReadFile(srcMeta)
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]*peer{"open here": c, "opened to fork": start(t, store)} {
		f, err := c.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: sid, Cwd: to})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		c.Turn(t, f.SessionID, "pwd")
		if got := lastText(c, f.SessionID); got != "cwd: "+to {
			t.Errorf("%s: the moved fork says %q", name, got)
		}
		var m struct{ ID, Dir string }
		raw, _ := os.ReadFile(filepath.Join(store.Home, "sessions", string(f.SessionID), "meta.json"))
		if json.Unmarshal(raw, &m) != nil || m.ID != string(f.SessionID) || m.Dir != to {
			t.Errorf("%s: the fork's meta.json: %s", name, raw)
		}
	}
	if now, _ := os.ReadFile(srcMeta); !bytes.Equal(now, kept) {
		t.Errorf("the move wrote the source's meta.json:\n%s\nwas\n%s", now, kept)
	}
	c.Turn(t, sid, "pwd again")
	if got := lastText(c, sid); got != "cwd: "+from {
		t.Errorf("the source now says %q", got)
	}
}

// A fork Ante resumes in the old folder whatever its meta.json says (a
// later Ante keeping the folder somewhere else too) fails the move,
// saying so, and is removed: nothing is left but the source.
func TestAMoveAnteDoesntTakeFails(t *testing.T) {
	ctx := context.Background()
	store := &antetest.Store{Home: t.TempDir(), KeepsFolder: true}
	from, to := t.TempDir(), t.TempDir()
	c := start(t, store)
	s, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: from})
	if err != nil {
		t.Fatal(err)
	}
	c.Turn(t, s.SessionID, "hello")
	_, err = c.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: s.SessionID, Cwd: to})
	if err == nil || !strings.Contains(err.Error(), "not "+to) {
		t.Errorf("the fork: %v, want it refused as not in %s", err, to)
	}
	if got := sessions(t, store); len(got) != 1 || got[0] != string(s.SessionID) {
		t.Errorf("sessions saved: %v, want the source alone", got)
	}
	c.Turn(t, s.SessionID, "pwd")
	if got := lastText(c, s.SessionID); got != "cwd: "+from {
		t.Errorf("the source now says %q", got)
	}
}

// setDir changes only "dir" of a fork's meta.json, keeping the other keys
// as Ante wrote them and the file's mode, and refuses a meta.json that
// names no folder (a link: move_unix_test.go).
func TestSetDir(t *testing.T) {
	home := t.TempDir()
	b := &bridge{home: home}
	const id = "ses_01M5PGWXGYZDBX24FTNTWH0001"
	dir := filepath.Join(home, "sessions", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(dir, "meta.json")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(meta, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(meta, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"id":"` + id + `","dir":"/old/place","forked_from":"ses_01M5PGWXGYZDBX24FTNTWH0000",` +
		`"first_user_message":"look at <this> & that","usage":{"input":3,"later":[1,2]}}`)
	place := filepath.Join(t.TempDir(), "new place") // absolute on Windows too
	if err := b.setDir(id, place); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(meta)
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"id": `"` + id + `"`, "dir": testcheck.JSON(t, place), "forked_from": `"ses_01M5PGWXGYZDBX24FTNTWH0000"`,
		"first_user_message": `"look at <this> & that"`, "usage": `{"input":3,"later":[1,2]}`}
	for k, v := range want {
		var flat bytes.Buffer
		if err := json.Compact(&flat, got[k]); err != nil || flat.String() != v {
			t.Errorf("%s = %s, want %s", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("keys: %s", raw)
	}
	if fi, _ := os.Stat(meta); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, want 0640 kept", fi.Mode().Perm())
	}

	write(`{"id":"` + id + `","cwd":"/old/place"}`)
	if err := b.setDir(id, place); err == nil {
		t.Error("a meta.json with no dir was written")
	}
	if err := b.setDir(id, "new/place"); err == nil {
		t.Error("a relative folder was taken")
	}
	if err := b.setDir("../"+id, place); err == nil {
		t.Error("an id that isn't Ante's was taken")
	}
}

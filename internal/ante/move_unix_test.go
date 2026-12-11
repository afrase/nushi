//go:build unix

package ante

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// setDir reads and writes nothing through a link: a meta.json that is
// one, or a session folder that is one, is refused, and what it leads to
// isn't written.
func TestSetDirRefusesLinks(t *testing.T) {
	home := t.TempDir()
	b := &bridge{home: home}
	const id, linked = "ses_01M5PGWXGYZDBX24FTNTWH0001", "ses_01M5PGWXGYZDBX24FTNTWH0002"
	elsewhere := t.TempDir()
	outside := filepath.Join(elsewhere, "meta.json")
	body := `{"id":"` + id + `","dir":"/old/place"}`
	testcheck.NoErr(t, os.WriteFile(outside, []byte(body), 0o600))
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(home, "sessions", id), 0o700))
	testcheck.NoErr(t, os.Symlink(outside, filepath.Join(home, "sessions", id, "meta.json")))
	if err := b.setDir(id, "/new/place"); err == nil {
		t.Error("a meta.json that is a link was written")
	}
	testcheck.NoErr(t, os.Symlink(elsewhere, filepath.Join(home, "sessions", linked)))
	if err := b.setDir(linked, "/new/place"); err == nil {
		t.Error("a session folder that is a link was written")
	}
	if now, _ := os.ReadFile(outside); string(now) != body {
		t.Errorf("the file a link leads to now holds %s", now)
	}
}

// copySession reads nothing through a link: a session file that is one,
// or a session folder that is one, is refused, and no copy is left.
func TestCopySessionRefusesLinks(t *testing.T) {
	const from, linked, to = "ses_01M5PGWXGYZDBX24FTNTWH0001", "ses_01M5PGWXGYZDBX24FTNTWH0003", "ses_01M5PGWXGYZDBX24FTNTWH0002"
	for _, name := range []string{"meta.json", "dialog.json", "events.jsonl"} {
		home := t.TempDir()
		src := madeUpSession(t, home)
		outside := filepath.Join(t.TempDir(), name)
		testcheck.NoErr(t, os.Rename(filepath.Join(src, name), outside))
		testcheck.NoErr(t, os.Symlink(outside, filepath.Join(src, name)))
		b := &bridge{home: home}
		if _, err := b.copySession(from, to, "/new/place"); err == nil {
			t.Errorf("a %s that is a link was copied", name)
		}
		if _, err := os.Lstat(filepath.Join(home, "sessions", ".nushi-move-"+to)); err == nil {
			t.Errorf("a %s that is a link left the copy's folder", name)
		}
		testcheck.NoErr(t, os.Symlink(src, filepath.Join(home, "sessions", linked)))
		if _, err := b.copySession(linked, to, "/new/place"); err == nil {
			t.Error("a session folder that is a link was copied")
		}
		if _, err := os.Lstat(filepath.Join(home, "sessions", to)); err == nil {
			t.Error("a refused copy was left")
		}
	}
}

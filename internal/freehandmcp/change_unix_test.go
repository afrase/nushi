//go:build unix

package freehandmcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A change keeps the file's mode, where Freehand's own write leaves the
// umask's.
func TestAChangeKeepsTheMode(t *testing.T) {
	path := home(t, freehandWrote)
	testcheck.NoErr(t, os.Chmod(path, 0o640))
	testcheck.NoErr(t, Freehand{}.Remove(t.Context(), "/", "user", "fs"))
	fi, err := os.Stat(path)
	testcheck.NoErr(t, err)
	if fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
}

// A config.json that is a link (your dotfiles') is followed, as every
// agent's settings are: the file it points at changes, the link stays.
// One to nothing is refused, unwritten.
func TestALinkedConfigIsFollowed(t *testing.T) {
	path := home(t, "")
	target := filepath.Join(t.TempDir(), "freehand.json")
	testcheck.Write(t, target, freehandWrote)
	testcheck.NoErr(t, os.Symlink(target, path))
	testcheck.NoErr(t, Freehand{}.Remove(t.Context(), "/", "user", "fs"))
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link went: %v", err)
	}
	if strings.Contains(contents(t, target), `"fs"`) {
		t.Error("the file it points at wasn't changed")
	}
	testcheck.NoErr(t, os.Remove(target))
	err := Freehand{}.Add(t.Context(), "/", "user", "x", `{"command":"x"}`)
	if err == nil || !strings.Contains(err.Error(), "link to a missing file") {
		t.Errorf("err %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("made the link's missing file")
	}
}

package filesave

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// On Windows a file with another hard link, or with its read-only
// attribute, isn't saved over; the user's own file is (ADR 0162).
func TestSaveRefusesOnWindows(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "one.txt"), "one")
	testcheck.NoErr(t, os.Link(filepath.Join(dir, "one.txt"), filepath.Join(dir, "two.txt")))
	testcheck.Write(t, filepath.Join(dir, "locked.txt"), "locked")
	testcheck.NoErr(t, os.Chmod(filepath.Join(dir, "locked.txt"), 0o444))
	var s Saver
	for rel, want := range map[string]error{"two.txt": ErrLinked, "locked.txt": ErrReadOnly} {
		if _, err := s.Save(filepath.Join(dir, rel), []byte("x"), "", true); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", rel, err, want)
		}
	}
	if read(t, filepath.Join(dir, "one.txt")) != "one" || read(t, filepath.Join(dir, "locked.txt")) != "locked" {
		t.Error("a refused save wrote")
	}
	testcheck.Write(t, filepath.Join(dir, "mine.txt"), "mine")
	if r, err := s.Save(filepath.Join(dir, "mine.txt"), []byte("new"), Sum([]byte("mine")), false); err != nil || !r.Saved || read(t, filepath.Join(dir, "mine.txt")) != "new" {
		t.Errorf("the user's own file: %+v, %v", r, err)
	}
}

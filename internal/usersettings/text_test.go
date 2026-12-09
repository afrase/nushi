package usersettings

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The view opens the file's text as written, comments and all, with
// the sum its watch says; no file is missing, with no sum.
func TestReadText(t *testing.T) {
	path := userFile(t)
	f := Open(path, newOld())
	if text, sum, missing, err := f.ReadText(); err != nil || !missing || sum != "" || text != nil {
		t.Errorf("no file: %q %q %v %v", text, sum, missing, err)
	}
	const mine = "// mine\n{\n  \"vim.enable\": true,\n}\n"
	testcheck.Write(t, path, mine)
	f.Look()
	text, sum, missing, err := f.ReadText()
	st, _ := f.State()
	if err != nil || missing || string(text) != mine || sum != st.Text.Sum || sum == "" {
		t.Errorf("read %q %q %v %v, watched %q", text, sum, missing, err, st.Text.Sum)
	}
	testcheck.Write(t, path, "")
	if text, sum, _, err := f.ReadText(); err != nil || text == nil || sum == "" {
		t.Errorf("an empty file: %q %q %v", text, sum, err)
	}
}

// A file that can't be read says why, as an edit's refusal does.
func TestReadTextUnreadable(t *testing.T) {
	path := userFile(t)
	testcheck.NoErr(t, os.MkdirAll(path, 0o700))
	f := Open(path, newOld())
	_, _, _, err := f.ReadText()
	if !errors.As(err, new(UnreadableError)) || !strings.Contains(err.Error(), "it isn't a plain file") {
		t.Errorf("a folder: %v", err)
	}
}

// A save writes the text as it is, comments and order kept, and the
// values change at once; a text that doesn't read is saved too, the
// last good values kept in force, its problem on its line.
func TestSaveText(t *testing.T) {
	path, old := userFile(t), newOld()
	f := Open(path, old)
	const good = "// mine\n{\n  \"logs.debugLines\": true,\n  \"terminal.fontSize\": 14\n}\n"
	st, err := f.SaveText([]byte(good), "")
	if err != nil || read(t, path) != good || string(st.Values["terminal.fontSize"]) != "14" || !f.DebugLog() || !old.DebugLog() {
		t.Fatalf("saved: %+v, %v, %q", st, err, read(t, path))
	}
	const broken = "// mine\n{\n  \"logs.debugLines\": false\n  \"terminal.fontSize\": 15\n}\n"
	st, err = f.SaveText([]byte(broken), st.Text.Sum)
	if err != nil || read(t, path) != broken {
		t.Fatalf("broken: %v, %q", err, read(t, path))
	}
	if !st.Text.Broken || st.Text.Line() != 4 || string(st.Values["terminal.fontSize"]) != "14" || !f.DebugLog() {
		t.Errorf("a broken save keeps the last good: %+v", st)
	}
	if _, err := f.Edit([]Change{change("vim.enable", "true")}); !errors.As(err, new(BrokenError)) {
		t.Errorf("a row's edit of the broken file: %v", err)
	}
	st, err = f.SaveText([]byte("{}\n"), st.Text.Sum)
	if err != nil || st.Text.Broken || len(st.Values) != 0 || f.DebugLog() {
		t.Errorf("fixed: %+v, %v", st, err)
	}
}

// A save on a text the file no longer has (another editor's save, a
// row's change, a file made or taken away since) writes nothing.
func TestSaveTextRefusesAChangedFile(t *testing.T) {
	path := userFile(t)
	f := Open(path, newOld())
	if _, err := f.SaveText([]byte("{}\n"), "abc"); !errors.As(err, new(ChangedError)) {
		t.Errorf("no file, a sum: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("made: %v", err)
	}
	st, err := f.SaveText([]byte("{}\n"), "")
	testcheck.NoErr(t, err)
	before := st.Text.Sum
	if _, err := f.Edit([]Change{change("vim.enable", "true")}); err != nil {
		t.Fatal(err)
	}
	_, err = f.SaveText([]byte("// mine\n{}\n"), before)
	if !errors.As(err, new(ChangedError)) || err.Error() != "settings.json changed since it was opened, so it wasn't saved" {
		t.Errorf("a row's change since: %v", err)
	}
	if got := read(t, path); got != "{\"vim.enable\": true}\n" {
		t.Errorf("written over: %q", got)
	}
	testcheck.NoErr(t, os.Remove(path))
	if _, err := f.SaveText([]byte("{}\n"), before); !errors.As(err, new(ChangedError)) {
		t.Errorf("taken away since: %v", err)
	}
}

// A save writes through a link to where it leads, and is refused for a
// read-only file, a folder in its place and a text too large to read.
func TestSaveTextRefusals(t *testing.T) {
	dir := t.TempDir()
	target, path := filepath.Join(dir, "dotfiles", "nushi.json"), filepath.Join(dir, "User", "settings.json")
	testcheck.Write(t, target, "{}\n")
	testcheck.Link(t, target, path)
	f := Open(path, newOld())
	st, _ := f.State()
	st, err := f.SaveText([]byte("{\"vim.enable\": true}\n"), st.Text.Sum)
	testcheck.NoErr(t, err)
	if fi, _ := os.Lstat(path); fi.Mode()&os.ModeSymlink == 0 || read(t, target) != "{\"vim.enable\": true}\n" {
		t.Errorf("the link: %v, the target %q", fi.Mode(), read(t, target))
	}
	if _, err := f.SaveText([]byte(strings.Repeat(" ", maxText+1)), st.Text.Sum); !errors.As(err, new(TooLargeError)) {
		t.Errorf("too large: %v", err)
	}
	if runtime.GOOS != "windows" {
		testcheck.NoErr(t, os.Chmod(target, 0o400))
		if _, err := f.SaveText([]byte("{}\n"), st.Text.Sum); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("read-only: %v", err)
		}
		testcheck.NoErr(t, os.Chmod(target, 0o600))
	}
	testcheck.NoErr(t, os.Remove(target))
	testcheck.NoErr(t, os.Mkdir(target, 0o700))
	if _, err := f.SaveText([]byte("{}\n"), st.Text.Sum); !errors.As(err, new(UnreadableError)) {
		t.Errorf("a folder: %v", err)
	}
}

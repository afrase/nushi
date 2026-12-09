package usersettings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// oldFile is the daemon's old settings.json, in memory.
type oldFile struct {
	mu                 sync.Mutex
	sleep              time.Duration
	debug, drop, check bool
	days, writes       int
	moved              bool
}

func newOld() *oldFile { return &oldFile{sleep: 30 * time.Minute, check: true} }

func (o *oldFile) SleepAfter() time.Duration { o.mu.Lock(); defer o.mu.Unlock(); return o.sleep }
func (o *oldFile) DebugLog() bool            { o.mu.Lock(); defer o.mu.Unlock(); return o.debug }
func (o *oldFile) KeepTranscripts() bool     { o.mu.Lock(); defer o.mu.Unlock(); return !o.drop }
func (o *oldFile) TranscriptDays() int       { o.mu.Lock(); defer o.mu.Unlock(); return o.days }
func (o *oldFile) CheckUpdates() bool        { o.mu.Lock(); defer o.mu.Unlock(); return o.check }
func (o *oldFile) Moved() bool               { o.mu.Lock(); defer o.mu.Unlock(); return o.moved }
func (o *oldFile) SetMoved() error           { o.mu.Lock(); defer o.mu.Unlock(); o.moved = true; return nil }

func (o *oldFile) ChangeSettings(c model.SettingsChange) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.writes++
	o.sleep, o.debug, o.drop, o.days, o.check = *c.SleepAfter, *c.DebugLog, !*c.KeepTranscripts, *c.TranscriptDays, *c.CheckUpdates
	return nil
}

func userFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "User", "settings.json")
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// With no file and an old file of defaults, nothing is written: every
// setting is its default, and the move is marked made.
func TestOpenWithNothing(t *testing.T) {
	path, old := userFile(t), newOld()
	f := Open(path, old)
	st, _ := f.State()
	if !st.Text.Missing || !st.Read || len(st.Values) != 0 || f.SleepAfter() != 30*time.Minute || !f.CheckUpdates() {
		t.Errorf("state %+v", st)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) || old.writes != 0 || !old.moved {
		t.Errorf("written: %v, %d old writes, moved %v", err, old.writes, old.moved)
	}
}

// The old file's changed settings move into the file once, never over a
// key written there by hand; once moved, a key taken out by hand stays
// out at the next start.
func TestOpenMovesTheOldSettingsOnce(t *testing.T) {
	path, old := userFile(t), newOld()
	old.sleep, old.debug, old.days = time.Hour, true, 90
	testcheck.Write(t, path, "{\n  // mine\n  \"chats.sleepAfterMinutes\": 15\n}\n")
	f := Open(path, old)
	if got := read(t, path); got != "{\n  // mine\n  \"chats.sleepAfterMinutes\": 15,\n  \"history.deleteCopiesAfterDays\": 90,\n  \"logs.debugLines\": true\n}\n" {
		t.Errorf("moved: %q", got)
	}
	if f.SleepAfter() != 15*time.Minute || !f.DebugLog() || f.TranscriptDays() != 90 || !old.moved {
		t.Errorf("in force: %v %v %v, moved %v", f.SleepAfter(), f.DebugLog(), f.TranscriptDays(), old.moved)
	}
	if old.SleepAfter() != 15*time.Minute {
		t.Errorf("the old file's copy: %v", old.SleepAfter())
	}
	testcheck.Write(t, path, "{}\n")
	old.debug = true // as if the daemon stopped before its copy
	Open(path, old)
	if got := read(t, path); got != "{}\n" {
		t.Errorf("moved again: %q", got)
	}
}

// A hand edit while the daemon runs is seen at the next look: the values
// change, OnChange hears it, the old file gets the copy, and a watcher's
// channel closes.
func TestLookSeesAHandEdit(t *testing.T) {
	path, old := userFile(t), newOld()
	f := Open(path, old)
	var heard []string
	f.OnChange(func(_, now map[string]json.RawMessage) { heard = append(heard, string(now[DebugLines])) })
	_, next := f.State()
	testcheck.Write(t, path, "{\"logs.debugLines\": true, \"appearance.theme\": \"tokyo-night\"}")
	f.Look()
	select {
	case <-next:
	default:
		t.Fatal("the watcher wasn't told")
	}
	st, _ := f.State()
	if st.Version != 2 || !f.DebugLog() || string(st.Values["appearance.theme"]) != `"tokyo-night"` {
		t.Errorf("state %+v", st)
	}
	if !reflect.DeepEqual(heard, []string{"true"}) || !old.DebugLog() {
		t.Errorf("heard %v, old %v", heard, old.DebugLog())
	}
	f.Look() // the same text: nothing changes
	if st2, _ := f.State(); st2.Version != 2 || len(heard) != 1 {
		t.Errorf("a look at the same text: %+v", st2)
	}
}

// A syntax error keeps every last good value; a value of the wrong type
// falls back to the default for that key alone.
func TestBrokenKeepsTheLastGood(t *testing.T) {
	path, old := userFile(t), newOld()
	testcheck.Write(t, path, "{\"chats.sleepAfterMinutes\": 60, \"vim.enable\": true}")
	f := Open(path, old)
	changes := 0
	f.OnChange(func(_, _ map[string]json.RawMessage) { changes++ })
	testcheck.Write(t, path, "{\"chats.sleepAfterMinutes\": 5\n \"vim.enable\": false}")
	f.Look()
	st, _ := f.State()
	if !st.Text.Broken || st.Text.Line() != 2 || f.SleepAfter() != time.Hour || string(st.Values["vim.enable"]) != "true" || changes != 0 {
		t.Errorf("broken: %+v, sleep %v", st, f.SleepAfter())
	}
	if _, err := f.Edit([]Change{{ID: "vim.enable", Value: json.RawMessage(`false`)}}); err == nil {
		t.Error("an edit of a broken file")
	}
	testcheck.Write(t, path, "{\"chats.sleepAfterMinutes\": \"soon\", \"vim.enable\": true}")
	f.Look()
	st, _ = f.State()
	if st.Text.Broken || f.SleepAfter() != 30*time.Minute || string(st.Values["vim.enable"]) != "true" || changes != 1 {
		t.Errorf("a wrong type: %+v, sleep %v", st, f.SleepAfter())
	}
}

// A file broken from the start leaves the daemon on its old file's copy,
// and says the file was never read.
func TestBrokenFromTheStart(t *testing.T) {
	path, old := userFile(t), newOld()
	old.sleep, old.moved = 2*time.Hour, true
	testcheck.Write(t, path, "{,}")
	f := Open(path, old)
	st, _ := f.State()
	if st.Read || !st.Text.Broken || f.SleepAfter() != 2*time.Hour || old.writes != 0 {
		t.Errorf("state %+v, sleep %v, %d old writes", st, f.SleepAfter(), old.writes)
	}
}

// An editor's save by a rename, and a User folder replaced whole, are
// seen: the path is read each time.
func TestLookSeesRenamesAndAReplacedFolder(t *testing.T) {
	path := userFile(t)
	f := Open(path, newOld())
	tmp := path + ".tmp"
	testcheck.Write(t, tmp, `{"vim.enable": true}`)
	testcheck.NoErr(t, os.Rename(tmp, path))
	f.Look()
	if st, _ := f.State(); string(st.Values["vim.enable"]) != "true" {
		t.Fatalf("after a rename: %+v", st)
	}
	dir := filepath.Dir(path)
	testcheck.NoErr(t, os.Rename(dir, dir+".old"))
	testcheck.Write(t, path, `{"vim.enable": false}`)
	f.Look()
	if st, _ := f.State(); string(st.Values["vim.enable"]) != "false" {
		t.Errorf("after the folder was replaced: %+v", st)
	}
}

// A file linked from dotfiles is read through the link, and an edit
// writes where it leads.
func TestALinkedFile(t *testing.T) {
	dir := t.TempDir()
	target, path := filepath.Join(dir, "dotfiles", "nushi.json"), filepath.Join(dir, "User", "settings.json")
	testcheck.Write(t, target, "{\n  \"vim.enable\": true\n}\n")
	testcheck.Link(t, target, path)
	f := Open(path, newOld())
	if st, _ := f.State(); string(st.Values["vim.enable"]) != "true" {
		t.Fatalf("read: %+v", st)
	}
	if _, err := f.Edit([]Change{{ID: "terminal.fontSize", Value: json.RawMessage(`14`)}}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, target); got != "{\n  \"vim.enable\": true,\n  \"terminal.fontSize\": 14\n}\n" {
		t.Errorf("the target: %q", got)
	}
	if fi, _ := os.Lstat(path); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
}

// An older app's SetSettings lands in the file, a default as no key, and
// in the old file's copy.
func TestChangeSettingsFromAnOlderApp(t *testing.T) {
	path, old := userFile(t), newOld()
	f := Open(path, old)
	sleep, debug, keep := 2*time.Hour, false, false
	testcheck.NoErr(t, f.ChangeSettings(model.SettingsChange{SleepAfter: &sleep, DebugLog: &debug, KeepTranscripts: &keep}))
	if got := read(t, path); got != "{\n  \"chats.sleepAfterMinutes\": 120,\n  \"history.keepTranscripts\": false\n}\n" {
		t.Errorf("the file: %q", got)
	}
	if f.SleepAfter() != sleep || f.KeepTranscripts() || old.SleepAfter() != sleep || old.KeepTranscripts() {
		t.Errorf("in force %v %v, old %v %v", f.SleepAfter(), f.KeepTranscripts(), old.SleepAfter(), old.KeepTranscripts())
	}
	testcheck.NoErr(t, f.SetCheckUpdates(false))
	if f.CheckUpdates() || old.CheckUpdates() {
		t.Error("check updates")
	}
}

// An edit of nothing makes a missing file, empty, for the user's editor
// to open; one that is there is left as it is.
func TestAnEmptyEditMakesTheFile(t *testing.T) {
	path := userFile(t)
	f := Open(path, newOld())
	st, err := f.Edit(nil)
	if err != nil || st.Text.Missing || read(t, path) != "{}\n" {
		t.Fatalf("%+v, %v", st, err)
	}
	testcheck.Write(t, path, "// mine\n{}\n")
	if _, err := f.Edit(nil); err != nil || read(t, path) != "// mine\n{}\n" {
		t.Errorf("written over: %v", err)
	}
}

// A file that is there but can't be read (a folder in its place, too
// large) keeps the last good values, with a problem that says why and
// has no line; an edit is refused in the same words, without a path.
func TestUnreadable(t *testing.T) {
	path := userFile(t)
	testcheck.Write(t, path, `{"vim.enable": true}`)
	f := Open(path, newOld())
	testcheck.NoErr(t, os.Remove(path))
	testcheck.NoErr(t, os.Mkdir(path, 0o700))
	f.Look()
	st, _ := f.State()
	want := []Problem{{Kind: Unreadable, Reason: "it isn't a plain file"}}
	if !st.Text.Broken || st.Text.Line() != 0 || !reflect.DeepEqual(st.Text.Problems, want) || string(st.Values["vim.enable"]) != "true" {
		t.Errorf("a folder: %+v", st)
	}
	_, err := f.Edit([]Change{{ID: "vim.enable", Value: json.RawMessage(`false`)}})
	if !errors.As(err, new(UnreadableError)) || err.Error() != "settings.json can't be read (it isn't a plain file), so it wasn't changed" {
		t.Errorf("an edit: %v", err)
	}
	testcheck.NoErr(t, os.Remove(path))
	testcheck.Write(t, path, "{\"vim.enable\": \""+strings.Repeat("x", maxText)+"\"}")
	f.Look()
	if st, _ := f.State(); !st.Text.Broken || st.Text.Problems[0].Reason != "it's larger than 1 MiB" {
		t.Errorf("too large: %+v", st.Text.Problems)
	}
}

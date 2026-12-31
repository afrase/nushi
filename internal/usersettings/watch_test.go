package usersettings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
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
	chats              bool
	days, writes       int
	moved              bool
}

func newOld() *oldFile { return &oldFile{sleep: 30 * time.Minute, check: true, chats: true} }

func (o *oldFile) SleepAfter() time.Duration { o.mu.Lock(); defer o.mu.Unlock(); return o.sleep }
func (o *oldFile) DebugLog() bool            { o.mu.Lock(); defer o.mu.Unlock(); return o.debug }
func (o *oldFile) KeepTranscripts() bool     { o.mu.Lock(); defer o.mu.Unlock(); return !o.drop }
func (o *oldFile) TranscriptDays() int       { o.mu.Lock(); defer o.mu.Unlock(); return o.days }
func (o *oldFile) CheckUpdates() bool        { o.mu.Lock(); defer o.mu.Unlock(); return o.check }
func (o *oldFile) AgentsMessageChats() bool  { o.mu.Lock(); defer o.mu.Unlock(); return o.chats }
func (o *oldFile) Moved() (bool, error)      { o.mu.Lock(); defer o.mu.Unlock(); return o.moved, nil }
func (o *oldFile) SetMoved() error           { o.mu.Lock(); defer o.mu.Unlock(); o.moved = true; return nil }

// downgrade is a release before the settings file writing the old file:
// its values changed by change; the mark, kept apart, stays.
func (o *oldFile) downgrade(change func(o *oldFile)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	change(o)
}

func (o *oldFile) ChangeSettings(c model.SettingsChange) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.writes++
	o.sleep, o.debug, o.drop, o.days, o.check = *c.SleepAfter, *c.DebugLog, !*c.KeepTranscripts, *c.TranscriptDays, *c.CheckUpdates
	if c.AgentsMessageChats != nil {
		o.chats = *c.AgentsMessageChats
	}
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

// What the file sets for Deshi is read as it is now, its defaults otherwise.
func TestDeshisSettings(t *testing.T) {
	path := userFile(t)
	f := Open(path, newOld())
	if f.DeshiPrompt() != "" || f.DeshiInstructions() != "" || !f.DeshiModelsDev() {
		t.Errorf("at first: %q, %q, %v", f.DeshiPrompt(), f.DeshiInstructions(), f.DeshiModelsDev())
	}
	if !f.DeshiProjectInstructions() {
		t.Error("missing project instructions by default")
	}
	if f.DeshiPruneContext() {
		t.Error("the model can prune without permission")
	}
	testcheck.Write(t, path, `{"deshi.prompt": "You bake.", "deshi.instructions": "Use rye.", "deshi.modelsDev": false, "deshi.pruneContext": true, "deshi.projectInstructions": false}`)
	f.Look()
	if f.DeshiProjectInstructions() {
		t.Error("the setting didn't disable project instructions")
	}
	if !f.DeshiPruneContext() {
		t.Error("the setting didn't enable pruning")
	}
	if f.DeshiPrompt() != "You bake." || f.DeshiInstructions() != "Use rye." || f.DeshiModelsDev() {
		t.Errorf("then: %q, %q, %v", f.DeshiPrompt(), f.DeshiInstructions(), f.DeshiModelsDev())
	}
}

// No model makes titles until the user turns them on and picks one, whose
// name keeps its own slashes.
func TestTitleMaker(t *testing.T) {
	path := userFile(t)
	f := Open(path, newOld())
	for _, tc := range []struct{ text, agent, model string }{
		{`{}`, "", ""},
		{`{"chats.titleModel": "deshi/oven/rye-1"}`, "", ""},
		{`{"chats.generateTitles": true}`, "", ""},
		{`{"chats.generateTitles": true, "chats.titleModel": null}`, "", ""},
		{`{"chats.generateTitles": true, "chats.titleModel": "deshi"}`, "deshi", ""},
		{`{"chats.generateTitles": true, "chats.titleModel": "deshi/oven/bakers/rye-1"}`, "deshi", "oven/bakers/rye-1"},
		{`{"chats.generateTitles": false, "chats.titleModel": "deshi/oven/rye-1"}`, "", ""},
	} {
		testcheck.Write(t, path, tc.text)
		f.Look()
		if agent, model := f.TitleMaker(); agent != tc.agent || model != tc.model {
			t.Errorf("%s: %q of %q", tc.text, model, agent)
		}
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
	if st, _ := f.State(); st.Text.Broken || st.Version != 1 {
		t.Fatalf("a newly broken text made known at its first look: %+v", st)
	}
	f.Look() // read the same: it counts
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
	check := false
	testcheck.NoErr(t, f.ChangeSettings(model.SettingsChange{CheckUpdates: &check}))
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
	f.Look() // newly broken: the second look makes it known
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

// Changes made by a release before the settings file, after a downgrade,
// are not read back: the next start keeps the file as it is, and
// writes its values over the old file's copy.
func TestADowngradesChangesAreReplaced(t *testing.T) {
	path, old := userFile(t), newOld()
	old.sleep, old.debug = time.Hour, true
	Open(path, old)
	const mine = "{\n  // mine\n  \"chats.sleepAfterMinutes\": 60,\n  \"history.deleteCopiesAfterDays\": 90\n}\n"
	testcheck.Write(t, path, mine) // debug lines taken out by hand
	Open(path, old)
	if old.TranscriptDays() != 90 || old.DebugLog() {
		t.Fatalf("copied: %d days, debug %v", old.TranscriptDays(), old.DebugLog())
	}
	old.downgrade(func(o *oldFile) { o.sleep, o.debug, o.days = 90*time.Minute, true, 0 })
	f := Open(path, old)
	if got := read(t, path); got != mine {
		t.Errorf("the file after a downgrade: %q", got)
	}
	if f.SleepAfter() != time.Hour || f.DebugLog() || f.TranscriptDays() != 90 {
		t.Errorf("in force: %v %v %d", f.SleepAfter(), f.DebugLog(), f.TranscriptDays())
	}
	if old.SleepAfter() != time.Hour || old.DebugLog() || old.TranscriptDays() != 90 {
		t.Errorf("the old file: %v %v %d", old.SleepAfter(), old.DebugLog(), old.TranscriptDays())
	}
}

// A file that refuses the move leaves the old file as it is and its
// values in force, the file's laid over them: a read-only file, a link to
// a file not there yet, and one broken at start and fixed while the
// daemon runs, which the next good read moves into.
func TestARefusedMoveLosesNothing(t *testing.T) {
	check := func(name string, f *File, old *oldFile, sleep time.Duration) {
		t.Helper()
		if f.SleepAfter() != sleep || old.SleepAfter() != time.Hour || old.writes != 0 || moved(old) {
			t.Errorf("%s: sleep %v, old %v, %d old writes, moved %v", name, f.SleepAfter(), old.SleepAfter(), old.writes, moved(old))
		}
	}
	t.Run("read-only", func(t *testing.T) {
		path, old := userFile(t), newOld()
		old.sleep = time.Hour
		testcheck.Write(t, path, "{\"vim.enable\": true}\n")
		testcheck.NoErr(t, os.Chmod(path, 0o400))
		f := Open(path, old)
		check("read-only", f, old, time.Hour)
		if st, _ := f.State(); string(st.Values["vim.enable"]) != "true" {
			t.Errorf("the file's values: %+v", st.Values)
		}
		testcheck.NoErr(t, os.Chmod(path, 0o600))
		f = Open(path, old)
		if f.SleepAfter() != time.Hour || !moved(old) || !strings.Contains(read(t, path), "\"chats.sleepAfterMinutes\": 60") {
			t.Errorf("the next start: sleep %v, moved %v, %q", f.SleepAfter(), moved(old), read(t, path))
		}
	})
	t.Run("a link to nothing", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "User", "settings.json")
		testcheck.Link(t, filepath.Join(dir, "dotfiles", "nushi.json"), path)
		old := newOld()
		old.sleep = time.Hour
		check("a link to nothing", Open(path, old), old, time.Hour)
	})
	t.Run("broken, then fixed", func(t *testing.T) {
		path, old := userFile(t), newOld()
		old.sleep = time.Hour
		testcheck.Write(t, path, "{,}")
		f := Open(path, old)
		check("broken", f, old, time.Hour)
		testcheck.Write(t, path, "{\n  \"vim.enable\": true\n}\n")
		f.Look()
		if f.SleepAfter() != time.Hour || !moved(old) || read(t, path) != "{\n  \"vim.enable\": true,\n  \"chats.sleepAfterMinutes\": 60\n}\n" {
			t.Errorf("fixed: sleep %v, moved %v, %q", f.SleepAfter(), moved(old), read(t, path))
		}
	})
}

// A save caught halfway (an editor writing the file in place: empty
// for a moment, then half of it) is never made known: a newly broken
// text waits for the next look, and a good one read then replaces it.
func TestASaveCaughtHalfway(t *testing.T) {
	path, old := userFile(t), newOld()
	testcheck.Write(t, path, "{\"vim.enable\": true}")
	f := Open(path, old)
	_, next := f.State()
	testcheck.Write(t, path, "{\"vim.enable\": fa")
	f.Look()
	testcheck.Write(t, path, "{\"vim.enable\": false}")
	f.Look()
	st, _ := f.State()
	if st.Version != 2 || st.Text.Broken || string(st.Values["vim.enable"]) != "false" {
		t.Errorf("after the save: %+v", st)
	}
	select {
	case <-next:
	default:
		t.Error("the watcher wasn't told of the good save")
	}
	// Two broken texts one after the other: each waits its own next look.
	testcheck.Write(t, path, "{,")
	f.Look()
	testcheck.Write(t, path, "{,,")
	f.Look()
	if st, _ := f.State(); st.Text.Broken {
		t.Errorf("a different broken text made known at once: %+v", st)
	}
	f.Look()
	if st, _ := f.State(); !st.Text.Broken {
		t.Errorf("a broken text read twice: %+v", st)
	}
}

func moved(o *oldFile) bool { m, _ := o.Moved(); return m }

// A file emptied by a save caught halfway (an editor writing in place,
// as vim does through a link) isn't read as every setting reset: a text
// with no value after one with values waits for the next look, as a
// newly broken one does. A deliberate clear applies then; an edit that
// resets the last key applies at once.
func TestAnEmptiedFileWaitsALook(t *testing.T) {
	path, old := userFile(t), newOld()
	testcheck.Write(t, path, "{\n  \"logs.debugLines\": true,\n  \"chats.sleepAfterMinutes\": 90\n}\n")
	f := Open(path, old)
	changes := 0
	f.OnChange(func(_, _ map[string]json.RawMessage) { changes++ })
	testcheck.Write(t, path, "")
	f.Look()
	if !f.DebugLog() || f.SleepAfter() != 90*time.Minute || changes != 0 || old.SleepAfter() != 90*time.Minute {
		t.Errorf("caught halfway: debug %v, sleep %v, %d changes, old sleep %v", f.DebugLog(), f.SleepAfter(), changes, old.SleepAfter())
	}
	f.Look()
	if f.DebugLog() || f.SleepAfter() != 30*time.Minute || changes != 1 {
		t.Errorf("cleared: debug %v, sleep %v, %d changes", f.DebugLog(), f.SleepAfter(), changes)
	}
	testcheck.Write(t, path, "{\"vim.enable\": true}\n")
	f.Look()
	st, err := f.Edit([]Change{{ID: "vim.enable"}})
	if err != nil || len(st.Values) != 0 || read(t, path) != "{}\n" {
		t.Errorf("the last key reset: %v, %+v, %q", err, st.Values, read(t, path))
	}
}

// A file gone for a moment in a save by a rename (an editor moving it
// aside, then writing the new one) isn't read as every setting reset: a
// missing file after one with values waits for the next look. A file
// deleted for good applies then.
func TestAFileGoneInARenameWaitsALook(t *testing.T) {
	path, old := userFile(t), newOld()
	text := "{\n  \"logs.debugLines\": true,\n  \"chats.sleepAfterMinutes\": 90\n}\n"
	testcheck.Write(t, path, text)
	f := Open(path, old)
	changes := 0
	f.OnChange(func(_, _ map[string]json.RawMessage) { changes++ })
	testcheck.NoErr(t, os.Rename(path, path+"~"))
	f.Look()
	if !f.DebugLog() || f.SleepAfter() != 90*time.Minute || changes != 0 || old.SleepAfter() != 90*time.Minute {
		t.Errorf("caught halfway: debug %v, sleep %v, %d changes, old sleep %v", f.DebugLog(), f.SleepAfter(), changes, old.SleepAfter())
	}
	testcheck.Write(t, path, text)
	f.Look()
	if st, _ := f.State(); !f.DebugLog() || changes != 0 || st.Text.Missing {
		t.Errorf("saved: debug %v, %d changes, %+v", f.DebugLog(), changes, st.Text)
	}
	testcheck.NoErr(t, os.Remove(path))
	f.Look()
	f.Look()
	if f.DebugLog() || f.SleepAfter() != 30*time.Minute || changes != 1 {
		t.Errorf("deleted: debug %v, sleep %v, %d changes", f.DebugLog(), f.SleepAfter(), changes)
	}
}

// A look at a file whose text hasn't changed doesn't parse it again: a
// large file costs a read and a sum each second, not a parse.
func TestALookAtAnUnchangedFileDoesntParse(t *testing.T) {
	path := userFile(t)
	var b strings.Builder
	b.WriteString("{\n")
	for i := range 5000 {
		fmt.Fprintf(&b, "  \"mine.key%d\": [1, 2, 3, \"some text\"],\n", i)
	}
	b.WriteString("  \"vim.enable\": true\n}\n")
	testcheck.Write(t, path, b.String())
	f := Open(path, newOld())
	if allocs := testing.AllocsPerRun(3, f.Look); allocs > 50 {
		t.Errorf("a look at an unchanged file: %v allocations", allocs)
	}
	if st, _ := f.State(); st.Version != 1 || string(st.Values["vim.enable"]) != "true" {
		t.Errorf("state %+v", st.Values)
	}
}

// The log says a broken file's line and kind, never text from it: a
// value pasted without quotes may be a token.
func TestTheLogKeepsTheFilesTextOut(t *testing.T) {
	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	path := userFile(t)
	testcheck.Write(t, path, "{\n  \"fonts.code\": pastedsecretword\n}\n")
	Open(path, newOld())
	if !strings.Contains(log.String(), "line=2") || !strings.Contains(log.String(), "kind=syntax") || strings.Contains(log.String(), "pastedsecretword") {
		t.Errorf("logged %q", log.String())
	}
}

// A save in place caught emptied by an edit's own read (the file
// truncated, its text not yet written) is left to the looks: the values
// in force stay, and nothing is heard, even when the next look falls
// inside the same save, until the save's text is read. Taken at once, or
// confirmed by that look, each owned switch would be heard off, then on
// again at the save's text (remote access dropping its link). A refused
// SaveText's read of another's emptied save waits the same way.
func TestAnEditsReadOfAnEmptiedSaveWaits(t *testing.T) {
	path, old := userFile(t), newOld()
	saved := "{\n  // mine\n  \"remote.enable\": true,\n  \"assistant.offers\": true\n}\n"
	testcheck.Write(t, path, "{\n  \"remote.enable\": true\n}\n")
	f := Open(path, old)
	var heard []string
	f.OnChange(func(was, now map[string]json.RawMessage) {
		if Changed(was, now, RemoteOn) {
			heard = append(heard, strconv.FormatBool(Bool(now, RemoteOn)))
		}
	})
	check := func(when string) {
		t.Helper()
		if len(heard) != 0 || !Bool(f.values(), RemoteOn) {
			t.Errorf("%s: heard %v, remote %v", when, heard, Bool(f.values(), RemoteOn))
		}
	}
	f.wrote = func() { testcheck.Write(t, path, "") }
	if _, err := f.Edit([]Change{{ID: Offers, Value: json.RawMessage("false")}}); err != nil {
		t.Fatal(err)
	}
	check("the edit's read of an emptied save")
	f.wrote = nil
	f.Look()
	check("a look inside the same save")
	testcheck.Write(t, path, saved)
	f.Look()
	check("the save read")
	if !Bool(f.values(), Offers) {
		t.Errorf("offers off after the save: %v", f.values())
	}

	testcheck.Write(t, path, "")
	if _, err := f.SaveText([]byte("{}"), "stale"); !errors.As(err, new(ChangedError)) {
		t.Fatalf("a stale save: %v", err)
	}
	f.Look()
	check("a refused SaveText's read and a look of an emptied save")
}

// A save made between an edit's write and its read, back to the key's
// value before the edit, is heard as the key changing from the edit's
// value to the file's: the service whose value the edit wrote takes the
// file's again. A read that catches the save halfway (broken) waits for
// the next good one; an edit read back as written is heard once.
func TestASaveBetweenAnEditsWriteAndRead(t *testing.T) {
	path, old := userFile(t), newOld()
	f := Open(path, old)
	var heard []string
	f.OnChange(func(was, now map[string]json.RawMessage) {
		if Changed(was, now, Offers) {
			heard = append(heard, strconv.FormatBool(Bool(now, Offers)))
		}
	})
	edit := func(on string) {
		t.Helper()
		if _, err := f.Edit([]Change{{ID: Offers, Value: json.RawMessage(on)}}); err != nil {
			t.Fatal(err)
		}
	}
	saved := "{\n  // mine\n  \"assistant.offers\": true\n}\n"
	f.wrote = func() { testcheck.Write(t, path, saved) }
	edit("false")
	if !reflect.DeepEqual(heard, []string{"true"}) || !Bool(f.values(), Offers) {
		t.Errorf("heard %v, want the file's true after the edit's false", heard)
	}

	heard = nil
	f.wrote = func() { testcheck.Write(t, path, "{\n  \"assistant.offers\": ") }
	edit("false")
	if len(heard) != 0 {
		t.Errorf("heard %v from a save caught halfway", heard)
	}
	f.wrote = nil
	testcheck.Write(t, path, saved)
	f.Look()
	if !reflect.DeepEqual(heard, []string{"true"}) {
		t.Errorf("heard %v at the save's good read, want true", heard)
	}

	heard = nil
	edit("false")
	f.Look()
	if !reflect.DeepEqual(heard, []string{"false"}) {
		t.Errorf("heard %v from an edit read back, want false once", heard)
	}
}

package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/usersettings"
)

// Every daemon setting has its entry in the one list of settings, under
// its key in settings.json and with its default, and every daemon entry
// of the list is one of them: a setting added on one side only fails.
func TestDaemonSettingsAreListed(t *testing.T) {
	var keys []string
	for f := range reflect.TypeFor[settings]().Fields() {
		if f.Name != "MovedToUser" { // the move's mark, no setting
			keys = append(keys, strings.Split(f.Tag.Get("json"), ",")[0])
		}
	}
	var listed []string
	for _, s := range usersettings.List() {
		if s.Program == usersettings.Daemon {
			listed = append(listed, s.Old)
		}
	}
	slices.Sort(keys)
	slices.Sort(listed)
	if !slices.Equal(keys, listed) {
		t.Fatalf("settings.json's keys %v, the list's daemon settings %v", keys, listed)
	}
	s := New(t.TempDir())
	defaults := map[string]any{
		"sleepAfterMinutes": int(s.SleepAfter() / time.Minute), "debugLog": s.DebugLog(),
		"keepTranscripts": s.KeepTranscripts(), "transcriptDays": s.TranscriptDays(), "checkUpdates": s.CheckUpdates(),
	}
	for _, e := range usersettings.List() {
		if e.Program != usersettings.Daemon {
			continue
		}
		b, _ := json.Marshal(defaults[e.Old])
		if !e.IsDefault(b) {
			t.Errorf("%s: the daemon's default is %s, the list's %s", e.ID, b, e.Default)
		}
	}
}

// A data folder as the last stable release leaves it (invented values):
// its changed settings move into User/settings.json once, nothing is
// lost, and its own settings.json still reads the same, so going back
// to that release keeps them; after a hand edit, the old file follows.
func TestMoveFromAStableDataFolder(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "settings.json")
	testcheck.Write(t, old, `{"sleepAfterMinutes": 60, "debugLog": true, "keepTranscripts": false, "transcriptDays": 90, "checkUpdates": true}`)
	testcheck.Write(t, filepath.Join(dir, "app.json"), `{"theme": "tokyo-night", "panes": {"sidebar": 280}}`)
	user := filepath.Join(dir, "User", "settings.json")
	f := usersettings.Open(user, New(dir))
	b, _ := os.ReadFile(user)
	if string(b) != "{\n  \"chats.sleepAfterMinutes\": 60,\n  \"history.deleteCopiesAfterDays\": 90,\n  \"history.keepTranscripts\": false,\n  \"logs.debugLines\": true\n}\n" {
		t.Errorf("moved: %q", b)
	}
	if f.SleepAfter() != time.Hour || !f.DebugLog() || f.KeepTranscripts() || f.TranscriptDays() != 90 || !f.CheckUpdates() {
		t.Error("the settings in force")
	}
	// The stable release's own reading of its file.
	var stable struct {
		SleepAfterMinutes *int  `json:"sleepAfterMinutes"`
		DebugLog          bool  `json:"debugLog"`
		KeepTranscripts   *bool `json:"keepTranscripts"`
		TranscriptDays    int   `json:"transcriptDays"`
	}
	b, _ = os.ReadFile(old)
	if err := json.Unmarshal(b, &stable); err != nil || *stable.SleepAfterMinutes != 60 || !stable.DebugLog || *stable.KeepTranscripts || stable.TranscriptDays != 90 {
		t.Errorf("the old file reads %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "app.json")); string(b) != `{"theme": "tokyo-night", "panes": {"sidebar": 280}}` {
		t.Errorf("app.json, the app's, touched: %s", b)
	}
	testcheck.Write(t, user, "{\n  // shorter\n  \"chats.sleepAfterMinutes\": 15\n}\n")
	f.Look()
	if s := New(dir); s.SleepAfter() != 15*time.Minute || s.DebugLog() || !s.KeepTranscripts() || !marked(s) {
		t.Errorf("the old file after a hand edit: %v %v %v", s.SleepAfter(), s.DebugLog(), s.KeepTranscripts())
	}
	// Started again: nothing moves twice.
	usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != "{\n  // shorter\n  \"chats.sleepAfterMinutes\": 15\n}\n" {
		t.Errorf("moved again: %q", b)
	}
	// Back to the stable release, which writes its file whole, without the
	// mark: sleep after 90 minutes, debug lines on, copies kept again. The
	// next start of this one takes what it changed, and keeps the rest.
	testcheck.Write(t, old, `{"sleepAfterMinutes": 90, "debugLog": true}`)
	f = usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != "{\n  // shorter\n  \"chats.sleepAfterMinutes\": 90,\n  \"logs.debugLines\": true\n}\n" {
		t.Errorf("after the stable release's write: %q", b)
	}
	if f.SleepAfter() != 90*time.Minute || !f.DebugLog() || !f.KeepTranscripts() || !marked(New(dir)) {
		t.Error("the settings in force after going back and forth")
	}
}

// mine is a settings file after the move of {sleepAfterMinutes: 60,
// debugLog: true} and a hand edit (invented values).
const mine = "{\n  // mine\n  \"chats.sleepAfterMinutes\": 60,\n  \"logs.debugLines\": true,\n  \"vim.enable\": true\n}\n"

// movedFolder is a data folder whose old settings.json has been moved
// into User/settings.json, which then got a hand edit: the folder, and
// the settings file's path.
func movedFolder(t *testing.T) (dir, user string) {
	t.Helper()
	dir = t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "settings.json"), `{"sleepAfterMinutes": 60, "debugLog": true}`)
	user = filepath.Join(dir, "User", "settings.json")
	usersettings.Open(user, New(dir))
	testcheck.Write(t, user, mine)
	usersettings.Open(user, New(dir))
	if !marked(New(dir)) {
		t.Fatal("not moved")
	}
	return dir, user
}

// An old settings.json damaged and set aside isn't read as a downgrade
// that reset every setting: the settings file keeps its values, and the
// old file is written again from them, marked.
func TestADamagedOldFileResetsNothing(t *testing.T) {
	dir, user := movedFolder(t)
	old := filepath.Join(dir, "settings.json")
	testcheck.Write(t, old, `{"sleepAfterMinutes": 6`)
	f := usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != mine {
		t.Errorf("the settings file: %q", b)
	}
	if f.SleepAfter() != time.Hour || !f.DebugLog() {
		t.Errorf("in force: %v %v", f.SleepAfter(), f.DebugLog())
	}
	if s := New(dir); s.SleepAfter() != time.Hour || !s.DebugLog() || !marked(s) {
		t.Errorf("the old file written again: %v %v, moved %v", s.SleepAfter(), s.DebugLog(), marked(s))
	}
	usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != mine {
		t.Errorf("the next start: %q", b)
	}
}

// A damaged settings-copied.json, after a downgrade dropped the mark,
// isn't read as a first move: what the stable release changed is told
// from the settings file's values, and written over them.
func TestADamagedCopyRecordAfterADowngrade(t *testing.T) {
	dir, user := movedFolder(t)
	testcheck.Write(t, filepath.Join(dir, "settings-copied.json"), `{"values": {`)
	testcheck.Write(t, filepath.Join(dir, "settings.json"), `{"sleepAfterMinutes": 90}`)
	f := usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != "{\n  // mine\n  \"chats.sleepAfterMinutes\": 90,\n  \"vim.enable\": true\n}\n" {
		t.Errorf("the settings file: %q", b)
	}
	if f.SleepAfter() != 90*time.Minute || f.DebugLog() || !marked(New(dir)) {
		t.Errorf("in force: %v %v", f.SleepAfter(), f.DebugLog())
	}
}

// marked says the store's settings.json has the move's mark, read well.
func marked(s *Store) bool {
	m, err := s.Moved()
	return m && err == nil
}

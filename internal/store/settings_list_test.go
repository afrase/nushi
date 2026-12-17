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
		keys = append(keys, strings.Split(f.Tag.Get("json"), ",")[0])
	}
	var listed []string
	for _, s := range usersettings.List() {
		if s.OwnOld() {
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
		"agentsMessageChats": s.AgentsMessageChats(),
	}
	for _, e := range usersettings.List() {
		if !e.OwnOld() {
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
}

// stableSettings is settings.json as v0.67.0, the last stable release,
// reads and writes it (git show v0.67.0:internal/store/settings.go).
type stableSettings struct {
	SleepAfterMinutes *int            `json:"sleepAfterMinutes,omitempty"`
	DebugLog          bool            `json:"debugLog,omitempty"`
	KeepTranscripts   *bool           `json:"keepTranscripts,omitempty"`
	TranscriptDays    int             `json:"transcriptDays,omitempty"`
	CheckUpdates      *bool           `json:"checkUpdates,omitempty"`
	GoAgents          map[string]bool `json:"goAgents,omitempty"`
}

// stableChange changes settings.json as v0.67.0 does: read (a key it
// doesn't know dropped), changed, its goAgents set, written whole.
func stableChange(t *testing.T, dir string, change func(*stableSettings)) {
	t.Helper()
	path := filepath.Join(dir, "settings.json")
	var set stableSettings
	if _, err := readJSON(path, &set); err != nil {
		t.Fatal(err)
	}
	change(&set)
	set.GoAgents = map[string]bool{"codex": true}
	testcheck.NoErr(t, writeJSON(path, set))
}

// A downgrade to the stable release, its settings changed there, then
// the upgrade again: the settings file is as it was, the move doesn't
// run again (a key taken out by hand stays out), and the old file is
// written again from the settings file's values.
func TestADowngradeThenAnUpgrade(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "settings.json"), `{"sleepAfterMinutes": 60, "debugLog": true}`)
	user := filepath.Join(dir, "User", "settings.json")
	usersettings.Open(user, New(dir))
	const mine = "{\n  // mine, debug lines taken out\n  \"chats.sleepAfterMinutes\": 60,\n  \"vim.enable\": true\n}\n"
	testcheck.Write(t, user, mine)
	usersettings.Open(user, New(dir))
	stableChange(t, dir, func(s *stableSettings) {
		s.SleepAfterMinutes, s.DebugLog, s.TranscriptDays = new(90), true, 7
	})
	f := usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != mine {
		t.Errorf("the settings file after the upgrade: %q", b)
	}
	if f.SleepAfter() != time.Hour || f.DebugLog() || f.TranscriptDays() != 0 || !marked(New(dir)) {
		t.Errorf("in force: %v %v %d", f.SleepAfter(), f.DebugLog(), f.TranscriptDays())
	}
	if s := New(dir); s.SleepAfter() != time.Hour || s.DebugLog() || s.TranscriptDays() != 0 {
		t.Errorf("the old file: %v %v %d", s.SleepAfter(), s.DebugLog(), s.TranscriptDays())
	}
	usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != mine {
		t.Errorf("the next start: %q", b)
	}
}

// marked says the move's mark is there.
func marked(s *Store) bool {
	m, err := s.Moved()
	return m && err == nil
}

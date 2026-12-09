package store

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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

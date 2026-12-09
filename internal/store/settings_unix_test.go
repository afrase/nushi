//go:build unix

package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/usersettings"
)

// An old settings.json that can't be read isn't read as a downgrade that
// reset every setting, and nothing is recorded from it: the settings
// file keeps its values, and once the old file reads again they are
// still the ones in force.
func TestAnUnreadableOldFileResetsNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 000")
	}
	dir, user := movedFolder(t)
	old := filepath.Join(dir, "settings.json")
	testcheck.NoErr(t, os.Chmod(old, 0))
	f := usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != mine {
		t.Errorf("the settings file: %q", b)
	}
	if f.SleepAfter() != time.Hour || !f.DebugLog() {
		t.Errorf("in force: %v %v", f.SleepAfter(), f.DebugLog())
	}
	testcheck.NoErr(t, os.Chmod(old, 0o600))
	f = usersettings.Open(user, New(dir))
	if b, _ := os.ReadFile(user); string(b) != mine {
		t.Errorf("once it reads again: %q", b)
	}
	if f.SleepAfter() != time.Hour || !f.DebugLog() {
		t.Errorf("in force once it reads again: %v %v", f.SleepAfter(), f.DebugLog())
	}
}

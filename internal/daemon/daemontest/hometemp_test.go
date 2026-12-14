package daemontest

import (
	"os"
	"path/filepath"
	"testing"
)

// A test daemon's assistant keeps its home in the data folder unless
// the test gives a user's home, which must be in the temp folder.
func TestTheUserHomeIsTheTestsOwn(t *testing.T) {
	if got := (&Leaves{}).Assistant().UserHome; got != "" {
		t.Errorf("by default: %q", got)
	}
	home := t.TempDir()
	if got := (&Leaves{UserHome: home}).Assistant().UserHome; got != home {
		t.Errorf("a temp home: %q", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("a home outside the temp folder was taken")
		}
	}()
	(&Leaves{UserHome: filepath.Join(filepath.Dir(filepath.Clean(os.TempDir())), "elsewhere")}).Assistant()
}

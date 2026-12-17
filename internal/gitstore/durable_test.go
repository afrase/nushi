package gitstore

import (
	"strings"
	"testing"
)

func TestTheStoresGitSyncsWhatItWrites(t *testing.T) {
	needGit(t)
	// This test binary keeps atomicfile's fsyncs, as the daemon does.
	s, _, _ := open(t, t.TempDir())
	for key, want := range map[string]string{"core.fsync": "all", "core.fsyncMethod": "batch"} {
		if got, err := s.read(t.Context(), "config", "--get", key); err != nil || strings.TrimSpace(string(got)) != want {
			t.Errorf("the store's %s is %q (%v), want %q", key, got, err, want)
		}
	}
}

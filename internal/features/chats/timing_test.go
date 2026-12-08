package chats

import (
	"testing"

	"github.com/afrase/nushi/internal/agentproc"
)

// A bridge ends the program it runs (agentproc.StopGrace) before the
// daemon's own wait for the bridge is over, so it stops that program
// itself, gently if it can, and its last line isn't cut by the kill of
// its process group.
func TestABridgesGraceIsInsideTheStopGrace(t *testing.T) {
	if g, stop := agentproc.StopGrace, (Timing{}).stopGrace(); g >= stop {
		t.Errorf("a bridge's grace %s isn't under the daemon's %s", g, stop)
	}
}

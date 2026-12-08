package chats

import (
	"testing"

	"github.com/afrase/nushi/internal/agentproc"
)

// The daemon's wait for a stopping agent is agentproc.DaemonStopGrace,
// which the bridges' tests hold them to (acptest.BridgeLifecycle), and a
// bridge ends the program it runs (agentproc.StopGrace) before it is
// over, so it stops that program itself, gently if it can, and its last
// line isn't cut by the kill of its process group.
func TestABridgesGraceIsInsideTheStopGrace(t *testing.T) {
	if stop := (Timing{}).stopGrace(); stop != agentproc.DaemonStopGrace {
		t.Errorf("the daemon's wait %s isn't agentproc.DaemonStopGrace's %s", stop, agentproc.DaemonStopGrace)
	}
	if g := agentproc.StopGrace; g >= agentproc.DaemonStopGrace {
		t.Errorf("a bridge's grace %s isn't under the daemon's %s", g, agentproc.DaemonStopGrace)
	}
}

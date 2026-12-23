package e2e

import (
	"testing"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// A Freehand chat shows how full its context is, which the bridge reads
// from Freehand's session files (its ACP says nothing of it), by the time
// each turn has ended.
func TestAFreehandChatsContext(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "fhbridge", Folder: t.TempDir()})
	for i, said := range []string{"rye", "spelt"} {
		a.say(id, said)
		if u := a.get(id).GetUsage(); u.GetContextUsed() != int64(100*(i+1)) || u.GetContextSize() != 8000 {
			t.Errorf("context after %q = %d of %d, want %d of 8000", said, u.GetContextUsed(), u.GetContextSize(), 100*(i+1))
		}
	}
}

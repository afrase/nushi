package freehand

import (
	"io"
	"testing"

	"github.com/afrase/nushi/internal/acptest"
)

// The bridges' lifecycle (acptest.BridgeLifecycle), on a fake `freehand
// acp` in the test's process. Freehand's bridge is a proxy: its Stops go
// on to Freehand as they come, so nothing counts what reached it.
func TestBridgeLifecycle(t *testing.T) {
	acptest.BridgeLifecycle(t, func(t *testing.T) acptest.Bridge {
		t.Helper()
		home := t.TempDir()
		fake := newFakeFreehand(home)
		fake.waiting = make(chan string)
		return acptest.Bridge{
			Serve: func(in io.Reader, out, errOut io.Writer) {
				Serve(in, out, Config{Home: home, ErrOut: errOut, StartChild: fakeChild(t, fake)})
			},
			Wait: "wait", Waiting: fake.waiting,
			Packages: []string{"github.com/afrase/nushi/internal/freehand"},
		}
	})
}

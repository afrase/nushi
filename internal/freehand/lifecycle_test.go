package freehand

import (
	"context"
	"io"
	"testing"

	"github.com/afrase/nushi/internal/acptest"
)

// The bridges' lifecycle (acptest.BridgeLifecycle), on a fake `freehand
// acp` in the test's process. Freehand's bridge is a proxy: its Stops go
// on to Freehand as they come, so nothing counts what reached it. A
// models fetch is under way whenever the client leaves, which Serve must
// cancel and wait for (stopModels): it once outlived Serve and wrote to
// its stderr after. The fake gives its own options, so no session/new
// waits for the fetch.
func TestBridgeLifecycle(t *testing.T) {
	acptest.BridgeLifecycle(t, func(t *testing.T) acptest.Bridge {
		t.Helper()
		home := t.TempDir()
		fake := newFakeFreehand(home)
		fake.waiting, fake.native = make(chan string), true
		child, die := fakeChild(t, fake)
		return acptest.Bridge{
			Serve: func(in io.Reader, out, errOut io.Writer) {
				Serve(in, out, Config{Home: home, ErrOut: errOut, StartChild: child, ListModels: fetching})
			},
			Wait: "wait", Waiting: fake.waiting, Die: die,
			Packages: []string{"github.com/afrase/nushi/internal/freehand"},
		}
	})
}

// fetching is a models fetch that ends only once it is cancelled.
func fetching(ctx context.Context) ([]modelEntry, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

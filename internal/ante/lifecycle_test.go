package ante

import (
	"io"
	"testing"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/ante/antetest"
)

// The bridges' lifecycle (acptest.BridgeLifecycle), on fake hosts in the
// test's process.
func TestBridgeLifecycle(t *testing.T) {
	acptest.BridgeLifecycle(t, func(t *testing.T) acptest.Bridge {
		t.Helper()
		store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string)}
		spawn := func(string) (agentproc.Program, error) { //nolint:unparam // a Spawn, which can fail
			inR, inW := io.Pipe()
			outR, outW := io.Pipe()
			go func() { store.Serve(inR, outW); _ = outW.Close() }()
			return agentproc.Program{In: inW, Out: outR, Kill: func() { _, _ = inR.Close(), outW.Close() }}, nil
		}
		cat := newFakeCatalog(storedProviders...)
		return acptest.Bridge{
			Serve: func(in io.Reader, out, errOut io.Writer) {
				Serve(in, out, Config{Spawn: spawn, Home: store.Home, Version: "0.2.14", Catalog: cat.read, Stored: cat.readStored, ErrOut: errOut})
			},
			Wait: "wait", Waiting: store.Waiting, Sent: store.Interrupts,
			Packages: []string{"github.com/afrase/nushi/internal/ante"},
		}
	})
}

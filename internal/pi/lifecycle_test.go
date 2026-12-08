package pi

import (
	"io"
	"sync"
	"testing"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/pi/pitest"
)

// The bridges' lifecycle (acptest.BridgeLifecycle), for each flavor on
// fake pis in the test's process.
func TestBridgeLifecycle(t *testing.T) {
	for _, f := range []Flavor{Pi, PiG} {
		t.Run(f.Name, func(t *testing.T) {
			acptest.BridgeLifecycle(t, func(t *testing.T) acptest.Bridge {
				t.Helper()
				store := &pitest.Store{Sessions: t.TempDir(), Waiting: make(chan string)}
				var mu sync.Mutex
				var kills []func()
				spawn := func(cwd string, args ...string) (agentproc.Program, error) { //nolint:unparam // a Spawn, which can fail
					inR, inW := io.Pipe()
					outR, outW := io.Pipe()
					go func() { store.Serve(inR, outW, cwd, args); _ = outW.Close() }()
					kill := func() { _, _ = inR.Close(), outW.Close() }
					mu.Lock()
					kills = append(kills, kill)
					mu.Unlock()
					return agentproc.Program{In: inW, Out: outR, Kill: kill}, nil
				}
				return acptest.Bridge{
					Serve: func(in io.Reader, out, errOut io.Writer) {
						Serve(in, out, Config{Flavor: f, Spawn: spawn, Dirs: Dirs{Sessions: store.Sessions}, Version: f.Version, ErrOut: errOut})
					},
					Wait: "wait", Waiting: store.Waiting, Sent: store.Aborts,
					Die: func() {
						mu.Lock()
						defer mu.Unlock()
						for _, kill := range kills {
							kill()
						}
					},
					Packages: []string{"github.com/afrase/nushi/internal/pi"},
				}
			})
		})
	}
}

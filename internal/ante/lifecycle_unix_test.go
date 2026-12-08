//go:build unix

package ante

import (
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/ante/antetest"
)

// TestMain runs a copy of the test binary as a stubborn `ante serve
// --stdio` when asked (NUSHI_FAKE_ANTE: its home): the fake host, which
// writes a file named for its pid in NUSHI_FAKE_ANTE_PIDS and, once it
// has said goodbye, neither exits nor heeds SIGTERM, as a host busy in a
// tool might not.
func TestMain(m *testing.M) {
	home := os.Getenv("NUSHI_FAKE_ANTE")
	if home == "" {
		m.Run()
		return
	}
	signal.Ignore(syscall.SIGTERM)
	_ = os.WriteFile(filepath.Join(os.Getenv("NUSHI_FAKE_ANTE_PIDS"), strconv.Itoa(os.Getpid())), nil, 0o600)
	(&antetest.Store{Home: home}).Serve(os.Stdin, os.Stdout)
	for {
		time.Sleep(time.Hour) // until killed (a select{} would end it as a deadlock)
	}
}

// The bridges' lifecycle (acptest.BridgeLifecycle) on stubborn hosts of
// their own, each a process the bridge starts as it starts Ante's
// (bridged: agentproc, in the bridge's process group): none outlives the
// bridge, though none ends on Shutdown or SIGTERM, as the bridge kills
// each after its grace.
func TestBridgeLifecycleOnPrograms(t *testing.T) {
	grace := stopGrace
	t.Cleanup(func() { stopGrace = grace })
	stopGrace = 200 * time.Millisecond
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	acptest.BridgeLifecycle(t, func(t *testing.T) acptest.Bridge {
		t.Helper()
		home, pids := t.TempDir(), t.TempDir()
		t.Setenv("NUSHI_FAKE_ANTE", home)
		t.Setenv("NUSHI_FAKE_ANTE_PIDS", pids)
		return acptest.Bridge{
			Serve: func(in io.Reader, out, errOut io.Writer) { // as ServeBridge runs it
				log := agentproc.NewLog(errOut, Command)
				defer log.Close()
				Serve(in, out, Config{Spawn: bridged(exe, io.Discard, log), Home: home, Version: "0.2.14",
					Catalog: func() ([]provider, error) { return nil, nil }, ErrOut: log})
			},
			Wait: "wait", Pids: func() []int { return hostPids(t, pids) },
			Packages: []string{"github.com/afrase/nushi/internal/ante", "github.com/afrase/nushi/internal/agentproc"},
		}
	})
}

// hostPids are the pids the fake hosts wrote in dir.
func hostPids(t *testing.T, dir string) []int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, pid)
			t.Cleanup(func() { // a failed test's host, still running (a passed one's pid may be another's by now)
				if t.Failed() {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			})
		}
	}
	return pids
}

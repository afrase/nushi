//go:build unix

package pi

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
	"github.com/afrase/nushi/internal/pi/pitest"
)

// TestMain runs a copy of the test binary as a stubborn pi when asked
// (NUSHI_FAKE_PI: its sessions folder): the fake pi, which writes a file
// named for its pid in NUSHI_FAKE_PI_PIDS and, once its input ends,
// neither exits nor heeds SIGTERM, as a pi busy in a tool might not.
func TestMain(m *testing.M) {
	dir := os.Getenv("NUSHI_FAKE_PI")
	if dir == "" {
		m.Run()
		return
	}
	signal.Ignore(syscall.SIGTERM)
	_ = os.WriteFile(filepath.Join(os.Getenv("NUSHI_FAKE_PI_PIDS"), strconv.Itoa(os.Getpid())), nil, 0o600)
	cwd, _ := os.Getwd()
	(&pitest.Store{Sessions: dir}).Serve(os.Stdin, os.Stdout, cwd, os.Args[1:])
	for {
		time.Sleep(time.Hour) // until killed (a select{} would end it as a deadlock)
	}
}

// The bridges' lifecycle (acptest.BridgeLifecycle) on stubborn pis of
// their own, each a process the bridge starts as it starts pi (spawn:
// agentproc, in the bridge's process group): none outlives the bridge,
// though none ends on its input's end or SIGTERM, as the bridge kills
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
		sessions, pids := t.TempDir(), t.TempDir()
		t.Setenv("NUSHI_FAKE_PI", sessions)
		t.Setenv("NUSHI_FAKE_PI_PIDS", pids)
		return acptest.Bridge{
			Serve: func(in io.Reader, out, errOut io.Writer) {
				Serve(in, out, Config{Flavor: PiG, Dirs: Dirs{Sessions: sessions}, Version: PiG.Version, ErrOut: errOut,
					Spawn: func(cwd string, args ...string) (agentproc.Program, error) {
						return spawn(exe, cwd, args, io.Discard, nil)
					}})
			},
			Wait: "wait", Pids: func() []int { return programPids(t, pids) },
			Packages: []string{"github.com/afrase/nushi/internal/pi", "github.com/afrase/nushi/internal/agentproc"},
		}
	})
}

// programPids are the pids the fake pis wrote in dir.
func programPids(t *testing.T, dir string) []int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, pid)
			t.Cleanup(func() { // a failed test's pi, still running (a passed one's pid may be another's by now)
				if t.Failed() {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			})
		}
	}
	return pids
}

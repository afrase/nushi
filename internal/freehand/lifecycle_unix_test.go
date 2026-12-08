//go:build unix

package freehand

import (
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/testcheck"
)

// TestMain runs a copy of the test binary as a stubborn `freehand acp`
// when asked (NUSHI_FAKE_FREEHAND: its home): the fake Freehand, which
// writes a file named for its pid in NUSHI_FAKE_FREEHAND_PIDS and, once
// its input ends, neither exits nor heeds SIGTERM, as a Freehand busy in
// a tool might not.
// Otherwise the tests run in a temp home (testcheck.RunInTempHome).
func TestMain(m *testing.M) {
	home := os.Getenv("NUSHI_FAKE_FREEHAND")
	if home == "" {
		testcheck.RunInTempHome(m)
		return
	}
	signal.Ignore(syscall.SIGTERM)
	_ = os.WriteFile(filepath.Join(os.Getenv("NUSHI_FAKE_FREEHAND_PIDS"), strconv.Itoa(os.Getpid())), nil, 0o600)
	fake := newFakeFreehand(home)
	fake.native = true // as the suite's fake in the test's process (TestBridgeLifecycle)
	// Its output isn't an io.Closer, so the connection's end leaves it open.
	conn := acp.NewClientConn(os.Stdin, struct{ io.Writer }{os.Stdout}, func(c *acp.ClientConn) acp.Agent {
		fake.client = c
		return fake
	})
	<-conn.Done()
	for {
		time.Sleep(time.Hour) // until killed (a select{} would end it as a deadlock)
	}
}

// The bridges' lifecycle (acptest.BridgeLifecycle) on stubborn Freehands
// of their own, each a process the bridge starts as ServeBridge starts
// `freehand acp` (startChild: agentproc, in the bridge's process group):
// none outlives the bridge, though none ends on its input's end or
// SIGTERM, as the bridge kills each after its grace, and Serve returns
// within the daemon's wait.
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
		t.Setenv("NUSHI_FAKE_FREEHAND", home)
		t.Setenv("NUSHI_FAKE_FREEHAND_PIDS", pids)
		return acptest.Bridge{
			Serve: func(in io.Reader, out, errOut io.Writer) { // as ServeBridge runs it
				start, kill := startChild(exe, io.Discard)
				Serve(in, out, Config{Home: home, ErrOut: errOut, StartChild: start, ListModels: fetching})
				kill()
			},
			Wait: "wait", Pids: func() []int { return acptest.PidsIn(t, pids) },
			Die:      func() { acptest.Crash(acptest.PidsIn(t, pids)) },
			Packages: []string{"github.com/afrase/nushi/internal/freehand", "github.com/afrase/nushi/internal/agentproc"},
		}
	})
}

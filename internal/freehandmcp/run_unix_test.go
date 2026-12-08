//go:build unix

package freehandmcp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// call is one run of the stand-in freehand: its words, its folder and
// the two variables Nushi sets.
type call struct {
	args               []string
	dir, home, session string
}

// stub is a stand-in freehand that writes each run's call into a folder
// of its own, then runs body (a shell script's lines: "$1" is mcp). It
// returns the Freehand that runs it, in an environment holding a
// FREEHAND_SESSION Nushi must leave out, and the calls so far.
func stub(t *testing.T, body string) (Freehand, func() []call) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	testcheck.NoErr(t, os.Mkdir(log, 0o700))
	bin := filepath.Join(dir, "freehand")
	testcheck.Write(t, bin, `#!/bin/sh
f=$(mktemp "$FH_LOG/call.XXXXXX")
printf '%s\0' "$@" > "$f"
printf '%s\0%s\0%s' "$PWD" "$FREEHAND_HOME" "${FREEHAND_SESSION-unset}" > "$f.where"
`+body+"\n")
	testcheck.NoErr(t, os.Chmod(bin, 0o700))
	env := append(os.Environ(), "FH_LOG="+log, "FREEHAND_SESSION=/elsewhere/session")
	f := Freehand{Run: func() (model.AgentRun, error) { return model.AgentRun{CLI: bin, Env: env}, nil }}
	return f, func() []call {
		names, _ := filepath.Glob(filepath.Join(log, "call.??????"))
		var calls []call
		for _, n := range names {
			a, _ := os.ReadFile(n)
			w, _ := os.ReadFile(n + ".where")
			where := strings.Split(string(w), "\x00")
			calls = append(calls, call{args: strings.Split(strings.TrimSuffix(string(a), "\x00"), "\x00"), dir: where[0], home: where[1], session: where[2]})
		}
		return calls
	}
}

// The check asks Freehand for each server's tools: connected, or failed
// in its words without the server's secrets; a skipped entry fails
// unrun, a persistent one isn't checked.
func TestCheck(t *testing.T) {
	home(t, config)
	f, calls := stub(t, `case "$3" in
fs) echo 'fs: could not start `+"`fs-mcp --root /srv`"+` (No such file)' >&2; exit 1 ;;
esac
echo '[]'`)
	got, err := f.Check(t.Context(), "/work/app")
	testcheck.NoErr(t, err)
	states := map[string][2]string{}
	for _, s := range got {
		states[s.Name] = [2]string{s.State, s.Detail}
	}
	if s := states["docs"]; s[0] != "connected" {
		t.Errorf("docs %v", s)
	}
	if s := states["fs"]; s[0] != "failed" || !strings.HasPrefix(s[1], "could not start `fs-mcp --root /srv`") {
		t.Errorf("fs %v", s)
	}
	if s := states["broken"]; s[0] != "failed" || !strings.Contains(s[1], "skips") {
		t.Errorf("broken %v", s)
	}
	if s := states["notes"]; s[0] != "unknown" || !strings.Contains(s[1], "Persistent") {
		t.Errorf("notes %v", s)
	}
	var checked []string
	for _, c := range calls() {
		if !slices.Equal(c.args, []string{"mcp", "tools", c.args[2], "--json", "--timeout", "15"}) || c.session != "unset" || c.dir == "/work/app" {
			t.Errorf("call %+v", c)
		}
		checked = append(checked, c.args[2])
	}
	slices.Sort(checked)
	if !slices.Equal(checked, []string{"docs", "fs"}) {
		t.Errorf("checked %q", checked)
	}
}

// A server's own words that echo its env value don't show it.
func TestACheckHidesTheServersValues(t *testing.T) {
	home(t, config)
	f, _ := stub(t, `[ "$3" = fs ] || exit 0
echo "fs: server said: bad token `+"tok_"+"fs0123456789"+`" >&2; exit 1`)
	got, err := f.Check(t.Context(), "/")
	testcheck.NoErr(t, err)
	for _, s := range got {
		if strings.Contains(s.Detail, "0123456789") {
			t.Errorf("%s: %s", s.Name, s.Detail)
		}
		if s.Name == "fs" && s.Detail != "server said: bad token ••••" {
			t.Errorf("fs: %q", s.Detail)
		}
	}
}

// What a server's wrapper left running once freehand exited (Freehand
// stops only its own child: docs/facts/freehand.md) ends with the check.
func TestACheckLeavesNothingRunning(t *testing.T) {
	home(t, `{"mcp_servers": {"wrapped": {"command": "wrapper-mcp"}}}`)
	f, _ := stub(t, `sleep 30 </dev/null >/dev/null 2>&1 &
echo $! > "$FH_LOG/left"
echo '[]'`)
	got, err := f.Check(t.Context(), "/")
	testcheck.NoErr(t, err)
	if len(got) != 1 || got[0].State != "connected" {
		t.Fatalf("got %+v", got)
	}
	run, _ := f.Run()
	i := slices.IndexFunc(run.Env, func(kv string) bool { return strings.HasPrefix(kv, "FH_LOG=") })
	b, err := os.ReadFile(filepath.Join(strings.TrimPrefix(run.Env[i], "FH_LOG="), "left"))
	testcheck.NoErr(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	testcheck.NoErr(t, err)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if !testcheck.Eventually(func() bool { return syscall.Kill(pid, 0) != nil }) {
		t.Error("the server's process outlived the check")
	}
}

func TestACheckPastItsTimeFails(t *testing.T) {
	home(t, `{"mcp_servers": {"slow": {"command": "slow-mcp"}}}`)
	defer func(d time.Duration) { checkEach = d }(checkEach)
	checkEach = 200 * time.Millisecond
	f, _ := stub(t, "sleep 30 & sleep 30")
	start := time.Now()
	got, err := f.Check(context.Background(), "/")
	testcheck.NoErr(t, err)
	if len(got) != 1 || got[0].State != "failed" || !strings.Contains(got[0].Detail, "didn't finish checking it in 200ms") {
		t.Errorf("got %+v", got)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}

// No servers, no freehand run; a freehand that can't run is the check's
// error, for every server.
func TestCheckWithNothingToCheck(t *testing.T) {
	home(t, "")
	f, calls := stub(t, "exit 0")
	got, err := f.Check(t.Context(), "/")
	if err != nil || got != nil || len(calls()) != 0 {
		t.Errorf("got %v, %v, %d calls", got, err, len(calls()))
	}
	home(t, config)
	_, err = Freehand{Run: func() (model.AgentRun, error) { return model.AgentRun{}, os.ErrNotExist }}.Check(t.Context(), "/")
	if err == nil {
		t.Error("checked without a freehand")
	}
}

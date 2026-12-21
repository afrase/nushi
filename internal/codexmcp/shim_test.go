package codexmcp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// shim makes a codex that is a link to a mise which runs script, and
// returns it with a program for mise to name.
func shim(t *testing.T, script string) (cli, program string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("mise's shims there aren't links")
	}
	dir := t.TempDir()
	program = filepath.Join(dir, "installs", "codex")
	testcheck.Write(t, program, "")
	mise := filepath.Join(dir, "bin", "mise")
	testcheck.Write(t, mise, "#!/bin/sh\n"+strings.ReplaceAll(script, "PROGRAM", program)+"\n")
	testcheck.NoErr(t, os.Chmod(mise, 0o755))
	cli = filepath.Join(dir, "shims", "codex")
	testcheck.NoErr(t, os.MkdirAll(filepath.Dir(cli), 0o755))
	testcheck.NoErr(t, os.Symlink(mise, cli))
	return cli, program
}

// A codex that is mise's shim is asked for with the chats' environment
// and run as the program it stands for; one mise can't tell, and a codex
// that is no shim, run as they are.
func TestACopyRunsAShimsProgram(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, script string
		found        bool
	}{
		{"named", `[ "$1 $2 $OVEN" = "which codex hot" ] && echo "PROGRAM"`, true},
		{"not found", `echo "codex is not a mise bin" >&2; exit 1`, false},
		{"not a path", `echo codex`, false},
		{"more than a path", `echo "PROGRAM"; echo "PROGRAM"`, false},
	} {
		cli, want := shim(t, c.script)
		if !c.found {
			want = cli
		}
		if got := unshimmed(ctx, cli, t.TempDir(), []string{"OVEN=hot"}); got != want {
			t.Errorf("%s: runs %q, want %q", c.name, got, want)
		}
	}
	if got := unshimmed(ctx, "/fake/bin/codex", t.TempDir(), nil); got != "/fake/bin/codex" {
		t.Errorf("a codex that is no shim runs as %q", got)
	}
}

// On a change, only the copy's app-server is the shim's program, with no
// more environment than any copy's.
func TestOnlyACopyLeavesTheShim(t *testing.T) {
	cli, program := shim(t, `echo "PROGRAM"`)
	after := oven + "enabled = false\n"
	isolated(t, oven)
	w := newWriter(t, []string{after}, oven, ovenLayer, after,
		`{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`)
	c, specs, _ := spawned(w)
	c.Run = func() (model.AgentRun, error) {
		return model.AgentRun{CLI: cli, Env: append(slices.Clone(chatsEnv), "MISE_GITHUB_TOKEN=seed")}, nil
	}
	testcheck.NoErr(t, c.SetOn(context.Background(), "/p", "user", "oven-timer", false))
	got := specs()
	if len(got) != 2 || got[0].Path != cli || got[1].Path != program {
		t.Fatalf("app-servers started: %+v", got)
	}
	if env := got[1].Env; slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "MISE_") }) || !slices.Contains(env, "CODEX_PATH="+program) {
		t.Errorf("the copy's app-server ran with %q", env)
	}
}

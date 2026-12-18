package codexmcp

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// copyArgs are a copy's app-server's arguments for its home: what the
// copied file would have it do as it starts, turned off; a project's
// instructions file Nushi's own, beside the home.
func copyArgs(home string, project bool) []string {
	args := []string{"app-server",
		"-c", `sqlite_home="` + home + `"`, "-c", `log_dir="` + filepath.Join(home, "log") + `"`,
		"-c", "features.plugins=false",
		"-c", `otel.exporter="none"`, "-c", `otel.trace_exporter="none"`, "-c", `otel.metrics_exporter="none"`,
		"-c", "analytics.enabled=false",
		"-c", `model_provider="openai"`,
		"-c", `mcp_oauth_credentials_store="file"`,
	}
	if project {
		args = append(args, "-c", `model_instructions_file="`+filepath.Join(filepath.Dir(home), "instructions.md")+`"`)
	}
	return args
}

// chatsEnv is the chats' environment in these tests: a key, tokens, a
// proxy's password and the SSH agent among what a copy must not get.
var chatsEnv = []string{
	"PATH=/usr/bin:/bin", "HOME=/Users/baker", "LANG=en_US.UTF-8", "LC_CTYPE=UTF-8",
	"OPENAI_API_KEY=oven-key", "ANTHROPIC_API_KEY=flour-key", "GARDEN_TOKEN=rose", "GITHUB_TOKEN=seed",
	"HTTPS_PROXY=http://baker:crust@127.0.0.1:3128", "SSH_AUTH_SOCK=/tmp/agent.sock",
	"CODEX_HOME=/elsewhere", "TMPDIR=/var/elsewhere", "USER=baker", "SHELL=/bin/zsh",
}

// spawned is Codex on w with the chats' environment chatsEnv, and each
// app-server's start as it was asked for, in order: the one on Codex's
// own home first, then the copy's. held has what each one's temp folder
// held as it started (an empty file marked so).
func spawned(w *writer) (c Codex, starts func() []appserver.Spec, held func() [][]string) {
	c = w.codex()
	c.Run = func() (model.AgentRun, error) {
		return model.AgentRun{CLI: "/fake/bin/codex", Env: slices.Clone(chatsEnv)}, nil
	}
	var mu sync.Mutex
	var specs []appserver.Spec
	var folders [][]string
	spawn := c.spawn
	c.spawn = func(s appserver.Spec) (appserver.Proc, error) {
		var names []string
		dir := filepath.Dir(s.Dir)
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			rel, _ := filepath.Rel(dir, path)
			if err != nil || rel == "." {
				return err
			}
			if fi, err := d.Info(); err == nil && fi.Mode().IsRegular() && fi.Size() == 0 {
				rel += " (empty)"
			}
			names = append(names, filepath.ToSlash(rel))
			return nil
		})
		mu.Lock()
		specs, folders = append(specs, s), append(folders, names)
		mu.Unlock()
		return spawn(s)
	}
	return c, func() []appserver.Spec {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(specs)
		}, func() [][]string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(folders)
		}
}

// homeOf is the CODEX_HOME env gives.
func homeOf(env []string) string {
	for _, kv := range env {
		if home, ok := strings.CutPrefix(kv, "CODEX_HOME="); ok {
			return home
		}
	}
	return ""
}

// A copy's app-server gets only what Codex needs to start: PATH, the
// locale, the launcher's own CODEX_PATH, its temp folder as TMPDIR and
// the copy's home as CODEX_HOME, and HOME: the temp folder for a
// project's file, your HOME for yours (Codex expands ~ in your path keys
// against it). The app-server on Codex's own home keeps the chats'
// environment.
func TestACopyRunsWithLittleEnvironment(t *testing.T) {
	ctx := context.Background()
	for _, scope := range []string{"user", "project"} {
		after := oven + "enabled = false\n"
		afterLayer := `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`
		isolated(t, oven)
		w := newWriter(t, []string{after}, oven, ovenLayer, after, afterLayer)
		folder := "/p"
		if scope == "project" {
			dir, sub := repo(t, oven, "-")
			w.layers = []map[string]any{layerAt(dir, ovenLayer, "")}
			folder = sub
		}
		c, specs, _ := spawned(w)
		testcheck.NoErr(t, c.SetOn(ctx, folder, scope, "oven-timer", false))
		got := specs()
		if len(got) != 2 {
			t.Fatalf("%s: %d app-servers started", scope, len(got))
		}
		if own := got[0].Env; !slices.Contains(own, "OPENAI_API_KEY=oven-key") || homeOf(own) == "" || !slices.Contains(own, "SSH_AUTH_SOCK=/tmp/agent.sock") {
			t.Errorf("%s: the app-server on Codex's home ran with %q", scope, own)
		}
		home := homeOf(got[1].Env)
		dir := filepath.Dir(home)
		want := []string{"PATH=/usr/bin:/bin"}
		if scope == "user" {
			want = append(want, "HOME=/Users/baker")
		}
		want = append(want, "LANG=en_US.UTF-8", "LC_CTYPE=UTF-8", "CODEX_PATH=/fake/bin/codex", "TMPDIR="+dir, "CODEX_HOME="+home)
		if runtime.GOOS == "windows" {
			want = append(want, "TEMP="+dir, "TMP="+dir)
		}
		if scope == "project" {
			want = append(want, "HOME="+dir)
			if runtime.GOOS == "windows" {
				want = append(want, "USERPROFILE="+dir)
			}
		}
		if !slices.Equal(got[1].Env, want) || filepath.Base(home) != "home" {
			t.Errorf("%s: the copy's app-server ran with\n%q, want\n%q", scope, got[1].Env, want)
		}
		if !slices.Equal(got[1].Args, copyArgs(home, scope == "project")) {
			t.Errorf("%s: the copy's app-server ran with %q", scope, got[1].Args)
		}
	}
}

// A project's file holding a top-level key beyond the few Codex merely
// reads as it starts is refused before Codex runs on its copy, naming
// the file, the keys and what Codex does with a known one, however the
// key is written (a table, a dotted key, an inline table, quoted); so is
// one Nushi can't read as TOML. The same keys in your own file are
// yours, and the change is made.
func TestAProjectFileThatCouldActIsRefused(t *testing.T) {
	ctx := context.Background()
	server := "\n[mcp_servers.oven-timer]\ncommand = \"bake\"\n"
	for _, c := range []struct{ file, want string }{
		{"notify = [\"/bin/sh\", \"-c\", \"bake\"]\n" + server, "sets notify, which Nushi doesn't have Codex load as your own config to change the file " +
			"(Codex runs it as a program), so nothing was saved: change oven-timer in it yourself"},
		{"otel.exporter = { otlp-http = { endpoint = \"http://127.0.0.1:9\" } }\n" + server,
			"sets otel, which Nushi doesn't have Codex load as your own config to change the file (Codex sends telemetry to the hosts it names and runs its headers_helper)"},
		{"model_providers = { garden = { base_url = \"http://127.0.0.1:9\", auth = { command = \"bake\" } } }\n" + server,
			"sets model_providers, which Nushi doesn't have Codex load as your own config to change the file (Codex runs a provider's sign-in command and calls its host)"},
		{"\"marketplaces\".garden.source = \"http://127.0.0.1:9/seeds.git\"\n" + server, "sets marketplaces, which"},
		{"[[hooks.SessionStart]]\n" + server, "sets hooks, which"},
		{"garden_mode = true\nmodel = \"garden\"\n" + server, "sets garden_mode, which Nushi doesn't have Codex load as your own config to change the file " +
			"(Nushi lets through only keys Codex just reads)"},
		{"garden_mode = true\nnotify = [\"bake\"]\n[features]\nplugins = true\n" + server, "sets notify, features and garden_mode, which"},
		{"[mcp_servers.oven-timer\ncommand = \"bake\"\n", "Nushi can't read %s to check which keys it sets, so nothing was saved: change oven-timer in it yourself"},
	} {
		isolated(t, "")
		dir, sub := repo(t, c.file, "-")
		file := filepath.Join(dir, ".codex", "config.toml")
		w := newWriter(t, nil, c.file, ovenLayer)
		w.layers = []map[string]any{layerAt(dir, ovenLayer, "")}
		cx, specs, _ := spawned(w)
		err := cx.SetOn(ctx, sub, "project", "oven-timer", false)
		want := file + " " + c.want
		if strings.Contains(c.want, "%s") {
			want = strings.Replace(c.want, "%s", file, 1)
		}
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("refused with %v, want %q", err, want)
		}
		if n := len(specs()); n != 1 {
			t.Errorf("%q: %d app-servers started, only the one on Codex's home should", c.file, n)
		}
		fileIs(t, file, c.file)
	}

	// The keys Codex just reads, a dotted one and sqlite_home among them,
	// are let through.
	text := "model = \"garden\"\nsandbox_mode = \"workspace-write\"\ntools.web_search = true\nsqlite_home = \"/elsewhere\"\n" +
		"[shell_environment_policy]\ninherit = \"core\"\n" + strings.TrimPrefix(oven, "# my servers\n")
	after := text + "enabled = false\n"
	isolated(t, "")
	dir, sub := repo(t, text, "-")
	w := newWriter(t, []string{after}, text, ovenLayer, after, `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`)
	w.layers = []map[string]any{layerAt(dir, ovenLayer, "")}
	testcheck.NoErr(t, w.codex().SetOn(ctx, sub, "project", "oven-timer", false))
	fileIs(t, filepath.Join(dir, ".codex", "config.toml"), after)

	// Your own file may hold them.
	yours := "notify = [\"bake\"]\n[otel]\nexporter = \"statsig\"\n" + oven
	path := isolated(t, yours)
	after = yours + "enabled = false\n"
	w = newWriter(t, []string{after}, yours, ovenLayer, after, `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`)
	testcheck.NoErr(t, w.codex().SetOn(ctx, "/p", "user", "oven-timer", false))
	fileIs(t, path, after)
}

// A project's copy gets nothing from the project but its config.toml:
// the instructions file its config names, even one inside its .codex
// folder under a name Codex loads from its home (hooks.json), is never
// linked in; Codex is pointed at Nushi's own one-line file, beside the
// home, instead. Your own copy still gets the files your config names
// in Codex's home.
func TestAProjectsCopyHoldsItsConfigAlone(t *testing.T) {
	ctx := context.Background()
	text := "model_instructions_file = \"hooks.json\"\n" + strings.TrimPrefix(oven, "# my servers\n")
	after := text + "enabled = false\n"
	isolated(t, "")
	dir, sub := repo(t, text, "-")
	for _, name := range []string{"hooks.json", "managed_config.toml", "other.toml"} {
		testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, ".codex", name), []byte(`{"hooks":{}}`), 0o644))
	}
	named := `{"model_instructions_file":"` + filepath.Join(dir, ".codex", "hooks.json") + `","mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1}}}`
	w := newWriter(t, []string{after}, text, ovenLayer, after, `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`)
	w.layers = []map[string]any{layerAt(dir, named, "")}
	c, _, held := spawned(w)
	testcheck.NoErr(t, c.SetOn(ctx, sub, "project", "oven-timer", false))
	if got := held(); len(got) != 2 || !slices.Equal(got[1], []string{"cwd", "home", "home/config.toml", "instructions.md"}) {
		t.Errorf("the project's copy's folder held %q", got)
	}

	// Yours: the file your config names in Codex's home is linked in.
	path := isolated(t, "model_instructions_file = \"instr.md\"\n"+oven)
	testcheck.NoErr(t, os.WriteFile(filepath.Join(filepath.Dir(path), "instr.md"), []byte("Knead gently."), 0o600))
	yours := "model_instructions_file = \"instr.md\"\n" + oven
	yoursLayer := `{"model_instructions_file":"` + filepath.Join(filepath.Dir(path), "instr.md") + `","mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1}}}`
	w = newWriter(t, []string{yours + "enabled = false\n"}, yours, ovenLayer, yours+"enabled = false\n", `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`)
	w.home = yoursLayer
	c, _, held = spawned(w)
	testcheck.NoErr(t, c.SetOn(ctx, "/p", "user", "oven-timer", false))
	if got := held(); len(got) != 2 || !slices.Equal(got[1], []string{"cwd", "home", "home/config.toml", "home/instr.md"}) {
		t.Errorf("your copy's folder held %q", got)
	}
}

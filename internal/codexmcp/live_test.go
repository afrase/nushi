package codexmcp

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// liveCodex is the real codex on PATH, run on a throwaway CODEX_HOME
// under the test's throwaway HOME (TestMain's), with sign-in tokens in a
// file there, never the Keychain; it skips without NUSHI_CODEX_LIVE=1.
func liveCodex(t *testing.T, config string) (Codex, string) {
	t.Helper()
	if os.Getenv("NUSHI_CODEX_LIVE") != "1" {
		t.Skip("set NUSHI_CODEX_LIVE=1 to run the real codex")
	}
	cli, err := exec.LookPath("codex")
	if err != nil {
		t.Skip("no codex on PATH")
	}
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	path := configFile()
	testcheck.NoErr(t, os.WriteFile(path, []byte(config), 0o644))
	return Codex{Run: func() (model.AgentRun, error) { return model.AgentRun{CLI: cli, Env: os.Environ()}, nil }}, path
}

// keeps fails unless every line of before that isn't blank or in
// changed is in after, in order: the bytes a change didn't mean to touch.
func keeps(t *testing.T, step, path, before string, changed ...string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	after := strings.Split(string(b), "\n")
	at := 0
	for line := range strings.SplitSeq(before, "\n") {
		if line == "" || slices.Contains(changed, line) { // blank lines go with a removed table
			continue
		}
		i := slices.Index(after[at:], line)
		if i < 0 {
			t.Errorf("%s: lost %q:\n%s", step, line, b)
			return string(b)
		}
		at += i + 1
	}
	return string(b)
}

func listed(t *testing.T, c Codex, folder string) map[string]model.MCPServer {
	t.Helper()
	servers, err := c.Servers(folder)
	testcheck.NoErr(t, err)
	out := map[string]model.MCPServer{}
	for _, sv := range servers {
		out[sv.Scope+" "+sv.Name] = sv
	}
	return out
}

// The real Codex lists, adds (a command and a URL), edits, switches and
// removes your servers, keeping every byte a change didn't mean to
// touch (a comment, an unknown key, another table), checks them, and
// signs out of a URL's.
func TestLiveCodexChangesItsServers(t *testing.T) {
	self, err := os.Executable()
	testcheck.NoErr(t, err)
	q := strconv.Quote
	config := "# my config\nmcp_oauth_credentials_store = \"file\"\nweird_key = 3\n\n" +
		"# the oven\n[mcp_servers.oven-timer]\ncommand = " + q(self) + "\nenv = { " + fakeMCP + " = \"1\" }\nstartup_timeout_sec = 20\nunknown_thing = \"kept\"\n\n" +
		"[other]\na = 1\n"
	c, path := liveCodex(t, config)
	ctx := context.Background()
	folder := t.TempDir()
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(folder, ".codex"), 0o700))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(folder, ".codex", "config.toml"), []byte("[mcp_servers.flour-scale]\ncommand = \"weigh\"\n"), 0o644))

	got := listed(t, c, folder)
	if sv, ok := got["user oven-timer"]; !ok || !strings.Contains(sv.Config, `"unknown_thing":"kept"`) {
		t.Fatalf("listed %v", got)
	}
	if sv := got["project flour-scale"]; sv.Source != filepath.Join(realPath(folder), ".codex", "config.toml") && sv.Source != filepath.Join(folder, ".codex", "config.toml") {
		t.Errorf("project server %+v", sv)
	}

	before := config
	testcheck.NoErr(t, c.Add(ctx, folder, "user", "seed-catalog", `{"command":`+q(self)+`,"env":{"`+fakeMCP+`":"1","SEED_TOKEN":"s3cret-seed"}}`))
	before = keeps(t, "add stdio", path, before)
	testcheck.NoErr(t, c.Add(ctx, folder, "user", "recipe-box", `{"type":"http","url":"http://127.0.0.1:9/mcp","headers":{"X-Garden":"rose"}}`))
	before = keeps(t, "add http", path, before)
	testcheck.NoErr(t, c.Add(ctx, folder, "user", "broken-mixer", `{"command":"/nonexistent/mixer"}`))
	before = keeps(t, "add broken", path, before)
	if err := c.Add(ctx, folder, "user", "nushi", `{"command":"x"}`); err == nil {
		t.Error("nushi taken")
	}
	if err := c.Add(ctx, folder, "user", "both", `{"command":"x","url":"http://h"}`); err == nil {
		t.Error("both taken")
	}

	got = listed(t, c, folder)
	edit := got["user oven-timer"].Config
	edit = strings.Replace(edit, `"command"`, `"args":["--knead"],"command"`, 1)
	testcheck.NoErr(t, c.Replace(ctx, folder, "user", "oven-timer", edit))
	// The edited table is Codex's own text: its inline env becomes a
	// table of its own, its timeout 20.0.
	before = keeps(t, "edit", path, before, "startup_timeout_sec = 20", "env = { "+fakeMCP+` = "1" }`)
	if got := listed(t, c, folder)["user oven-timer"]; !strings.Contains(got.Config, `"args":["--knead"]`) || !strings.Contains(got.Config, `"unknown_thing":"kept"`) {
		t.Errorf("edited %+v", got)
	}

	testcheck.NoErr(t, c.SetOn(ctx, folder, "user", "seed-catalog", false))
	before = keeps(t, "off", path, before)
	if !listed(t, c, folder)["user seed-catalog"].Off {
		t.Error("not off")
	}
	testcheck.NoErr(t, c.SetOn(ctx, folder, "user", "seed-catalog", true))
	before = keeps(t, "on", path, before, "enabled = false")
	if listed(t, c, folder)["user seed-catalog"].Off {
		t.Error("not on")
	}
	testcheck.NoErr(t, c.SetOn(ctx, folder, "user", "seed-catalog", false))
	before = keeps(t, "off again", path, before)

	checked, err := c.Check(ctx, folder)
	testcheck.NoErr(t, err)
	states := map[string]string{}
	for _, r := range checked {
		states[r.Scope+" "+r.Name] = r.State + " " + r.Detail
		t.Logf("checked %s %s: %s %s", r.Scope, r.Name, r.State, r.Detail)
	}
	for name, want := range map[string]string{"user oven-timer": "connected", "user broken-mixer": "failed", "project flour-scale": "unknown"} {
		if !strings.HasPrefix(states[name], want) {
			t.Errorf("%s: %q, want %s", name, states[name], want)
		}
	}
	if _, ok := states["user seed-catalog"]; ok {
		t.Errorf("an off server was checked: %q", states["user seed-catalog"])
	}

	testcheck.NoErr(t, c.Logout(ctx, folder, "recipe-box"))
	testcheck.NoErr(t, c.Remove(ctx, folder, "user", "recipe-box"))
	after := keeps(t, "remove", path, before, `[mcp_servers.recipe-box]`, `url = "http://127.0.0.1:9/mcp"`,
		`[mcp_servers.recipe-box.http_headers]`, `X-Garden = "rose"`)
	if strings.Contains(after, "recipe-box") {
		t.Errorf("not removed:\n%s", after)
	}
	for _, kept := range []string{"# my config", "weird_key = 3", "# the oven", "[other]", "a = 1", `unknown_thing = "kept"`} {
		if !strings.Contains(after, kept) {
			t.Errorf("lost %q:\n%s", kept, after)
		}
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, %v", fi.Mode(), err)
	}
	t.Logf("config.toml at the end:\n%s", after)
}

// An edit Codex's writer would break (a comment just above an inline
// env) is saved as a remove and an add: the file stays readable.
func TestLiveCodexEditsAroundItsWritersBug(t *testing.T) {
	config := "mcp_oauth_credentials_store = \"file\"\n\n[mcp_servers.oven-timer]\ncommand = \"bake\"\n# inside after args\nenv = { BAKE_TOKEN = \"old\" }\n\n[mcp_servers.seed-catalog]\ncommand = \"sow\"\n"
	c, path := liveCodex(t, config)
	testcheck.NoErr(t, c.Replace(context.Background(), "/", "user", "oven-timer", `{"command":"bake","env":{"BAKE_TOKEN":"n3w"}}`))
	got := listed(t, c, "")
	if !strings.Contains(got["user oven-timer"].Config, `"BAKE_TOKEN":"n3w"`) || got["user seed-catalog"].Name == "" {
		t.Errorf("listed %v", got)
	}
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	// Saved as a remove and an add: the server moved after the other.
	if text := string(b); strings.Index(text, "[mcp_servers.oven-timer]") < strings.Index(text, "[mcp_servers.seed-catalog]") {
		t.Errorf("not saved as a remove and an add:\n%s", b)
	}
	t.Logf("config.toml after the edit:\n%s", b)
}

// A config.toml with CRLF line ends that names a file beside it (an
// instructions file, read as the config loads) is changed, keeping its
// CRLF; one Codex can't read is said with its own path, a mistyped value
// masked.
func TestLiveCodexChangesAConfigAsItIs(t *testing.T) {
	config := "# my config\r\nmodel_instructions_file = \"instr.md\"\r\n\r\n[mcp_servers.oven-timer]\r\ncommand = \"bake\"\r\n"
	c, path := liveCodex(t, config)
	testcheck.NoErr(t, os.WriteFile(filepath.Join(filepath.Dir(path), "instr.md"), []byte("Knead gently."), 0o644))
	ctx := context.Background()
	testcheck.NoErr(t, c.SetOn(ctx, "", "user", "oven-timer", false))
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	if text := string(b); strings.Count(text, "\n") != strings.Count(text, "\r\n") || !strings.Contains(text, "enabled = false\r\n") ||
		!strings.HasPrefix(text, "# my config\r\nmodel_instructions_file") {
		t.Errorf("config.toml after the switch: %q", b)
	}

	testcheck.NoErr(t, os.WriteFile(path, []byte("[mcp_servers.oven-timer]\ncommand = \"bake\"\nenv = { A = \"b\"\n"), 0o644))
	err = c.Add(ctx, "", "user", "seed-catalog", `{"command":"sow"}`)
	if err == nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), tempPrefix) {
		t.Errorf("an unreadable config.toml: %v", err)
	}
	t.Logf("unreadable: %v", err)

	testcheck.NoErr(t, os.WriteFile(path, []byte("[mcp_servers.oven-timer]\ncommand = \"bake\"\nenv = \"OVEN_TOKEN=s3cretdough\"\n"), 0o644))
	_, err = c.Servers("")
	if err == nil || strings.Contains(err.Error(), "s3cretdough") || !strings.Contains(err.Error(), "in `mcp_servers.oven-timer.env`") {
		t.Errorf("a mistyped value: %v", err)
	}
	t.Logf("errors: %v", err)
}

// A URL server answering 401 asks for a sign-in, or fails, in the check.
func TestLiveCodexChecksAURLServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	c, _ := liveCodex(t, "mcp_oauth_credentials_store = \"file\"\n\n[mcp_servers.recipe-box]\nurl = \""+srv.URL+"/mcp\"\nstartup_timeout_sec = 5\n")
	checked, err := c.Check(context.Background(), "")
	testcheck.NoErr(t, err)
	if len(checked) != 1 || (checked[0].State != "needs_auth" && checked[0].State != "failed") {
		t.Errorf("checked %+v", checked)
	}
	t.Logf("checked %+v", checked)
}

// realPath is path with its links resolved (macOS's /var is /private/var).
func realPath(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return path
}

// The real Codex changes a project's .codex/config.toml from a folder
// below the project's root: an add goes in the root's file, an edit
// around its writer's bug, the switch and a remove in the file that has
// the server, every other byte kept, the file's mode too; the copy's
// app-server makes nothing where the file's sqlite_home and log_dir
// point. A file holding a key Codex takes only as a project's (a legacy
// profile) is refused naming it, and nothing is written.
func TestLiveCodexChangesAProjectsServers(t *testing.T) {
	c, yours := liveCodex(t, "mcp_oauth_credentials_store = \"file\"\n")
	ctx := context.Background()
	dir := realPath(t.TempDir())
	elsewhere := realPath(t.TempDir())
	sub := filepath.Join(dir, "pkg", "sub")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644))
	testcheck.NoErr(t, os.MkdirAll(sub, 0o755))
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, ".codex"), 0o755))
	q := strconv.Quote
	path := filepath.Join(dir, ".codex", "config.toml")
	config := "# the garden's servers\nsqlite_home = " + q(filepath.Join(elsewhere, "state")) + "\nlog_dir = " + q(filepath.Join(elsewhere, "log")) + "\n\n" +
		"# The oven timer server\n[mcp_servers.oven-timer]\ncommand = \"bake\"\n# inside after args\nenv = { OVEN_ZONE = \"front\" }\nfrosting = \"kept\"\n\n" +
		"[shell_environment_policy]\ninherit = \"core\"\n"
	testcheck.NoErr(t, os.WriteFile(path, []byte(config), 0o644))
	yoursBefore, err := os.ReadFile(yours)
	testcheck.NoErr(t, err)

	got := listed(t, c, sub)
	if sv := got["project oven-timer"]; sv.Source != path || sv.Held != "" {
		t.Fatalf("listed %+v", got)
	}
	testcheck.NoErr(t, c.Add(ctx, sub, "project", "seed-catalog", `{"type":"http","url":"http://127.0.0.1:9/mcp","bearer_token_env_var":"SEED_TOKEN"}`))
	keeps(t, "add", path, config)
	edit := strings.Replace(listed(t, c, sub)["project oven-timer"].Config, `"command"`, `"args":["--knead"],"command"`, 1)
	testcheck.NoErr(t, c.Replace(ctx, sub, "project", "oven-timer", edit))
	// Codex's writer would break this one (a comment above an inline env):
	// it is saved as a remove and an add, the server moved after the
	// others, its comments gone, the rest kept.
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	before := string(b)
	for _, kept := range []string{"# the garden's servers", "[mcp_servers.seed-catalog]", "[shell_environment_policy]", `frosting = "kept"`} {
		if !strings.Contains(before, kept) {
			t.Errorf("edit lost %q:\n%s", kept, before)
		}
	}
	if sv := listed(t, c, sub)["project oven-timer"]; !strings.Contains(sv.Config, `"args":["--knead"]`) || !strings.Contains(sv.Config, `"frosting":"kept"`) {
		t.Errorf("edited %+v", sv)
	}
	testcheck.NoErr(t, c.SetOn(ctx, sub, "project", "seed-catalog", false))
	before = keeps(t, "off", path, before)
	if !listed(t, c, sub)["project seed-catalog"].Off {
		t.Error("not off")
	}
	testcheck.NoErr(t, c.SetOn(ctx, sub, "project", "seed-catalog", true))
	before = keeps(t, "on", path, before, "enabled = false")
	testcheck.NoErr(t, c.Remove(ctx, sub, "project", "seed-catalog"))
	after := keeps(t, "remove", path, before, "[mcp_servers.seed-catalog]", `url = "http://127.0.0.1:9/mcp"`, `bearer_token_env_var = "SEED_TOKEN"`)
	if strings.Contains(after, "seed-catalog") {
		t.Errorf("not removed:\n%s", after)
	}
	for _, kept := range []string{"# the garden's servers", "[shell_environment_policy]", `inherit = "core"`, `frosting = "kept"`} {
		if !strings.Contains(after, kept) {
			t.Errorf("lost %q:\n%s", kept, after)
		}
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, %v", fi.Mode(), err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) > 0 {
		t.Errorf("the copy's app-server wrote where the project's file points: %v", entries)
	}
	if b, _ := os.ReadFile(yours); !bytes.Equal(b, yoursBefore) {
		t.Errorf("your config.toml changed:\n%s", b)
	}
	t.Logf("the project's config.toml at the end:\n%s", after)

	// A project with no file gets one at its root.
	fresh := realPath(t.TempDir())
	testcheck.NoErr(t, os.WriteFile(filepath.Join(fresh, ".git"), []byte("gitdir: "+filepath.Join(dir, ".git")+"\n"), 0o644)) // a worktree's
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(fresh, "src"), 0o755))
	testcheck.NoErr(t, c.Add(ctx, filepath.Join(fresh, "src"), "project", "garden-hose", `{"command":"garden-hose","args":["--zone","north"]}`))
	if sv := listed(t, c, filepath.Join(fresh, "src"))["project garden-hose"]; sv.Source != filepath.Join(fresh, ".codex", "config.toml") {
		t.Errorf("a new project file: %+v", sv)
	}

	// A project's server of your server's name but the other kind would
	// merge into one Codex can't read once the folder is trusted: refused,
	// the project's file as it was.
	testcheck.NoErr(t, c.Add(ctx, sub, "user", "flour-scale", `{"type":"http","url":"http://127.0.0.1:9/flour"}`))
	freshFile := filepath.Join(fresh, ".codex", "config.toml")
	freshBefore, err := os.ReadFile(freshFile)
	testcheck.NoErr(t, err)
	err = c.Add(ctx, filepath.Join(fresh, "src"), "project", "flour-scale", `{"command":"weigh"}`)
	if err == nil || !strings.Contains(err.Error(), "with the one in "+realPath(yours)+": its url doesn't go with a command") {
		t.Errorf("a command over your URL: %v", err)
	}
	if b, _ := os.ReadFile(freshFile); !bytes.Equal(b, freshBefore) {
		t.Errorf("written:\n%s", b)
	}

	// A legacy profile key, dropped from a project's layer, would break
	// the copy: refused before Codex runs on it.
	legacy := "profile = \"quiet\"\n\n[mcp_servers.oven-timer]\ncommand = \"bake\"\n"
	testcheck.NoErr(t, os.WriteFile(path, []byte(legacy), 0o644))
	err = c.SetOn(ctx, sub, "project", "oven-timer", false)
	if err == nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), tempPrefix) {
		t.Errorf("a legacy profile: %v", err)
	}
	t.Logf("a legacy profile: %v", err)
	b, err = os.ReadFile(path)
	testcheck.NoErr(t, err)
	if string(b) != legacy {
		t.Errorf("written: %q", b)
	}
}

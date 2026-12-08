package antigravitytrust

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// shown is what the card lists, each path below base.
func shown(t *testing.T, folder, base string) (string, string) {
	t.Helper()
	runs, key, err := Trust{}.Runs(folder)
	testcheck.NoErr(t, err)
	var got []string
	for _, r := range runs {
		got = append(got, strings.TrimPrefix(r.File, base))
	}
	return strings.Join(got, " "), key
}

// The card shows the hooks, MCP servers and plugins agy runs from each
// folder from the repository's root down, and no instructions.
func TestWhatAgyRuns(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	sub := filepath.Join(repo, "app")
	testcheck.Write(t, filepath.Join(repo, ".agents", "hooks.json"), `{"SessionStart":[{"command":"./warm.sh"}]}`)
	testcheck.Write(t, filepath.Join(sub, ".agents", "mcp_config.json"), `{"mcpServers":{"notes":{"command":"./notes-server"}}}`)
	testcheck.Write(t, filepath.Join(sub, ".agents", "plugins", "tidy", "plugin.json"), `{"name":"tidy"}`)
	testcheck.Write(t, filepath.Join(sub, ".agents", "skills", "s", "SKILL.md"), "a skill")
	testcheck.Write(t, filepath.Join(sub, ".agents", "rules", "r.md"), "a rule")
	testcheck.Write(t, filepath.Join(sub, "AGENTS.md"), "instructions")
	testcheck.Write(t, filepath.Join(sub, "GEMINI.md"), "instructions")
	got, key := shown(t, sub, repo)
	want := "/.agents/hooks.json /app/.agents/mcp_config.json /app/.agents/plugins/tidy/plugin.json"
	if got != want || key == "" {
		t.Errorf("shown %v, key %q\nwant %s", got, key, want)
	}
	if (Trust{}).Key(sub) != key {
		t.Error("the key changed with nothing changed")
	}
	testcheck.Write(t, filepath.Join(sub, ".agents", "hooks.json"), `{"PreToolUse":[]}`)
	if (Trust{}).Key(sub) == key {
		t.Error("a hooks file added since kept the key")
	}
	if ok, err := (Trust{}).Trusted(sub, nil); ok || err != nil {
		t.Errorf("trusted %v, %v", ok, err)
	}
}

// A linked .agents can't be vouched for: it shows as a link and the folder
// isn't remembered. Outside git only the folder itself is read.
func TestALinkedAgentsFolder(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	other := filepath.Join(base, "other")
	testcheck.Write(t, filepath.Join(other, "hooks.json"), "{}")
	dir := filepath.Join(base, "work", "here")
	testcheck.NoErr(t, os.MkdirAll(dir, 0o700))
	testcheck.Write(t, filepath.Join(base, "work", ".agents", "hooks.json"), "{}") // above, outside git: not read
	testcheck.NoErr(t, os.Symlink(other, filepath.Join(dir, ".agents")))
	got, key := shown(t, dir, base)
	if got != "/work/here/.agents" || key != "" {
		t.Errorf("shown %q, key %q", got, key)
	}
}

// A folder with none of them shows nothing.
func TestNothingToShow(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, ".agents", "skills", "s", "SKILL.md"), "a skill")
	if got, _ := shown(t, dir, dir); got != "" {
		t.Errorf("shown %q", got)
	}
}

// agy loads a folder's customizations from .agents and from .agent,
// _agents and _agent too (all four seen running hooks on 1.5.25): the
// card shows each.
func TestEveryPlaceAgyLoadsFrom(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	sub := filepath.Join(repo, "app")
	testcheck.Write(t, filepath.Join(repo, ".agent", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(repo, "_agents", "mcp_config.json"), "{}")
	testcheck.Write(t, filepath.Join(sub, "_agent", "plugins", "p", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(sub, ".agents", "hooks.json"), "{}")
	got, key := shown(t, sub, repo)
	want := "/.agent/hooks.json /_agents/mcp_config.json /app/.agents/hooks.json /app/_agent/plugins/p/hooks.json"
	if got != want || key == "" {
		t.Errorf("shown %v, key %q\nwant %s", got, key, want)
	}
}

// A plugins.json in any of those places registers plugin folders by a
// path in the repository (seen on 1.5.25: entries and inherits ran, an
// absolute path or one in the home folder didn't): the card shows it and
// what it names inside the repository, relative to the folder of the
// place that names it, else to the repository's root; never what lies
// outside.
func TestPluginsAPluginsFileNames(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Write(t, filepath.Join(outside, "p", "hooks.json"), "{}")
	sub := filepath.Join(repo, "app")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"),
		`{"entries":[{"path":"tools/plugs"},{"path":"`+outside+`"},{"path":"~/plugs"}],"inherits":[{"path":"conf/shared.json"}]}`)
	testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "p1", "plugin.json"), `{"name":"p1"}`)
	testcheck.Write(t, filepath.Join(repo, "conf", "shared.json"), `{"entries":[{"path":"deep/plugs"}]}`)
	testcheck.Write(t, filepath.Join(repo, "deep", "plugs", "p2", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(sub, "_agent", "plugins.json"), `{"entries":[{"path":"plugs"}]}`)
	testcheck.Write(t, filepath.Join(sub, "plugs", "p3", "mcp_config.json"), "{}")
	testcheck.Write(t, filepath.Join(repo, "plugs", "p4", "hooks.json"), "{}") // the root's, not loaded while app's is there
	got, key := shown(t, sub, repo)
	want := "/.agents/plugins.json /tools/plugs/p1/plugin.json /conf/shared.json /deep/plugs/p2/hooks.json " +
		"/app/_agent/plugins.json /app/plugs/p3/mcp_config.json"
	if got != want || key == "" {
		t.Errorf("shown %v, key %q\nwant %s", got, key, want)
	}
	testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "p1", "hooks.json"), "{}")
	if (Trust{}).Key(sub) == key {
		t.Error("a plugin's hooks added since kept the key")
	}
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(sub, "plugs")))
	if got, _ := shown(t, sub, repo); !strings.Contains(got, "/plugs/p4/hooks.json") {
		t.Errorf("an entry missing beside its place falls back to the root's: %v", got)
	}
}

// A folder a plugins.json names through a link can't be vouched for: it
// shows unread, and the folder isn't remembered.
func TestAPluginsEntryThroughALink(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Write(t, filepath.Join(outside, "plugs", "p", "hooks.json"), "{}")
	testcheck.NoErr(t, os.Symlink(outside, filepath.Join(repo, "tools")))
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{"entries":[{"path":"tools/plugs"}]}`)
	got, key := shown(t, repo, repo)
	if got != "/.agents/plugins.json /tools/plugs" || key != "" {
		t.Errorf("shown %q, key %q", got, key)
	}
	runs, _, _ := Trust{}.Runs(repo)
	if r := runs[0]; r.What != "Names plugins Antigravity loads at the first prompt" {
		t.Errorf("the plugins file is %q", r.What)
	}
	if r := runs[1]; r.Command != "reached through a link, which Antigravity follows: not read" {
		t.Errorf("the linked entry is %q: %q", r.What, r.Command)
	}
}

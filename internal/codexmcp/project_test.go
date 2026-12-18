package codexmcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/codex-acp-go/appserver"
	"github.com/afrase/codex-acp-go/appserver/appservertest"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/testcheck"
)

// repo is a repository (a .git folder) with a nested folder pkg/sub, a
// .codex/config.toml at its root holding root (mode 0640; none for "-")
// and at pkg holding pkg (none for "-"); it returns the repository and
// the nested folder, both by their real paths.
func repo(t *testing.T, root, pkg string) (dir, sub string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	sub = filepath.Join(dir, "pkg", "sub")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644))
	testcheck.NoErr(t, os.MkdirAll(sub, 0o755))
	for at, text := range map[string]string{dir: root, filepath.Join(dir, "pkg"): pkg} {
		if text == "-" {
			continue
		}
		testcheck.NoErr(t, os.MkdirAll(filepath.Join(at, ".codex"), 0o755))
		testcheck.NoErr(t, os.WriteFile(filepath.Join(at, ".codex", "config.toml"), []byte(text), 0o640))
	}
	return dir, sub
}

// layerAt is the project layer of dir's .codex/config.toml, with config,
// untrusted when reason isn't "".
func layerAt(dir, config, reason string) map[string]any {
	l := map[string]any{"name": map[string]any{"type": "project", "dotCodexFolder": filepath.Join(dir, ".codex")}, "version": "v",
		"config": json.RawMessage(config), "disabledReason": nil}
	if reason != "" {
		l["disabledReason"] = reason
	}
	return l
}

const (
	seeds      = "# the garden\n[mcp_servers.seed-catalog]\nurl = \"http://h/mcp\"\nfrosting = \"kept\"\n"
	seedsLayer = `{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","frosting":"kept"}}}`
)

// A project's server is added to the root's .codex/config.toml, and any
// other change made in the file that has the server, a nested folder's
// too, each through Codex's writer on a copy whose app-server keeps its
// state in its own home; the file keeps its mode.
func TestAProjectChangeIsCodexsWriteOnACopy(t *testing.T) {
	ctx := context.Background()
	ovenAdded := seeds + "\n[mcp_servers.oven-timer]\ncommand = \"bake\"\n"
	ovenLayers := `{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","frosting":"kept"},"oven-timer":{"command":"bake"}}}`
	for _, c := range []struct {
		name          string
		root, pkg     string // the files before
		layers        func(dir string) []map[string]any
		do            func(c Codex, sub string) error
		file          string // the file changed, from the repository
		before, after string
		afterLayer    string
		want          []string
	}{
		{"add", seeds, "-", func(dir string) []map[string]any { return []map[string]any{layerAt(dir, seedsLayer, "")} },
			func(c Codex, sub string) error { return c.Add(ctx, sub, "project", "oven-timer", `{"command":"bake"}`) },
			".codex/config.toml", seeds, ovenAdded, ovenLayers, []string{`mcp_servers."oven-timer"={"command":"bake"}`}},
		{"edit in a nested folder's", "-", seeds, func(dir string) []map[string]any {
			return []map[string]any{layerAt(filepath.Join(dir, "pkg"), seedsLayer, ""), userLayer(`{}`)}
		}, func(c Codex, sub string) error {
			return c.Replace(ctx, sub, "project", "seed-catalog", `{"type":"http","url":"http://h/v2","frosting":"kept"}`)
		}, "pkg/.codex/config.toml", seeds, strings.Replace(seeds, "/mcp", "/v2", 1), `{"mcp_servers":{"seed-catalog":{"url":"http://h/v2","frosting":"kept"}}}`,
			[]string{`mcp_servers."seed-catalog"={"url":"http://h/v2","frosting":"kept"}`}},
		{"remove", seeds, "-", func(dir string) []map[string]any { return []map[string]any{layerAt(dir, seedsLayer, "")} },
			func(c Codex, sub string) error { return c.Remove(ctx, sub, "project", "seed-catalog") },
			".codex/config.toml", seeds, "", `{}`, []string{`mcp_servers."seed-catalog"=null`}},
		{"off", seeds, "-", func(dir string) []map[string]any { return []map[string]any{layerAt(dir, seedsLayer, "")} },
			func(c Codex, sub string) error { return c.SetOn(ctx, sub, "project", "seed-catalog", false) },
			".codex/config.toml", seeds, seeds + "enabled = false\n", `{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","frosting":"kept","enabled":false}}}`,
			[]string{`mcp_servers."seed-catalog".enabled=false`}},
		{"on", seeds + "enabled = false\n", "-", func(dir string) []map[string]any {
			return []map[string]any{layerAt(dir, `{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","frosting":"kept","enabled":false}}}`, "")}
		}, func(c Codex, sub string) error { return c.SetOn(ctx, sub, "project", "seed-catalog", true) },
			".codex/config.toml", seeds + "enabled = false\n", seeds, seedsLayer, []string{`mcp_servers."seed-catalog".enabled=null`}},
		// Your file turns it off: taking the key out would leave it off.
		{"on over yours off", seeds, "-", func(dir string) []map[string]any {
			return []map[string]any{layerAt(dir, seedsLayer, ""), userLayer(`{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","enabled":false}}}`)}
		}, func(c Codex, sub string) error { return c.SetOn(ctx, sub, "project", "seed-catalog", true) },
			".codex/config.toml", seeds, seeds + "enabled = true\n", `{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","frosting":"kept","enabled":true}}}`,
			[]string{`mcp_servers."seed-catalog".enabled=true`}},
	} {
		isolated(t, "")
		dir, sub := repo(t, c.root, c.pkg)
		w := newWriter(t, []string{c.after}, c.before, decodedLayer(t, c.layers(dir), c.file, dir), c.after, c.afterLayer)
		w.layers = c.layers(dir)
		if err := c.do(w.codex(), sub); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		path := filepath.Join(dir, c.file)
		fileIs(t, path, c.after)
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o640 {
			t.Errorf("%s: mode %v, %v", c.name, fi.Mode(), err)
		}
		if got := w.sent(); len(got) != 1 || !slices.Equal(got[0], c.want) {
			t.Errorf("%s: sent %q, want %q", c.name, got, c.want)
		}
		home := filepath.Dir(w.copied())
		if args := w.f.Spec().Args; !slices.Equal(args, copyArgs(home, true)) {
			t.Errorf("%s: the copy's app-server ran with %q", c.name, args)
		}
		fileIs(t, configFile(), "") // yours untouched
	}
}

// decodedLayer is the config of the layer of file (from dir) in layers,
// as the copy of that file reads: what config/read gives the copy before
// the change. None is {}.
func decodedLayer(t *testing.T, layers []map[string]any, file, dir string) string {
	t.Helper()
	for _, l := range layers {
		name, _ := l["name"].(map[string]any)
		if name["type"] == "project" && filepath.Join(name["dotCodexFolder"].(string), "config.toml") == filepath.Join(dir, file) {
			return string(l["config"].(json.RawMessage))
		}
	}
	return `{}`
}

// A project with no .codex folder gets one, 0755, its new config.toml
// 0644, at its root, also when the page is a folder below it.
func TestAProjectsFirstServerMakesItsFile(t *testing.T) {
	isolated(t, "")
	dir, sub := repo(t, "-", "-")
	added := "[mcp_servers.oven-timer]\ncommand = \"bake\"\n"
	w := newWriter(t, []string{added}, added, `{"mcp_servers":{"oven-timer":{"command":"bake"}}}`)
	w.layers = []map[string]any{userLayer(`{}`)}
	testcheck.NoErr(t, w.codex().Add(context.Background(), sub, "project", "oven-timer", `{"command":"bake"}`))
	path := filepath.Join(dir, ".codex", "config.toml")
	fileIs(t, path, added)
	for p, want := range map[string]os.FileMode{path: 0o644, filepath.Dir(path): 0o755} {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v, %v", p, fi.Mode(), err)
		}
	}
	if _, err := os.Stat(filepath.Join(sub, ".codex")); !os.IsNotExist(err) {
		t.Errorf("made the folder's own .codex: %v", err)
	}
}

// What can't be changed, or not safely, is refused naming the file, and
// nothing is written anywhere: a name the project has (add) or hasn't, a
// name in two of its files, a file Codex can't read as a copy, Codex's
// refusal, a link out of the project, a file changed meanwhile, and
// Codex's own home taken for a project's .codex.
func TestARefusedProjectChangeWritesNothing(t *testing.T) {
	ctx := context.Background()
	isolated(t, "")
	dir, sub := repo(t, seeds, seeds)
	rootFile, pkgFile := filepath.Join(dir, ".codex", "config.toml"), filepath.Join(dir, "pkg", ".codex", "config.toml")
	both := []map[string]any{layerAt(filepath.Join(dir, "pkg"), seedsLayer, ""), layerAt(dir, seedsLayer, "")}
	only := []map[string]any{layerAt(dir, seedsLayer, "")}
	for _, c := range []struct {
		layers []map[string]any
		do     func(Codex) error
		want   string
	}{
		{only, func(c Codex) error { return c.Add(ctx, sub, "project", "seed-catalog", `{"command":"x"}`) },
			rootFile + " already has a server named seed-catalog"},
		{only, func(c Codex) error { return c.Remove(ctx, sub, "project", "oven-timer") }, "the project has no server named oven-timer here"},
		{both, func(c Codex) error { return c.SetOn(ctx, sub, "project", "seed-catalog", false) },
			"seed-catalog is in more than one of the project's files (" + pkgFile + " and " + rootFile + "): change it in the one you mean yourself"},
		{[]map[string]any{layerAt(filepath.Join(t.TempDir(), "elsewhere"), seedsLayer, "")}, func(c Codex) error { return c.Remove(ctx, sub, "project", "seed-catalog") },
			"isn't in the project: change seed-catalog there yourself"},
		{only, func(c Codex) error { return c.Add(ctx, sub, "elsewhere", "oven-timer", `{"command":"x"}`) }, "Codex has no elsewhere servers"},
	} {
		w := newWriter(t, nil, seeds, seedsLayer)
		w.layers = c.layers
		if err := c.do(w.codex()); err == nil || !strings.HasSuffix(err.Error(), c.want) {
			t.Errorf("refused with %v, want %q", err, c.want)
		}
		if len(w.sent()) > 0 {
			t.Errorf("%q: Codex was asked to write %q", c.want, w.sent())
		}
	}

	// Codex can't read the copy: a key it takes only as a project's.
	w := newWriter(t, nil)
	w.layers = only
	err := w.codex().SetOn(ctx, sub, "project", "seed-catalog", false)
	q, ok := errors.AsType[*codexError](err)
	if !ok || !strings.HasPrefix(err.Error(), "Codex can't change "+rootFile+" through its own writer: it reads some of its keys only as a project's, "+
		"so nothing was saved. Change seed-catalog in it yourself (Codex says: failed to read configuration layers: "+rootFile+":3:2:") ||
		q.Logged() != "Codex can't read a copy of a project's config.toml" {
		t.Errorf("an unreadable copy: %v", err)
	}
	// Codex refuses the write (a dropped key of the wrong type).
	w = newWriter(t, nil, seeds, seedsLayer)
	w.layers = only
	w.refuse = "Invalid configuration: invalid type: string \"not-a-list\", expected a sequence\nin `notify`"
	err = w.codex().SetOn(ctx, sub, "project", "seed-catalog", false)
	if q, ok := errors.AsType[*codexError](err); !ok || q.Logged() != "Codex refused it" ||
		err.Error() != "Codex refused the change to "+rootFile+": invalid type: string \"••••\", expected a sequence in `notify`" {
		t.Errorf("Codex's refusal: %v", err)
	}
	// The file changed between the read and the swap.
	after := seeds + "enabled = false\n"
	w = newWriter(t, []string{after}, seeds, seedsLayer, after, `{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","frosting":"kept","enabled":false}}}`)
	w.layers = only
	w.during = func(int, string) { testcheck.NoErr(t, os.WriteFile(rootFile, []byte(seeds+"# theirs\n"), 0o640)) }
	if err := w.codex().SetOn(ctx, sub, "project", "seed-catalog", false); err == nil || err.Error() != rootFile+" changed while saving: try again" {
		t.Errorf("changed meanwhile: %v", err)
	}
	fileIs(t, rootFile, seeds+"# theirs\n")
	fileIs(t, pkgFile, seeds)

	// A .codex that links out of the project is never followed.
	outside := t.TempDir()
	victim := filepath.Join(outside, "config.toml")
	testcheck.NoErr(t, os.WriteFile(victim, []byte(seeds), 0o600))
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(dir, "pkg", ".codex")))
	testcheck.NoErr(t, os.Symlink(outside, filepath.Join(dir, "pkg", ".codex")))
	w = newWriter(t, []string{after}, seeds, seedsLayer, after, `{}`)
	w.layers = []map[string]any{layerAt(filepath.Join(dir, "pkg"), seedsLayer, "")}
	if err := w.codex().SetOn(ctx, sub, "project", "seed-catalog", false); err == nil ||
		err.Error() != pkgFile+" is a link out of its folder: Nushi changes it only inside the folder" {
		t.Errorf("a link out: %v", err)
	}
	fileIs(t, victim, seeds)

	// Codex's own home, met as a folder's .codex, is yours, not a project's.
	t.Setenv("CODEX_HOME", filepath.Join(dir, ".codex"))
	w = newWriter(t, nil, seeds, seedsLayer)
	w.layers = only
	if err := w.codex().SetOn(ctx, sub, "project", "seed-catalog", false); err == nil ||
		err.Error() != rootFile+" is your own config.toml, not a project's: add or change the server as yours" {
		t.Errorf("Codex's home: %v", err)
	}
	fileIs(t, rootFile, seeds+"# theirs\n")
}

// The root is the nearest folder with one of the markers your config
// names (.git by default: a folder with a HEAD, or a worktree's .git
// file), else the folder.
func TestTheProjectRootIsCodexs(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	sub := filepath.Join(dir, "pkg", "sub")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(sub, ".git"), 0o755))
	if got := projectRoot(sub, defaultMarkers); got != sub {
		t.Errorf("no marker: %s", got)
	}
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(dir, "pkg", ".git"), 0o755))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, "pkg", ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644))
	if got := projectRoot(sub, defaultMarkers); got != filepath.Join(dir, "pkg") {
		t.Errorf("a .git with a HEAD: %s", got)
	}
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(dir, "pkg", ".git")))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: elsewhere\n"), 0o644))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, "pkg", "garden.marker"), nil, 0o644))
	for _, c := range []struct {
		markers []string
		want    string
	}{{defaultMarkers, dir}, {[]string{"garden.marker"}, filepath.Join(dir, "pkg")}, {[]string{}, sub}} {
		if got := projectRoot(sub, c.markers); got != c.want {
			t.Errorf("%q: %s, want %s", c.markers, got, c.want)
		}
	}
	if got := folders(sub, dir); !slices.Equal(got, []string{sub, filepath.Join(dir, "pkg"), dir}) {
		t.Errorf("folders %q", got)
	}
	layers := []layer{{Config: json.RawMessage(`{"project_root_markers":["kept-in-project"]}`)}, {Config: json.RawMessage(`{"project_root_markers":["garden.marker"]}`)}}
	layers[0].Name.Type = "project"
	if got := markers(layers); !slices.Equal(got, []string{"garden.marker"}) {
		t.Errorf("markers %q", got)
	}
	if got := markers(nil); !slices.Equal(got, defaultMarkers) {
		t.Errorf("default markers %q", got)
	}
	if got := (Codex{}).Project(sub); got != dir {
		t.Errorf("Project %s", got)
	}
}

// A project's server is signed in to and out of from the folder, which
// Codex finds it from once your config.toml trusts it; in a folder Codex
// doesn't trust it's refused, nothing run. One of yours alone is still
// run in an empty folder.
func TestSigningInToAProjectsServer(t *testing.T) {
	ctx := context.Background()
	isolated(t, "")
	dir, sub := repo(t, seeds, "-")
	record := filepath.Join(t.TempDir(), "ran")
	trusted := []map[string]any{layerAt(dir, seedsLayer, ""), userLayer(`{"mcp_servers":{"oven-timer":{"url":"http://h/oven"}}}`)}
	c := selfCodex(t, record, false, trusted...)
	for _, do := range []func() error{
		func() error { return c.Login(ctx, sub, "seed-catalog") },
		func() error { return c.Logout(ctx, sub, "seed-catalog") },
	} {
		testcheck.NoErr(t, do())
		b, err := os.ReadFile(record)
		testcheck.NoErr(t, err)
		if lines := strings.Split(string(b), "\n"); lines[1] != sub || lines[2] != codex.Home() {
			t.Errorf("ran %q", lines)
		}
	}
	testcheck.NoErr(t, c.Login(ctx, sub, "oven-timer"))
	if b, _ := os.ReadFile(record); !strings.Contains(strings.Split(string(b), "\n")[1], tempPrefix) {
		t.Errorf("yours ran in %q", b)
	}
	testcheck.NoErr(t, os.Remove(record))
	c = selfCodex(t, record, false, layerAt(dir, seedsLayer, "To load project-local config, add "+dir+" as a trusted project"))
	want := "Codex signs in to a project's server only in a folder you trust in Codex: run codex in " + sub + " in a terminal and trust it, then try again"
	for _, do := range []func() error{
		func() error { return c.Login(ctx, sub, "seed-catalog") },
		func() error { return c.Logout(ctx, sub, "seed-catalog") },
	} {
		if err := do(); err == nil || err.Error() != want {
			t.Errorf("untrusted: %v", err)
		}
	}
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Errorf("codex ran: %v", err)
	}
}

// Whether Codex in a terminal trusts a folder is known only where it has
// a project's file: one listed with a disabledReason isn't trusted.
func TestAFoldersTrustIsCodexs(t *testing.T) {
	for _, c := range []struct {
		layers         []map[string]any
		trusted, known bool
	}{
		{[]map[string]any{layerAt("/garden", `{}`, ""), userLayer(`{}`)}, true, true},
		{[]map[string]any{layerAt("/garden", `{}`, "add /garden as a trusted project"), userLayer(`{}`)}, false, true},
		{[]map[string]any{userLayer(`{}`)}, false, false},
	} {
		folder := t.TempDir()
		cx := Codex{Run: fakeCodex(nil).Run, spawn: func(spec appserver.Spec) (appserver.Proc, error) {
			f := appservertest.New()
			readAs(f, c.layers...)
			return f.Spawn(spec)
		}}
		if trusted, known := cx.FolderTrust(folder); trusted != c.trusted || known != c.known {
			t.Errorf("%v: %v %v", c.layers[0]["disabledReason"], trusted, known)
		}
		if _, err := cx.Servers(folder); err != nil {
			t.Fatal(err)
		}
		if trusted, known := (Codex{}).FolderTrust(folder); trusted != c.trusted || known != c.known {
			t.Errorf("as listed: %v %v", trusted, known)
		}
	}
}

// A project's server merged with yours of its name (Codex merges the two
// key by key) must stay one kind: a command over your URL, or a URL over
// your command, is refused naming your file, nothing written; one of the
// same kind is added.
func TestAProjectServerMergedWithYoursKeepsOneKind(t *testing.T) {
	ctx := context.Background()
	isolated(t, "")
	dir, sub := repo(t, seeds, "-")
	yoursFile := configFile()
	for _, c := range []struct {
		layers []map[string]any
		do     func(Codex) error
		want   string
	}{
		{[]map[string]any{layerAt(dir, seedsLayer, ""), userLayer(`{"mcp_servers":{"oven-timer":{"url":"http://h/oven"}}}`)},
			func(c Codex) error { return c.Add(ctx, sub, "project", "oven-timer", `{"command":"bake"}`) },
			"Codex merges the project's oven-timer key by key with the one in " + yoursFile + ": its url doesn't go with a command, " +
				"and Codex would fail to start in this project, so nothing was saved. Use another name, or a server of the same kind as that one"},
		{[]map[string]any{userLayer(`{"mcp_servers":{"oven-timer":{"url":"http://h/oven"}}}`)},
			func(c Codex) error {
				return c.Add(ctx, sub, "project", "oven-timer", `{"command":"bake","args":["--crust"]}`)
			},
			"with the one in " + yoursFile + ": its url doesn't go with a command, "},
		{[]map[string]any{layerAt(dir, seedsLayer, ""), userLayer(`{"mcp_servers":{"seed-catalog":{"command":"seeds","env":{"ROW":"3"}}}}`)},
			func(c Codex) error {
				return c.Replace(ctx, sub, "project", "seed-catalog", `{"type":"http","url":"http://h/v2"}`)
			},
			"with the one in " + yoursFile + ": its command doesn't go with a url, "},
	} {
		w := newWriter(t, nil, seeds, seedsLayer)
		w.layers = c.layers
		err := c.do(w.codex())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("refused with %v, want %q", err, c.want)
		}
		if len(w.sent()) > 0 {
			t.Errorf("%q: Codex was asked to write %q", c.want, w.sent())
		}
	}
	fileIs(t, filepath.Join(dir, ".codex", "config.toml"), seeds)

	// One of the same kind merges fine, and is added.
	added := seeds + "\n[mcp_servers.oven-timer]\nurl = \"http://h/v2\"\n"
	w := newWriter(t, []string{added}, seeds, seedsLayer, added,
		`{"mcp_servers":{"seed-catalog":{"url":"http://h/mcp","frosting":"kept"},"oven-timer":{"url":"http://h/v2"}}}`)
	w.layers = []map[string]any{layerAt(dir, seedsLayer, ""), userLayer(`{"mcp_servers":{"oven-timer":{"url":"http://h/oven","bearer_token_env_var":"OVEN"}}}`)}
	testcheck.NoErr(t, w.codex().Add(ctx, sub, "project", "oven-timer", `{"type":"http","url":"http://h/v2"}`))
	fileIs(t, filepath.Join(dir, ".codex", "config.toml"), added)
}

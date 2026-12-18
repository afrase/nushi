package codexmcp

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/codex-acp-go/appserver"
	"github.com/afrase/codex-acp-go/appserver/appservertest"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/testcheck"
)

// writer is a fake Codex on a copy of config.toml: config/read gives the
// layer configs[the copy's text] (a text not there doesn't parse, as the
// writer's bug leaves it), and each config/batchWrite leaves writes[n] in
// the copy, or is refused with refuse (its COPY the copy's home). during
// runs at each write, before it. Before the copy, a fake Codex on its
// own home reads config.toml the same way, or answers home's layer.
type writer struct {
	f       *appservertest.Fake
	configs map[string]string
	writes  []string
	refuse  string
	home    string
	layers  []map[string]any // the home's layers, when set (a project's)
	during  func(n int, copied string)

	mu    sync.Mutex
	edits [][]edit
}

// newWriter is a writer whose copy starts as the path file, b0, and
// whose configs are text and layer config, by pairs.
func newWriter(t *testing.T, writes []string, pairs ...string) *writer {
	t.Helper()
	w := &writer{f: appservertest.New(), configs: map[string]string{"": `{}`}, writes: writes}
	for i := 0; i+1 < len(pairs); i += 2 {
		w.configs[pairs[i]] = pairs[i+1]
	}
	w.f.On("config/read", func(json.RawMessage) (any, error) { return w.read(w.copied()) })
	w.f.On("config/batchWrite", func(params json.RawMessage) (any, error) {
		var p struct {
			Edits []edit `json:"edits"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		w.mu.Lock()
		n := len(w.edits)
		w.edits = append(w.edits, p.Edits)
		w.mu.Unlock()
		if w.during != nil {
			w.during(n, w.copied())
		}
		if w.refuse != "" {
			return nil, &appserver.Error{Code: appserver.CodeInvalidRequest, Message: strings.ReplaceAll(w.refuse, "COPY", filepath.Dir(w.copied())),
				Data: json.RawMessage(`{"config_write_error_code":"configValidationError"}`)}
		}
		if err := os.WriteFile(w.copied(), []byte(w.writes[n]), 0o600); err != nil {
			return nil, err
		}
		return map[string]any{"status": "ok", "version": "v", "filePath": w.copied(), "overriddenMetadata": nil}, nil
	})
	return w
}

// read is config/read's answer on the config.toml at path, as the fake
// reads it.
func (w *writer) read(path string) (any, error) {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	config, ok := w.configs[string(b)]
	if !ok {
		return nil, &appserver.Error{Code: appserver.CodeInternal, Message: "failed to read configuration layers: " + path + ":3:2: key with no value, expected `=`"}
	}
	return map[string]any{"config": map[string]any{}, "origins": map[string]any{}, "layers": []any{userLayer(config)}}, nil
}

// copied is the copy's config.toml, in the home the fake was started on.
func (w *writer) copied() string {
	for _, kv := range w.f.Spec().Env {
		if home, ok := strings.CutPrefix(kv, "CODEX_HOME="); ok {
			return filepath.Join(home, "config.toml")
		}
	}
	return ""
}

// codex is Codex on the writer: its first app-server is the one on
// Codex's own home, every later one the copy's.
func (w *writer) codex() Codex {
	home := appservertest.New()
	home.On("config/read", func(json.RawMessage) (any, error) {
		if w.layers != nil {
			return map[string]any{"config": map[string]any{}, "origins": map[string]any{}, "layers": w.layers}, nil
		}
		if w.home != "" {
			return map[string]any{"config": map[string]any{}, "origins": map[string]any{}, "layers": []any{userLayer(w.home)}}, nil
		}
		return w.read(configFile())
	})
	c := fakeCodex(w.f)
	started := false
	c.spawn = func(spec appserver.Spec) (appserver.Proc, error) {
		if !started {
			started = true
			return home.Spawn(spec)
		}
		return w.f.Spawn(spec)
	}
	return c
}

// sent is each batch's edits, as "keyPath=value".
func (w *writer) sent() [][]string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out [][]string
	for _, batch := range w.edits {
		var b []string
		for _, e := range batch {
			if e.MergeStrategy != "replace" {
				b = append(b, "merge "+e.MergeStrategy)
			}
			b = append(b, e.KeyPath+"="+string(e.Value))
		}
		out = append(out, b)
	}
	return out
}

// isolated gives the test its own temp folder and Codex home's
// config.toml holding b0 (none when b0 is "-"), and returns its path.
func isolated(t *testing.T, b0 string) string {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	path := configFile()
	if b0 != "-" {
		testcheck.NoErr(t, os.WriteFile(path, []byte(b0), 0o644))
	}
	return path
}

func fileIs(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != want {
		t.Errorf("%s = %q, %v; want %q", filepath.Base(path), b, err, want)
	}
}

const (
	oven      = "# my servers\n[mcp_servers.oven-timer]\ncommand = \"bake\"\nunknown_thing = 1\n"
	ovenLayer = `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1}}}`
)

// Each change is Codex's writer's on a copy, checked by Codex reading it
// back, and lands in the path file, keeping its mode, as the edits say:
// a whole server, null to remove it, its enabled key alone.
func TestAChangeIsCodexsWriteOnACopy(t *testing.T) {
	ctx := context.Background()
	seeds := oven + "\n[mcp_servers.seed-catalog]\nurl = \"http://h/mcp\"\n"
	seedsLayer := `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1},"seed-catalog":{"url":"http://h/mcp","http_headers":{"X-Garden":"rose"}}}}`
	for _, c := range []struct {
		name         string
		do           func(Codex) error
		after, layer string
		want         []string
	}{
		{"add", func(c Codex) error {
			return c.Add(ctx, "/p", "user", "seed-catalog", `{"type":"http","url":"http://h/mcp","headers":{"X-Garden":"rose"},"env_vars":null}`)
		}, seeds, seedsLayer, []string{`mcp_servers."seed-catalog"={"url":"http://h/mcp","http_headers":{"X-Garden":"rose"}}`}},
		{"edit", func(c Codex) error {
			return c.Replace(ctx, "/p", "user", "oven-timer", `{"command":"bake","args":["-v"],"unknown_thing":1,"startup_timeout_sec":9.0}`)
		}, oven + "args = [\"-v\"]\n", `{"mcp_servers":{"oven-timer":{"command":"bake","args":["-v"],"unknown_thing":1,"startup_timeout_sec":9}}}`,
			[]string{`mcp_servers."oven-timer"={"command":"bake","args":["-v"],"startup_timeout_sec":9.0,"unknown_thing":1}`}},
		{"remove", func(c Codex) error { return c.Remove(ctx, "/p", "user", "oven-timer") },
			"", `{}`, []string{`mcp_servers."oven-timer"=null`}},
		{"off", func(c Codex) error { return c.SetOn(ctx, "/p", "user", "oven-timer", false) },
			oven + "enabled = false\n", `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`,
			[]string{`mcp_servers."oven-timer".enabled=false`}},
		{"on", func(c Codex) error { return c.SetOn(ctx, "/p", "user", "oven-timer", true) },
			"# my servers\n[mcp_servers.oven-timer]\ncommand = \"bake\"\n", `{"mcp_servers":{"oven-timer":{"command":"bake"}}}`,
			[]string{`mcp_servers."oven-timer".enabled=null`}},
	} {
		b0, layer0 := oven, ovenLayer
		if c.name == "on" {
			b0 = oven + "enabled = false\n"
			layer0 = `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`
			c.layer = `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1}}}`
		}
		path := isolated(t, b0)
		w := newWriter(t, []string{c.after}, b0, layer0, c.after, c.layer)
		if c.name == "remove" {
			w.configs[""] = `{}`
		}
		if err := c.do(w.codex()); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		fileIs(t, path, c.after)
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o644 {
			t.Errorf("%s: mode %v, %v", c.name, fi.Mode(), err)
		}
		if got := w.sent(); len(got) != 1 || !slices.Equal(got[0], c.want) {
			t.Errorf("%s: sent %q, want %q", c.name, got, c.want)
		}
		if _, err := os.Stat(filepath.Dir(w.f.Spec().Dir)); !os.IsNotExist(err) {
			t.Errorf("%s: the copy's folder is left: %v", c.name, err)
		}
	}
}

// A change Codex refuses, or that can't be made, writes nothing and
// says why; Codex's own words don't reach the log.
func TestARefusedChangeWritesNothing(t *testing.T) {
	ctx := context.Background()
	path := isolated(t, oven)
	if err := (Codex{}).Add(ctx, "/p", "user", "nushi", `{"command":"x"}`); err == nil ||
		err.Error() != "Codex chats in Nushi already have a server named nushi (Nushi's own tools); pick another name" {
		t.Errorf("nushi: %v", err)
	}
	for _, c := range []struct {
		do   func(Codex) error
		want string
	}{
		{func(c Codex) error { return c.Add(ctx, "/p", "user", "oven-timer", `{"command":"x"}`) }, "Codex already has a server of yours named oven-timer"},
		{func(c Codex) error { return c.Remove(ctx, "/p", "user", "seed-catalog") }, "Codex has no server of yours named seed-catalog"},
		{func(c Codex) error { return c.Replace(ctx, "/p", "user", "seed-catalog", `{"command":"x"}`) }, "Codex has no server of yours named seed-catalog"},
		{func(c Codex) error { return c.SetOn(ctx, "/p", "user", "seed-catalog", false) }, "Codex has no server of yours named seed-catalog"},
	} {
		w := newWriter(t, nil, oven, ovenLayer)
		if err := c.do(w.codex()); err == nil || err.Error() != c.want {
			t.Errorf("refused with %v, want %q", err, c.want)
		}
		if len(w.sent()) > 0 {
			t.Errorf("%q: Codex was asked to write %q", c.want, w.sent())
		}
	}
	w := newWriter(t, nil, oven, ovenLayer)
	w.refuse = "Invalid configuration: url is not supported for stdio\nin `mcp_servers.seed-catalog`"
	err := w.codex().Add(ctx, "/p", "user", "seed-catalog", `{"url":"http://h/mcp"}`)
	q, ok := errors.AsType[*codexError](err)
	if !ok || err.Error() != "Codex refused it: url is not supported for stdio in `mcp_servers.seed-catalog`" || q.Logged() != "Codex refused it" {
		t.Errorf("Codex's refusal: %v", err)
	}
	// Codex's words name your config.toml, not the copy, which is gone.
	w = newWriter(t, nil, oven, ovenLayer)
	w.refuse = "failed to write COPY/config.toml: denied"
	err = w.codex().Add(ctx, "/p", "user", "seed-catalog", `{"url":"http://h/mcp"}`)
	if err == nil || err.Error() != "Codex refused it: failed to write "+path+": denied" {
		t.Errorf("the copy's path: %v", err)
	}
	// One named nushi (added in a terminal) is removed or turned on, never
	// edited or turned off.
	for _, do := range []func() error{
		func() error { return (Codex{}).Replace(ctx, "/p", "user", "nushi", `{"command":"x"}`) },
		func() error { return (Codex{}).SetOn(ctx, "/p", "user", "nushi", false) },
	} {
		if err := do(); !errors.Is(err, errMergedIntoTools) {
			t.Errorf("nushi changed: %v", err)
		}
	}
	for _, config := range []string{`{"type":"sse","url":"http://h"}`, `{"command":"x","url":"http://h"}`, `{}`, `{"command":"x","headers":{"A":"b"}}`} {
		if err := (Codex{}).Add(ctx, "/p", "user", "seed-catalog", config); err == nil {
			t.Errorf("%s: taken", config)
		}
	}
	fileIs(t, path, oven)

	// A config.toml Codex can't read is said with its own path.
	bad := oven + "bad\n"
	path = isolated(t, bad)
	w = newWriter(t, nil, oven, ovenLayer)
	err = w.codex().Add(ctx, "/p", "user", "seed-catalog", `{"url":"http://h/mcp"}`)
	if err == nil || err.Error() != "Codex can't read its config: failed to read configuration layers: "+path+":3:2: key with no value, expected `=`" {
		t.Errorf("unreadable: %v", err)
	}
	// One Codex reads only in its own home says so.
	w = newWriter(t, nil, oven, ovenLayer)
	w.home = ovenLayer
	err = w.codex().Add(ctx, "/p", "user", "seed-catalog", `{"url":"http://h/mcp"}`)
	if q, ok := errors.AsType[*codexError](err); !ok || q.Logged() != "Codex can't read a copy of config.toml without the files beside it" ||
		err.Error() != "Codex can't read a copy of config.toml without the files beside it, so nothing was saved: change seed-catalog in "+path+
			" (Codex says: failed to read configuration layers: "+path+":3:2: key with no value, expected `=`)" {
		t.Errorf("only in its home: %v", err)
	}
	fileIs(t, path, bad)
}

// The files beside config.toml your config names (as Codex resolves
// them: an instructions file) are linked into the copy's home, a file at
// a time; a folder, or a file elsewhere, isn't.
func TestTheCopyHasTheFilesBesideIt(t *testing.T) {
	path := isolated(t, oven)
	home := filepath.Dir(path)
	testcheck.NoErr(t, os.WriteFile(filepath.Join(home, "instr.md"), []byte("knead gently"), 0o600))
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(home, "prompts", "log"), 0o700))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(home, "prompts", "compact.md"), []byte("short"), 0o600))
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.md")
	testcheck.NoErr(t, os.WriteFile(elsewhere, []byte("x"), 0o600))
	after := oven + "enabled = false\n"
	w := newWriter(t, []string{after}, oven, ovenLayer, after, `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`)
	q := strconv.Quote
	w.home = `{"model_instructions_file":` + q(filepath.Join(home, "instr.md")) + `,"profiles":{"garden":{"experimental_compact_prompt_file":` +
		q(filepath.Join(home, "prompts", "compact.md")) + `}},"log_dir":` + q(filepath.Join(home, "prompts", "log")) +
		`,"notify":[` + q(elsewhere) + `,` + q(filepath.Join(home, "missing.md")) + `,` + q(path) + `]}`
	w.during = func(_ int, copied string) {
		var linked []string
		_ = filepath.WalkDir(filepath.Dir(copied), func(p string, d fs.DirEntry, _ error) error {
			if d.Type()&fs.ModeSymlink != 0 {
				to, _ := os.Readlink(p)
				rel, _ := filepath.Rel(filepath.Dir(copied), p)
				linked = append(linked, rel+" -> "+to)
			}
			return nil
		})
		want := []string{"instr.md -> " + filepath.Join(codex.Home(), "instr.md"), filepath.Join("prompts", "compact.md") + " -> " + filepath.Join(codex.Home(), "prompts", "compact.md")}
		if !slices.Equal(linked, want) {
			t.Errorf("linked %q, want %q", linked, want)
		}
	}
	testcheck.NoErr(t, w.codex().SetOn(context.Background(), "/p", "user", "oven-timer", false))
	fileIs(t, path, after)
}

// A config.toml whose every line ends in CRLF keeps them through Codex's
// writer, which writes LF, unless Codex reads the CRLF text otherwise (a
// multi-line string's line ends are its value).
func TestCRLFLineEndsAreKept(t *testing.T) {
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	after := oven + "enabled = false\n"
	afterLayer := `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`
	path := isolated(t, crlf(oven))
	w := newWriter(t, []string{after}, crlf(oven), ovenLayer, after, afterLayer, crlf(after), afterLayer)
	testcheck.NoErr(t, w.codex().SetOn(context.Background(), "/p", "user", "oven-timer", false))
	fileIs(t, path, crlf(after))

	path = isolated(t, crlf(oven))
	w = newWriter(t, []string{after}, crlf(oven), ovenLayer, after, afterLayer, crlf(after), `{"x":"a\r\nb",`+afterLayer[1:])
	testcheck.NoErr(t, w.codex().SetOn(context.Background(), "/p", "user", "oven-timer", false))
	fileIs(t, path, after)

	mixed := "[mcp_servers.oven-timer]\r\ncommand = \"bake\"\nunknown_thing = 1\n"
	path = isolated(t, mixed)
	w = newWriter(t, []string{after}, mixed, ovenLayer, after, afterLayer)
	testcheck.NoErr(t, w.codex().SetOn(context.Background(), "/p", "user", "oven-timer", false))
	fileIs(t, path, after)
}

// An edit Codex's writer would break is made again on a fresh copy as a
// remove and an add, and lands; one broken both ways writes nothing.
func TestABrokenEditIsMadeAgainAsRemoveAndAdd(t *testing.T) {
	ctx := context.Background()
	b0 := "[mcp_servers.oven-timer]\n# above env\ncommand = \"bake\"\nenv = { BAKE_TOKEN = \"s3cret\" }\n\n[mcp_servers.seed-catalog]\nurl = \"http://h/mcp\"\n"
	layer0 := `{"mcp_servers":{"oven-timer":{"command":"bake","env":{"BAKE_TOKEN":"s3cret"}},"seed-catalog":{"url":"http://h/mcp"}}}`
	broken := "[# above env\nmcp_servers.oven-timer.env ]\n"
	moved := "[mcp_servers.seed-catalog]\nurl = \"http://h/mcp\"\n\n[mcp_servers.oven-timer]\ncommand = \"bake\"\nenv = { BAKE_TOKEN = \"n3w\" }\n"
	layer1 := `{"mcp_servers":{"oven-timer":{"command":"bake","env":{"BAKE_TOKEN":"n3w"}},"seed-catalog":{"url":"http://h/mcp"}}}`
	edit := `{"command":"bake","env":{"BAKE_TOKEN":"n3w"}}`

	path := isolated(t, b0)
	w := newWriter(t, []string{broken, moved}, b0, layer0, moved, layer1)
	w.during = func(n int, copied string) {
		if n == 1 {
			fileIs(t, copied, b0) // a fresh copy
		}
	}
	if err := w.codex().Replace(ctx, "/p", "user", "oven-timer", edit); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, moved)
	want := [][]string{{`mcp_servers."oven-timer"=` + edit}, {`mcp_servers."oven-timer"=null`, `mcp_servers."oven-timer"=` + edit}}
	if got := w.sent(); len(got) != 2 || !slices.Equal(got[0], want[0]) || !slices.Equal(got[1], want[1]) {
		t.Errorf("sent %q, want %q", got, want)
	}

	path = isolated(t, b0)
	w = newWriter(t, []string{broken, broken}, b0, layer0)
	err := w.codex().Replace(ctx, "/p", "user", "oven-timer", edit)
	if err == nil || err.Error() != "Codex's own config writer would leave config.toml broken, so nothing was saved: change oven-timer in "+path {
		t.Errorf("broken twice: %v", err)
	}
	fileIs(t, path, b0)

	path = isolated(t, oven)
	w = newWriter(t, []string{oven + "x = 1\n"}, oven, ovenLayer, oven+"x = 1\n", `{"x":1,`+ovenLayer[1:])
	err = w.codex().Add(ctx, "/p", "user", "seed-catalog", `{"url":"http://h/mcp"}`)
	if err == nil || !strings.HasPrefix(err.Error(), "Codex's own config writer would save it otherwise than asked, so nothing was saved:") {
		t.Errorf("otherwise than asked: %v", err)
	}
	if len(w.sent()) != 1 {
		t.Errorf("an add made again: %q", w.sent())
	}
	fileIs(t, path, oven)
}

// The path file is replaced only if it still holds what the copy was
// made from; a link is followed, a missing file made private, and a
// killed daemon's old copy removed.
func TestTheSwapGuardsTheRealFile(t *testing.T) {
	ctx := context.Background()
	after := oven + "enabled = false\n"
	afterLayer := `{"mcp_servers":{"oven-timer":{"command":"bake","unknown_thing":1,"enabled":false}}}`
	path := isolated(t, oven)
	w := newWriter(t, []string{after}, oven, ovenLayer, after, afterLayer)
	w.during = func(int, string) { testcheck.NoErr(t, os.WriteFile(path, []byte(oven+"# theirs\n"), 0o644)) }
	if err := w.codex().SetOn(ctx, "/p", "user", "oven-timer", false); err == nil || err.Error() != "config.toml changed while saving: try again" {
		t.Errorf("changed meanwhile: %v", err)
	}
	fileIs(t, path, oven+"# theirs\n")

	path = isolated(t, "-")
	dotfiles := filepath.Join(t.TempDir(), "codex.toml")
	testcheck.NoErr(t, os.WriteFile(dotfiles, []byte(oven), 0o640))
	testcheck.NoErr(t, os.Symlink(dotfiles, path))
	w = newWriter(t, []string{after}, oven, ovenLayer, after, afterLayer)
	testcheck.NoErr(t, w.codex().SetOn(ctx, "/p", "user", "oven-timer", false))
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v %v", fi, err)
	}
	fileIs(t, dotfiles, after)
	if fi, _ := os.Stat(dotfiles); fi.Mode().Perm() != 0o640 {
		t.Errorf("the linked file's mode is %v", fi.Mode())
	}

	path = isolated(t, "-")
	stale, fresh := filepath.Join(os.TempDir(), tempPrefix+"stale"), filepath.Join(os.TempDir(), tempPrefix+"fresh")
	for _, d := range []string{stale, fresh} {
		testcheck.NoErr(t, os.MkdirAll(filepath.Join(d, "home"), 0o700))
	}
	long := time.Now().Add(-staleAfter - time.Minute)
	testcheck.NoErr(t, os.Chtimes(stale, long, long))
	added := "[mcp_servers.oven-timer]\ncommand = \"bake\"\n"
	w = newWriter(t, []string{added}, added, `{"mcp_servers":{"oven-timer":{"command":"bake"}}}`)
	testcheck.NoErr(t, w.codex().Add(ctx, "/p", "user", "oven-timer", `{"command":"bake"}`))
	fileIs(t, path, added)
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("a new config.toml: %v, %v", fi.Mode(), err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a killed daemon's copy is left: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("a running list's folder was removed: %v", err)
	}
}

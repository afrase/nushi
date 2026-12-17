package codexmcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/codex-acp-go/appserver"
	"github.com/afrase/codex-acp-go/appserver/appservertest"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/model"
)

// fakeCodex is Codex on f, a fake app-server, run as the chats' codex.
func fakeCodex(f *appservertest.Fake) Codex {
	return Codex{Run: func() (model.AgentRun, error) {
		return model.AgentRun{CLI: "/fake/bin/codex", Env: []string{"PATH=/fake/bin", "CODEX_HOME=/elsewhere"}}, nil
	}, spawn: f.Spawn}
}

// userLayer is your config.toml's layer, with config.
func userLayer(config string) map[string]any {
	return map[string]any{"name": map[string]any{"type": "user", "file": filepath.Join(codex.Home(), "config.toml"), "profile": nil},
		"version": "sha256:1", "config": json.RawMessage(config), "disabledReason": nil}
}

// readAs scripts f's config/read to answer layers.
func readAs(f *appservertest.Fake, layers ...map[string]any) {
	f.On("config/read", appservertest.Reply(map[string]any{"config": map[string]any{}, "origins": map[string]any{}, "layers": layers}))
}

// row is a server as a test reads it.
func row(sv model.MCPServer) string {
	return fmt.Sprintf("%s %s %s shadowed=%v off=%v held=%q %s", sv.Scope, sv.Name, sv.Source, sv.Shadowed, sv.Off, sv.Held, sv.Config)
}

// Servers lists each layer config/read gives the folder, highest first:
// a project's, read-only, shadowing yours of its name; yours; a
// profile's and the system's as other. Each config is in the form's
// shape, its numbers as written.
func TestServersAreCodexsLayers(t *testing.T) {
	f := appservertest.New()
	readAs(f,
		map[string]any{"name": map[string]any{"type": "project", "dotCodexFolder": "/p/.codex"}, "version": "v", "disabledReason": "not trusted",
			"config": json.RawMessage(`{"mcp_servers":{"recipe-box":{"command":"bake","args":[]},"oven-timer":{"command":"echo"}}}`)},
		userLayer(`{"model":"m","mcp_servers":{"oven-timer":{"command":"python3","args":["-I","oven.py"],"env":{"BAKE_TOKEN":"s3cret"},"enabled":false,"startup_timeout_sec":9.0,"unknown_thing":"kept"},`+
			`"seed-catalog":{"url":"http://127.0.0.1:9/mcp","http_headers":{"X-Garden":"rose"},"bearer_token_env_var":"SEED_TOKEN","enabled":false,"tool_timeout_sec":30},`+
			`"flour.scale":{"command":"scale","env":{}}}}`),
		map[string]any{"name": map[string]any{"type": "user", "file": "/h/garden.config.toml", "profile": "garden"}, "version": "v",
			"config": json.RawMessage(`{"mcp_servers":{"seed-catalog":{"enabled":true}}}`)},
		map[string]any{"name": map[string]any{"type": "system", "file": "/etc/codex/config.toml"}, "version": "v",
			"config": json.RawMessage(`{"mcp_servers":{"pantry":{"url":"https://pantry.example/mcp"}}}`)},
		map[string]any{"name": map[string]any{"type": "mdm", "domain": "d", "key": "k"}, "version": "v", "config": json.RawMessage(`{}`)},
	)
	got, err := fakeCodex(f).Servers("/p")
	if err != nil {
		t.Fatal(err)
	}
	user := filepath.Join(codex.Home(), "config.toml")
	want := []string{
		// Off as Codex merges it: your file turns the project's off too.
		`project oven-timer /p/.codex/config.toml shadowed=false off=true held="Set in the project's .codex/config.toml" {"command":"echo"}`,
		`project recipe-box /p/.codex/config.toml shadowed=false off=false held="Set in the project's .codex/config.toml" {"command":"bake"}`,
		`user flour.scale ` + user + ` shadowed=false off=false held="" {"command":"scale"}`,
		`user oven-timer ` + user + ` shadowed=true off=true held="" {"args":["-I","oven.py"],"command":"python3","enabled":false,"env":{"BAKE_TOKEN":"s3cret"},"startup_timeout_sec":9.0,"unknown_thing":"kept"}`,
		`user seed-catalog ` + user + ` shadowed=false off=true held="" {"bearer_token_env_var":"SEED_TOKEN","enabled":false,"headers":{"X-Garden":"rose"},"tool_timeout_sec":30,"type":"http","url":"http://127.0.0.1:9/mcp"}`,
		`other seed-catalog /h/garden.config.toml shadowed=true off=false held="Set outside your config.toml" {"enabled":true}`,
		`other pantry /etc/codex/config.toml shadowed=false off=false held="Set outside your config.toml" {"type":"http","url":"https://pantry.example/mcp"}`,
	}
	var rows []string
	for _, sv := range got {
		rows = append(rows, row(sv))
	}
	if !slices.Equal(rows, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	var p struct {
		IncludeLayers bool   `json:"includeLayers"`
		Cwd           string `json:"cwd"`
	}
	if err := json.Unmarshal(f.Calls("config/read")[0], &p); err != nil || !p.IncludeLayers || p.Cwd != "/p" {
		t.Errorf("config/read %s", f.Calls("config/read")[0])
	}
	spec := f.Spec()
	if !slices.Contains(spec.Env, "CODEX_HOME="+codex.Home()) || slices.Contains(spec.Env, "CODEX_HOME=/elsewhere") ||
		!slices.Equal(spec.Args, []string{"app-server"}) || spec.Path != "/fake/bin/codex" {
		t.Errorf("started %+v", spec)
	}
	if !strings.Contains(filepath.Base(filepath.Dir(spec.Dir)), tempPrefix) {
		t.Errorf("ran in %s, not a temp folder of its own", spec.Dir)
	}
	if _, err := os.Stat(filepath.Dir(spec.Dir)); !os.IsNotExist(err) {
		t.Errorf("its temp folder is left: %v", err)
	}
	select {
	case <-f.Exited():
	default:
		t.Error("the app-server wasn't stopped")
	}
}

// A Codex too old for config/read says to update it, as JSON-RPC says it
// or as Codex does; one that can't read its config says Codex's words,
// a quoted value masked, which the log doesn't get.
func TestAListThatFailsSaysWhy(t *testing.T) {
	f := appservertest.New() // fake-codex/0.163.0, no config/read
	if _, err := fakeCodex(f).Servers("/p"); err == nil || err.Error() != "Codex 0.163.0 can't list its MCP servers for Nushi: update Codex" {
		t.Errorf("too old: %v", err)
	}
	f = appservertest.New()
	f.On("config/read", appservertest.Fail(appserver.CodeInvalidRequest,
		"Invalid request: unknown variant `config/read`, expected one of `initialize`, `thread/start`, `thread/resume`", nil))
	if _, err := fakeCodex(f).Servers("/p"); err == nil || err.Error() != "Codex 0.163.0 can't list its MCP servers for Nushi: update Codex" {
		t.Errorf("too old, in Codex's words: %v", err)
	}
	f = appservertest.New()
	f.On("config/read", appservertest.Fail(appserver.CodeInternal, "failed to read configuration layers: /h/config.toml:3:9: invalid string \"s3cret\nmore", nil))
	_, err := fakeCodex(f).Servers("/p")
	q, ok := errors.AsType[*codexError](err)
	if !ok || err.Error() != `Codex can't read its config: failed to read configuration layers: /h/config.toml:3:9: invalid string "••••"` ||
		q.Logged() != "Codex can't read its config" {
		t.Errorf("unreadable: %v", err)
	}
	// Codex 0.172.0's words on a key of the wrong type quote its value.
	f = appservertest.New()
	f.On("config/read", appservertest.Fail(appserver.CodeInternal,
		"invalid configuration: invalid type: string \"OVEN_TOKEN=s3cretdough\", expected a map\nin `mcp_servers.oven-timer.env`\n", nil))
	_, err = fakeCodex(f).Servers("/p")
	if err == nil || err.Error() != "Codex can't read its config: invalid configuration: invalid type: string \"••••\", expected a map in `mcp_servers.oven-timer.env`" {
		t.Errorf("mistyped: %v", err)
	}
	if _, err := (Codex{}).Servers("/p"); err == nil || err.Error() != "Codex isn't set up" {
		t.Errorf("no run: %v", err)
	}
	missing := errors.New("codex isn't installed")
	if _, err := (Codex{Run: func() (model.AgentRun, error) { return model.AgentRun{}, missing }}).Servers("/p"); !errors.Is(err, missing) {
		t.Errorf("no codex: %v", err)
	}
}

// shown is the form's shape of a server Codex keeps; what it can't read
// as one is left as stored.
func TestShownIsTheFormsShape(t *testing.T) {
	for raw, want := range map[string]string{
		`{"url":"https://h/mcp","http_headers":{"A":"b"}}`:              `{"headers":{"A":"b"},"type":"http","url":"https://h/mcp"}`,
		`{"command":"x","args":[],"env":{},"cwd":"/w","enabled":true}`:  `{"command":"x","cwd":"/w","enabled":true}`,
		`{"url":"https://h/mcp","http_headers":{}}`:                     `{"type":"http","url":"https://h/mcp"}`,
		`{"command":"x","startup_timeout_sec":9}`:                       `{"command":"x","startup_timeout_sec":9}`,
		`{"url":"https://h/mcp","headers":{"A":"b"},"http_headers":{}}`: `{"url":"https://h/mcp","headers":{"A":"b"},"http_headers":{}}`,
		`[1]`: `[1]`,
	} {
		if got := shown(json.RawMessage(raw)); got != want {
			t.Errorf("shown(%s) = %s, want %s", raw, got, want)
		}
	}
}

// A name is Codex's: letters, digits and - _ : @ / ., not starting with -.
func TestANameIsCodexs(t *testing.T) {
	for _, name := range []string{"oven-timer", "flour.scale", "garden/seed:catalog@2", "_pantry"} {
		if err := (Codex{}).NameError(name); err != nil {
			t.Errorf("%q refused: %v", name, err)
		}
	}
	for _, name := range []string{"", "-x", "oven timer", `a"b`, "a\\b", "a]b", "é"} {
		if (Codex{}).NameError(name) == nil {
			t.Errorf("%q taken", name)
		}
	}
}

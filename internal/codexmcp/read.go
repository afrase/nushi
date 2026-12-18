package codexmcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/model"
)

// readFor bounds a list: an app-server start and one config/read, about
// 0.1 s (docs/facts/codex.md).
var readFor = 20 * time.Second

// layer is one of config/read's layers: where it comes from, and its
// config as Codex parsed it (its numbers as written: json.RawMessage).
type layer struct {
	Name struct {
		Type           string  `json:"type"`
		File           string  `json:"file"`
		Profile        *string `json:"profile"`
		DotCodexFolder string  `json:"dotCodexFolder"`
	} `json:"name"`
	Config json.RawMessage `json:"config"`
	// DisabledReason is why Codex in a terminal doesn't load the layer
	// (a project's in a folder your config.toml doesn't trust).
	DisabledReason *string `json:"disabledReason"`
}

// yours says l is your config.toml: the user layer without a profile.
func (l layer) yours() bool { return l.Name.Type == "user" && l.Name.Profile == nil }

// servers are l's [mcp_servers] by name, as Codex parsed them.
func (l layer) servers() map[string]json.RawMessage {
	var c struct {
		Servers map[string]json.RawMessage `json:"mcp_servers"`
	}
	_ = json.Unmarshal(l.Config, &c) // Codex parsed it: an mcp_servers that isn't a table it refuses
	return c.Servers
}

// readWhat is what an error reading the config says before Codex's
// words.
const readWhat = "Codex can't read its config"

// layers is config/read's layers for cwd ("": none's), highest first:
// each file Codex parsed by its own rules, nothing run (a folder nobody
// trusted is parsed too).
func (s *session) layers(ctx context.Context, cwd string) ([]layer, error) {
	params := struct {
		IncludeLayers bool   `json:"includeLayers"`
		Cwd           string `json:"cwd,omitempty"`
	}{IncludeLayers: true, Cwd: cwd}
	var r struct {
		Layers []layer `json:"layers"`
	}
	err := s.call(ctx, "list", "config/read", params, &r)
	if e, ok := errors.AsType[*appserver.Error](err); ok {
		return nil, s.configSaid(readWhat, e.Message)
	}
	return r.Layers, err
}

// Servers returns the servers Codex gives folder, layer by layer as
// config/read says them, highest first, each layer's by name: a
// project's .codex/config.toml (scope "project"), your config.toml
// ("user"), and every other
// layer (a profile's, the system's, a managed one: "other"). A name a
// higher layer has too is shadowed: Codex merges the two key by key, the
// higher one's keys winning, and the row shows that one's own keys. The
// row Codex uses is off as the merge says, by the highest layer that
// sets "enabled"; a shadowed one as its own file says, which its switch
// changes.
func (c Codex) Servers(folder string) ([]model.MCPServer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readFor)
	defer cancel()
	s, err := c.start(ctx, codex.Home(), nil)
	if err != nil {
		return nil, err
	}
	defer s.close()
	layers, err := s.layers(ctx, folder)
	if err != nil {
		return nil, err
	}
	trusted, known := trustOf(layers)
	trustSeen.Store(folder, [2]bool{trusted, known})
	return rows(layers), nil
}

// rows are layers' servers as the page lists them (Servers).
func rows(layers []layer) []model.MCPServer {
	var out []model.MCPServer
	seen := map[string]bool{}
	enabled := map[string]bool{} // as merged: the highest layer's that sets it
	for _, l := range layers {
		for name, raw := range l.servers() {
			if _, ok := enabled[name]; !ok {
				if on := enabledOf(raw); on != nil {
					enabled[name] = *on
				}
			}
		}
	}
	for _, l := range layers {
		servers := l.servers()
		scope, source, held := "other", cmp.Or(l.Name.File, l.Name.Type), "Set outside your config.toml"
		switch {
		case l.Name.Type == "project":
			scope, source, held = "project", sourceOf(l), ""
		case l.yours():
			scope, held = "user", ""
		}
		for _, name := range slices.Sorted(maps.Keys(servers)) {
			raw := servers[name]
			isOff := off(raw)
			if on, ok := enabled[name]; ok && !seen[name] {
				isOff = !on
			}
			out = append(out, model.MCPServer{Name: name, Scope: scope, Source: source, Config: shown(raw),
				Shadowed: seen[name], Off: isOff, Held: held})
			seen[name] = true
		}
	}
	return out
}

// off says a server's "enabled" is false.
func off(raw json.RawMessage) bool {
	on := enabledOf(raw)
	return on != nil && !*on
}

// enabledOf is a server's "enabled", nil when it doesn't set it.
func enabledOf(raw json.RawMessage) *bool {
	var e struct {
		Enabled *bool `json:"enabled"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return nil
	}
	return e.Enabled
}

// shown is a server's config in the shape Nushi's form writes, as
// Claude's: "http_headers" is "headers", a URL's server says "type"
// "http" (Codex's only HTTP), a command's no type, as stdio; an empty
// "args", "env" or "headers" goes as the form leaves it out. Every other
// key stays as stored ("bearer_token_env_var", "env_vars", "cwd",
// timeouts, tool lists, "oauth", "enabled", unknown keys), numbers as
// written, so an edit sends it back as it was (entryOf). What isn't an
// object, or has a "headers" of its own, is left as stored.
func shown(raw json.RawMessage) string {
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg == nil {
		return string(raw)
	}
	if _, ok := cfg["headers"]; ok {
		return string(raw)
	}
	if h, ok := cfg["http_headers"]; ok {
		cfg["headers"] = h
		delete(cfg, "http_headers")
	}
	for _, key := range []string{"args", "env", "headers"} {
		if v, ok := cfg[key]; ok && empty(v) {
			delete(cfg, key)
		}
	}
	if _, ok := cfg["url"]; ok {
		cfg["type"] = json.RawMessage(`"http"`)
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return string(raw)
	}
	return string(b)
}

// empty says v is null, [] or {}.
func empty(v json.RawMessage) bool {
	v = bytes.TrimSpace(v)
	if string(v) == "null" {
		return true
	}
	var a []json.RawMessage
	if json.Unmarshal(v, &a) == nil {
		return len(a) == 0
	}
	var m map[string]json.RawMessage
	return json.Unmarshal(v, &m) == nil && len(m) == 0
}

// Package freehandmcp shows and changes the MCP servers Freehand uses
// (Freehand 0.1.3; docs/facts/freehand.md's Your MCP servers): yours,
// "mcp_servers" in $FREEHAND_HOME/config.json, the only ones it reads (no
// project's, no session's). A server is a command ("command", "args",
// "env", "persistent") or a Streamable HTTP URL ("url", "headers"); it
// has no off switch, no legacy SSE and no sign-in.
//
// Nushi never writes that file (ADR 0162): it reads it, and adds,
// replaces and removes a server by running Freehand's own `freehand mcp
// add` and `freehand mcp remove` (change.go). It checks a server with
// `freehand mcp tools NAME --json` (check.go). A change reaches new
// Freehand sessions, and a running chat's Reload.
package freehandmcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/model"
)

// Freehand is Freehand's MCP config.
type Freehand struct {
	// Run finds the freehand the chats run and their environment, for the
	// commands that check and change the servers, or why Freehand can't
	// run.
	Run func() (model.AgentRun, error)
}

// file is Freehand's config.json, where it keeps your servers.
func file() string { return filepath.Join(freehand.Home(), "config.json") }

// read returns your servers by name, as stored; none without the file or
// the key. A file that isn't JSON, or a key that isn't an object, is an
// error. The file is only read, never written (the package's comment).
func read() (map[string]json.RawMessage, error) {
	var s struct {
		Servers map[string]json.RawMessage `json:"mcp_servers"`
	}
	err := jsonsettings.Read(file(), &s)
	return s.Servers, err
}

// Servers returns your servers, sorted by name, in user scope: Freehand's
// are the same in every folder. Each config is in the shape Nushi's form
// writes (shown), which Add turns into `freehand mcp add`'s arguments.
func (Freehand) Servers(string) ([]model.MCPServer, error) {
	servers, err := read()
	if err != nil {
		return nil, err
	}
	out := make([]model.MCPServer, 0, len(servers))
	for name, raw := range servers {
		out = append(out, model.MCPServer{Name: name, Scope: "user", Source: file(), Config: shown(raw)})
	}
	slices.SortFunc(out, func(a, b model.MCPServer) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

// entry is what Freehand reads of a server's entry to decide what it is
// (mcp.servers, mcp.open_client): a command or a URL, by Python's truth.
type entry struct {
	counted    bool // an object with a command or a URL: else Freehand skips it
	url        bool // a URL's server: the URL wins over a command
	persistent bool // a command's server Freehand keeps running in the background
	secrets    []string
}

// parse reads raw as Freehand does: an entry counts only as an object
// with a true "command" or "url"; secrets are its env and header values,
// which a check's words are cleared of.
func parse(raw json.RawMessage) entry {
	var e struct {
		Command, URL, Persistent, Env, Headers json.RawMessage
	}
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || json.Unmarshal(raw, &e) != nil {
		return entry{}
	}
	got := entry{url: truthy(e.URL), persistent: truthy(e.Persistent)}
	got.counted = got.url || truthy(e.Command)
	for _, pairs := range []json.RawMessage{e.Env, e.Headers} {
		var m map[string]json.RawMessage
		_ = json.Unmarshal(pairs, &m) // not an object: no values to clear
		for _, v := range m {
			var s string
			if json.Unmarshal(v, &s) == nil {
				got.secrets = append(got.secrets, s)
			}
		}
	}
	return got
}

// truthy is Python's truth of a JSON value: false for none, null, false,
// zero, "", [] and {}.
func truthy(v json.RawMessage) bool {
	v = bytes.TrimSpace(v)
	if len(v) == 0 {
		return false
	}
	switch v[0] {
	case 'n', 'f':
		return false
	case 't':
		return true
	case '"':
		var s string
		return json.Unmarshal(v, &s) == nil && s != ""
	case '[':
		var a []json.RawMessage
		return json.Unmarshal(v, &a) == nil && len(a) > 0
	case '{':
		var m map[string]json.RawMessage
		return json.Unmarshal(v, &m) == nil && len(m) > 0
	}
	f, err := strconv.ParseFloat(string(v), 64)
	return err == nil && f != 0
}

// shown is a server's config in the shape Nushi's form writes, as Claude
// says it: a URL's server says "type" "http" (Freehand's only HTTP), a
// command's none, as stdio; the empty "args" Freehand writes for every
// command, and an empty "env" or "headers", go as the form leaves them
// out. Every other key stays as stored ("persistent", a "cwd" written by
// hand), so an edit that can't carry one is refused rather than losing
// it (change.go). What isn't an object is left as stored.
func shown(raw json.RawMessage) string {
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg == nil {
		return string(raw)
	}
	for _, key := range []string{"args", "env", "headers"} {
		if v, ok := cfg[key]; ok && !truthy(v) {
			delete(cfg, key)
		}
	}
	if truthy(cfg["url"]) {
		cfg["type"] = json.RawMessage(`"http"`)
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return string(raw)
	}
	return string(b)
}

// Project is folder: Freehand's servers don't depend on it.
func (Freehand) Project(folder string) string { return folder }

// SetOn is refused: Freehand has no off switch for a server.
func (Freehand) SetOn(context.Context, string, string, string, bool) error {
	return errors.New("Freehand can't turn a server off: remove it instead")
}

// errNoSignIn is why Login and Logout are refused.
var errNoSignIn = errors.New("Freehand has no sign-in for MCP servers: give the server's headers instead")

// Login is refused: Freehand sends only a server's static headers.
func (Freehand) Login(context.Context, string, string) error { return errNoSignIn }

// Logout is refused, as Login.
func (Freehand) Logout(context.Context, string, string) error { return errNoSignIn }

// Shape is yours alone: all Freehand reads, with no off switch, legacy
// SSE or sign-in (mcp.Config).
func (Freehand) Shape() model.MCPShape {
	return model.MCPShape{Scopes: []string{"user"}, NoSignIn: true}
}

// ChecksInFolder is false: Check runs freehand in an empty temp folder,
// never in the folder named (mcp.Config).
func (Freehand) ChecksInFolder() bool { return false }

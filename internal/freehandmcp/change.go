package freehandmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/filelock"
	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/jsonsettings"
)

// Nushi changes your servers by writing mcp_servers in config.json
// itself, as Freehand's own `freehand mcp add` and `remove` do
// (session.save_setting; ADR 0163): under Freehand's lock, the file read
// again inside it, every other key and server kept as written, the file
// replaced at once with its mode (jsonsettings), in Freehand's format
// (one-space levels, a final line break). Running Freehand's command
// instead would put a server's env and header values, its tokens, on a
// command line every process of yours can read.
//
// Freehand's save_setting also copies the top-level connection keys into
// the active connection's profile (sync_connection). A change of
// mcp_servers alone changes none of those keys, so there is nothing to
// copy: Freehand's next write of the file does it as ever.

// lock takes Freehand's lock (a seam for the tests, which see it taken),
// and lockWait is the longest a change waits for it: Freehand holds it
// for one read and write of config.json.
var (
	lock     = filelock.Lock
	lockWait = 5 * time.Second
)

// errScope is why another scope than yours is refused.
var errScope = errors.New("Freehand reads no project's MCP servers: add it for you (user)")

// freehandName is the name `freehand mcp add` takes.
var freehandName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// NameError says why Freehand doesn't take name, or nil: a name
// `freehand mcp add` takes ("." included) is one Nushi adds, edits and
// removes too (mcp's namer).
func (Freehand) NameError(name string) error {
	if !freehandName.MatchString(name) {
		return errors.New("a Freehand server's name can only have letters, digits, ., - and _, and starts with a letter or digit")
	}
	return nil
}

// toolsServer is the name a chat gives Nushi's own tools server
// (chats.ToolsServer; this package is below the features). Freehand refuses
// a session whose client names a server as one of the user's, so a server
// of that name in config.json would stop every Freehand chat from starting.
const toolsServer = "nushi"

// Add adds a server to config.json. A name already there is refused, and
// so is [toolsServer].
func (Freehand) Add(_ context.Context, _, scope, name, config string) error {
	if name == toolsServer {
		return fmt.Errorf("Freehand chats in Nushi already have a server named %s (Nushi's own tools); pick another name", name)
	}
	entry, err := prepare(scope, name, config)
	if err != nil {
		return err
	}
	return change(func(servers map[string]json.RawMessage) error {
		if _, ok := servers[name]; ok {
			return fmt.Errorf("Freehand already has a server named %s", name)
		}
		servers[name] = entry
		return nil
	})
}

// Replace changes a server's config in one write, so nothing between a
// remove and an add can lose it (mcp's replacer). Its keys that the new
// config keeps as they were stay as written, Nushi's form sending back
// those it doesn't show ("cwd", "persistent").
func (Freehand) Replace(_ context.Context, _, scope, name, config string) error {
	entry, err := prepare(scope, name, config)
	if err != nil {
		return err
	}
	return change(func(servers map[string]json.RawMessage) error {
		if _, ok := servers[name]; !ok {
			return fmt.Errorf("Freehand has no server named %s", name)
		}
		servers[name] = entry
		return nil
	})
}

// Remove takes a server out of config.json, whatever its entry holds (as
// `freehand mcp remove` does, an entry Freehand skips included).
func (Freehand) Remove(_ context.Context, _, scope, name string) error {
	if scope != "user" {
		return errScope
	}
	return change(func(servers map[string]json.RawMessage) error {
		if _, ok := servers[name]; !ok {
			return fmt.Errorf("Freehand has no server named %s", name)
		}
		delete(servers, name)
		return nil
	})
}

// prepare refuses another scope than yours and a name Freehand doesn't
// take, and returns config as Freehand's entry.
func prepare(scope, name, config string) (json.RawMessage, error) {
	if scope != "user" {
		return nil, errScope
	}
	if err := (Freehand{}).NameError(name); err != nil {
		return nil, err
	}
	return entryOf(config)
}

// change changes mcp_servers alone, under Freehand's lock, the file
// read again inside it. A file that isn't JSON, or whose mcp_servers
// isn't an object, is refused, naming the file, and left as it was;
// a link (your dotfiles') is followed to the file it points at, as
// every agent's settings are (jsonsettings.Edit), where Freehand's own
// write would put a file in the link's place. Freehand's home is made
// first, private, when it is missing, since its lock file is there.
func change(edit func(map[string]json.RawMessage) error) error {
	home := freehand.Home()
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(home, "config.lock"), lockWait)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = jsonsettings.EditIndented(file(), " ", func(m map[string]json.RawMessage) error {
		servers := map[string]json.RawMessage{}
		if raw, ok := m["mcp_servers"]; ok && string(raw) != "null" {
			if err := json.Unmarshal(raw, &servers); err != nil {
				return errors.New("mcp_servers isn't an object")
			}
		}
		if err := edit(servers); err != nil {
			return err
		}
		b, err := json.Marshal(servers)
		m["mcp_servers"] = b
		return err
	})
	return err
}

// fields is what Nushi reads of a server's config to check it: the keys
// Freehand reads to start it, and "type" (Nushi's word).
type fields struct {
	Type       *string           `json:"type"`
	Command    *string           `json:"command"`
	Args       []string          `json:"args"`
	Env        map[string]string `json:"env"`
	Persistent *bool             `json:"persistent"`
	URL        *string           `json:"url"`
	Headers    map[string]string `json:"headers"`
}

// order is the order of the keys `freehand mcp add` writes; any other
// key ("cwd") follows, by name.
var order = []string{"command", "args", "env", "persistent", "url", "headers"}

// entryOf is config, from Nushi's form, as Freehand's entry: "type"
// dropped (Freehand reads none: a command is a process, a URL HTTP), a
// null key left out as unset, "args" always there for a command as
// Freehand's add writes it, and keys in its add's order. Every other key
// goes as it came. What Freehand couldn't use (check) is refused.
func entryOf(config string) (json.RawMessage, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(config), &keys); err != nil || keys == nil {
		return nil, errors.New("the config isn't a JSON object")
	}
	var f fields
	if err := json.Unmarshal([]byte(config), &f); err != nil {
		return nil, errors.New("a key of the config has the wrong type: args is a list of text, env and headers objects of text, persistent true or false")
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	delete(keys, "type")
	for k, v := range keys {
		if string(v) == "null" { // Unmarshal keeps a value's bytes as written: null is just that
			delete(keys, k)
		}
	}
	if _, ok := keys["args"]; !ok && f.Command != nil {
		keys["args"] = json.RawMessage("[]")
	}
	rest := slices.DeleteFunc(slices.Sorted(maps.Keys(keys)), func(k string) bool { return slices.Contains(order, k) })
	var b bytes.Buffer
	b.WriteByte('{')
	for _, k := range append(slices.Clone(order), rest...) {
		v, ok := keys[k]
		if !ok {
			continue
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(k) // a string always encodes
		b.Write(name)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// check refuses what Freehand couldn't use, or would take otherwise
// than meant: legacy SSE, both or neither of a command and a URL, a key
// of the other kind (Freehand ignores it unsaid), NUL, which no command
// or environment holds, and a pair name no process or request could
// carry (checkPairs).
func (f fields) check() error {
	t := deref(f.Type)
	command, url := f.Command != nil, f.URL != nil
	switch {
	case t == "sse":
		return errors.New("Freehand doesn't speak the legacy SSE transport: use the server's Streamable HTTP URL")
	case t != "" && t != "stdio" && t != "http":
		return fmt.Errorf("Freehand has no %q transport: give a command or an HTTP URL", t)
	case command && url:
		return errors.New("Freehand needs a command or a URL, not both")
	case !command && !url:
		return errors.New("Freehand needs a command or a URL")
	case t == "http" && !url, t == "stdio" && !command:
		return errors.New("the type doesn't match: a command is stdio, a URL http")
	case command && strings.TrimSpace(*f.Command) == "":
		return errors.New("a command is needed")
	case url && !strings.HasPrefix(*f.URL, "http://") && !strings.HasPrefix(*f.URL, "https://"):
		return errors.New("the URL must start with http:// or https://")
	case url && (len(f.Env) > 0 || len(f.Args) > 0 || f.Persistent != nil && *f.Persistent):
		return errors.New("a URL's server takes headers, not args, env or persistent")
	case command && len(f.Headers) > 0:
		return errors.New("a command's server takes env, not headers")
	}
	words := append([]string{deref(f.Command) + deref(f.URL)}, f.Args...)
	if slices.ContainsFunc(words, func(w string) bool { return strings.ContainsRune(w, 0) }) {
		return errors.New("the command, its args or the URL hold a NUL")
	}
	if err := checkPairs("env", f.Env); err != nil {
		return err
	}
	return checkPairs("header", f.Headers)
}

// checkPairs refuses an env or header name that is empty or holds "="
// (no environment carries one), NUL, and for a header a line end or a
// name that isn't one word.
func checkPairs(kind string, pairs map[string]string) error {
	for _, k := range slices.Sorted(maps.Keys(pairs)) {
		v := pairs[k]
		switch {
		case k == "" || strings.ContainsAny(k, "=\x00"):
			return fmt.Errorf("%s names can't be empty or hold = or NUL", kind)
		case strings.ContainsRune(v, 0):
			return fmt.Errorf("the value of %s %s holds a NUL", kind, k)
		case kind == "header" && (strings.ContainsAny(k+v, "\r\n") || strings.ContainsAny(k, ": ")):
			return fmt.Errorf("header %q can't hold a line end, and its name no : or space", k)
		}
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

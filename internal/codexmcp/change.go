package codexmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/jsonsettings"
)

// Nushi changes your servers through Codex's own config writer, its
// app-server's config/batchWrite, which keeps comments, order and keys it
// doesn't know (its CLI's add rewrites the whole section and takes values
// on its command line). That writer can leave config.toml unreadable
// (docs/facts/codex.md), so it never runs on the file file: it runs on a
// copy in a throwaway home, Codex reads the result back, and only a
// result that is the file as before with exactly this change is swapped
// in, and only over the bytes it was made from (ADR 0171).

// changeFor bounds a change: two app-server calls on a copy, twice at
// most.
var changeFor = 20 * time.Second

// staleAfter is the age past which a temp folder of ours is a killed
// daemon's: older than any list, change, check or sign-in runs.
var staleAfter = 15 * time.Minute

// changing serializes Nushi's own changes, so two quick presses don't
// refuse each other ("changed while saving").
var changing sync.Mutex

// toolsServer is the name a chat gives Nushi's own tools server
// (chats.ToolsServer; this package is below the features). Codex merges a
// server of yours of that name into it, key by key: one with a URL stops
// every Codex chat from starting, one turned off turns Nushi's tools off.
const toolsServer = "nushi"

// errMergedIntoTools refuses a change to a server of yours named
// [toolsServer] other than removing it or turning it on.
var errMergedIntoTools = fmt.Errorf("Codex merges your server named %s into Nushi's own tools in Codex chats, "+
	"so it isn't changed here: remove it, or change it in config.toml yourself", toolsServer)

// kind is what a change does to a server.
type kind int

const (
	add kind = iota
	replace
	remove
	turnOn
	turnOff
)

// op is a change of one server of yours.
type op struct {
	kind  kind
	name  string
	entry json.RawMessage // add's and replace's
}

// Add adds a server to your config.toml. A name already there is
// refused, and so is [toolsServer].
func (c Codex) Add(ctx context.Context, _, _, name, config string) error {
	if name == toolsServer {
		return fmt.Errorf("Codex chats in Nushi already have a server named %s (Nushi's own tools); pick another name", name)
	}
	entry, err := prepare(name, config)
	if err != nil {
		return err
	}
	return c.change(ctx, op{kind: add, name: name, entry: entry})
}

// Replace changes a server's config in one write (mcp's replacer): keys
// the form doesn't show come back from it as they were. One of yours
// named [toolsServer] (added in a terminal) isn't changed here, since
// Codex merges it into Nushi's own: removing it is the way out.
func (c Codex) Replace(ctx context.Context, _, _, name, config string) error {
	if name == toolsServer {
		return errMergedIntoTools
	}
	entry, err := prepare(name, config)
	if err != nil {
		return err
	}
	return c.change(ctx, op{kind: replace, name: name, entry: entry})
}

// Remove takes a server out of your config.toml, with the comment line
// just above its table, as Codex's writer does.
func (c Codex) Remove(ctx context.Context, _, _, name string) error {
	if err := (Codex{}).NameError(name); err != nil {
		return err
	}
	return c.change(ctx, op{kind: remove, name: name})
}

// SetOn turns a server of yours off ("enabled = false") or on (the key
// taken out: Codex's default), everywhere; features/mcp refuses a
// project's or another layer's before it gets here. One named
// [toolsServer] isn't turned off: that would turn Nushi's tools off.
func (c Codex) SetOn(ctx context.Context, _, _, name string, on bool) error {
	if err := (Codex{}).NameError(name); err != nil {
		return err
	}
	if name == toolsServer && !on {
		return errMergedIntoTools
	}
	k := turnOff
	if on {
		k = turnOn
	}
	return c.change(ctx, op{kind: k, name: name})
}

// prepare refuses a name Codex doesn't take, and returns config as its
// entry.
func prepare(name, config string) (json.RawMessage, error) {
	if err := (Codex{}).NameError(name); err != nil {
		return nil, err
	}
	return entryOf(config)
}

// keyPath is a server's key, its name quoted: a name may hold dots.
func keyPath(name string, key ...string) string {
	return strings.Join(append([]string{`mcp_servers."` + name + `"`}, key...), ".")
}

// edit is one of config/batchWrite's edits.
type edit struct {
	KeyPath       string          `json:"keyPath"`
	Value         json.RawMessage `json:"value"`
	MergeStrategy string          `json:"mergeStrategy"`
}

// edits are o as Codex's edits; split sends a replace as a remove and an
// add in one batch, which Codex writes where a replace would break the
// file (the server then moves to the end of the servers, without the
// comment above it).
func (o op) edits(split bool) []edit {
	null := json.RawMessage("null")
	switch {
	case o.kind == replace && split:
		return []edit{{keyPath(o.name), null, "replace"}, {keyPath(o.name), o.entry, "replace"}}
	case o.kind == add, o.kind == replace:
		return []edit{{keyPath(o.name), o.entry, "replace"}}
	case o.kind == remove:
		return []edit{{keyPath(o.name), null, "replace"}}
	case o.kind == turnOff:
		return []edit{{keyPath(o.name, "enabled"), json.RawMessage("false"), "replace"}}
	}
	return []edit{{keyPath(o.name, "enabled"), null, "replace"}}
}

// apply makes o's change to your config as decoded (config/read's user
// layer), or says why it can't be made: the config Codex must read back.
func (o op) apply(c config) error {
	servers, _ := c["mcp_servers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	server, there := servers[o.name].(map[string]any)
	switch {
	case o.kind == add && there:
		return fmt.Errorf("Codex already has a server of yours named %s", o.name)
	case o.kind != add && !there:
		return fmt.Errorf("Codex has no server of yours named %s", o.name)
	}
	switch o.kind {
	case add, replace:
		var e map[string]any
		if err := json.Unmarshal(o.entry, &e); err != nil {
			return err
		}
		servers[o.name] = e
	case remove:
		delete(servers, o.name)
	case turnOff:
		server["enabled"] = false
	case turnOn:
		delete(server, "enabled")
	}
	if len(servers) == 0 {
		delete(c, "mcp_servers")
	} else {
		c["mcp_servers"] = servers
	}
	return nil
}

// configFile is your config.toml.
func configFile() string { return filepath.Join(codex.Home(), "config.toml") }

// change makes o through Codex's writer on a copy of your config.toml,
// and swaps the result in when Codex reads it back as meant (the note at
// the top). It runs to the end once begun, within changeFor.
func (c Codex) change(ctx context.Context, o op) error {
	changing.Lock()
	defer changing.Unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), changeFor)
	defer cancel()
	removeStale()
	beside, err := c.beside(ctx)
	if err != nil {
		return err
	}
	file := configFile()
	b0, err := jsonsettings.ReadFile(file)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return fmt.Errorf("reading %s: %w", file, err)
	}
	copied := ""
	s, err := c.start(ctx, "", func(home string) error {
		copied = filepath.Join(home, "config.toml")
		if err := reset(copied, b0, missing); err != nil {
			return err
		}
		return link(home, beside)
	})
	if err != nil {
		return err
	}
	defer s.close()
	b1, err := s.write(ctx, o, copied, b0, missing)
	if err != nil {
		return err
	}
	_, err = jsonsettings.EditText(file, func(old []byte) ([]byte, error) {
		if !bytes.Equal(old, b0) {
			return nil, errors.New("config.toml changed while saving: try again")
		}
		return b1, nil
	})
	return err
}

// beside is each file beside config.toml your config names (an
// instructions file), relative to Codex's home: read through Codex's own
// config/read, which resolves a path key's value against the home, so a
// copy of config.toml needs them beside it too. What can't be read here
// is Codex's words on your config.toml, which no change would read
// either.
func (c Codex) beside(ctx context.Context) ([]string, error) {
	s, err := c.start(ctx, codex.Home(), nil)
	if err != nil {
		return nil, err
	}
	defer s.close()
	layers, err := s.layers(ctx, "")
	if err != nil {
		return nil, err
	}
	homes := []string{codex.Home()}
	if resolved, err := filepath.EvalSymlinks(codex.Home()); err == nil && resolved != homes[0] {
		homes = append(homes, resolved)
	}
	var out []string
	for _, l := range layers {
		var v any
		_ = json.Unmarshal(l.Config, &v) // Codex's own JSON
		for text := range texts(v) {
			for _, home := range homes {
				rel, err := filepath.Rel(home, text)
				if err != nil || !filepath.IsAbs(text) || !filepath.IsLocal(rel) || rel == "config.toml" || slices.Contains(out, rel) {
					continue
				}
				if fi, err := os.Stat(text); err == nil && fi.Mode().IsRegular() {
					out = append(out, rel)
				}
			}
		}
	}
	return out, nil
}

// texts yields every string in v, a decoded JSON value.
func texts(v any) iter.Seq[string] {
	return func(yield func(string) bool) {
		var walk func(v any) bool
		walk = func(v any) bool {
			switch v := v.(type) {
			case string:
				return yield(v)
			case []any:
				for _, e := range v {
					if !walk(e) {
						return false
					}
				}
			case map[string]any:
				for _, e := range v {
					if !walk(e) {
						return false
					}
				}
			}
			return true
		}
		walk(v)
	}
}

// link puts a link to each of beside's files (relative to Codex's home)
// in the copy's home, a folder of the copy's own above one in a folder:
// never a link to a folder, so nothing Codex writes as it starts lands
// in its real home.
func link(home string, beside []string) error {
	for _, rel := range beside {
		at := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			return err
		}
		if err := os.Symlink(filepath.Join(codex.Home(), rel), at); err != nil {
			return err
		}
	}
	return nil
}

// reset puts the copy back to the file file's bytes b0 (none: missing).
func reset(copied string, b0 []byte, missing bool) error {
	if missing {
		if err := os.Remove(copied); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(copied, b0, 0o600)
}

// write has Codex make o on the copy, and gives the copy's new bytes once
// Codex reads them back as its config before with exactly o's change. A
// replace that doesn't is made again on a fresh copy as a remove and an
// add, which Codex writes where its replace would break the file.
func (s *session) write(ctx context.Context, o op, copied string, b0 []byte, missing bool) ([]byte, error) {
	before, err := s.yours(ctx)
	if q, ok := errors.AsType[*codexError](err); ok { // Codex read your own file (beside)
		const what = "Codex can't read a copy of config.toml without the files beside it"
		return nil, &codexError{text: fmt.Sprintf("%s, so nothing was saved: change %s in %s (Codex says%s)",
			what, o.name, configFile(), strings.TrimPrefix(q.text, readWhat)), logged: what}
	}
	if err != nil {
		return nil, err
	}
	want := decoded(before)
	if err := o.apply(want); err != nil {
		return nil, err
	}
	broken, err := s.tryWrite(ctx, o, false, want)
	if err == nil && broken != "" && o.kind == replace {
		if err := reset(copied, b0, missing); err != nil {
			return nil, err
		}
		broken, err = s.tryWrite(ctx, o, true, want)
	}
	switch {
	case err != nil:
		return nil, err
	case broken != "":
		return nil, fmt.Errorf("%s, so nothing was saved: change %s in %s", broken, o.name, configFile())
	}
	b1, err := os.ReadFile(copied) //nolint:gosec // the copy in our own temp folder
	if err != nil {
		return nil, err
	}
	return s.lineEnds(ctx, copied, b0, b1, want)
}

// lineEnds is b1 with b0's CRLF line ends when every line of b0 has one
// and Codex's writer wrote b1 with none (it writes LF, which would change
// every line), once Codex reads that back as want (a multi-line string's
// line ends are its value); else b1, as Codex wrote it.
func (s *session) lineEnds(ctx context.Context, copied string, b0, b1 []byte, want config) ([]byte, error) {
	n := bytes.Count(b0, []byte("\n"))
	if n == 0 || bytes.Count(b0, []byte("\r\n")) != n || bytes.Contains(b1, []byte("\r")) {
		return b1, nil
	}
	crlf := bytes.ReplaceAll(b1, []byte("\n"), []byte("\r\n"))
	if err := os.WriteFile(copied, crlf, 0o600); err != nil { //nolint:gosec // the copy in our own temp folder
		return nil, err
	}
	if after, err := s.yours(ctx); err == nil && reflect.DeepEqual(decoded(after), want) {
		return crlf, nil
	}
	return b1, nil // Codex's own text, already read back as meant
}

// tryWrite sends o's edits and reads the config back: broken says how it
// isn't want ("" when it is). Codex's refusal of the change is err.
func (s *session) tryWrite(ctx context.Context, o op, split bool, want config) (broken string, err error) {
	params := struct {
		Edits []edit `json:"edits"`
	}{o.edits(split)}
	err = s.call(ctx, "change", "config/batchWrite", params, nil)
	if e, ok := errors.AsType[*appserver.Error](err); ok {
		return "", s.refusal(e.Message)
	}
	if err != nil {
		return "", err
	}
	after, err := s.yours(ctx)
	if _, ok := errors.AsType[*codexError](err); ok {
		return "Codex's own config writer would leave config.toml broken", nil
	}
	if err != nil {
		return "", err
	}
	if !reflect.DeepEqual(decoded(after), want) {
		return "Codex's own config writer would save it otherwise than asked", nil
	}
	return "", nil
}

// refusal is Codex's refusal of a change, in its words without its
// "Invalid configuration: " (configSaid's), which the log doesn't get.
func (s *session) refusal(message string) error {
	const prefix = "Invalid configuration: "
	if len(message) > len(prefix) && message[:len(prefix)] == prefix {
		message = message[len(prefix):]
	}
	return s.configSaid("Codex refused it", message)
}

// yours is your config.toml's config as config/read gives it now, none
// when it has no layer.
func (s *session) yours(ctx context.Context) (json.RawMessage, error) {
	layers, err := s.layers(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, l := range layers {
		if l.yours() {
			return l.Config, nil
		}
	}
	return json.RawMessage("{}"), nil
}

// config is your config.toml as Codex reads it, of any key, its numbers
// by value (9 is 9.0): what a change must leave, compared whole.
type config map[string]any

// decoded is a layer's config as a config; none is empty.
func decoded(raw json.RawMessage) config {
	m := config{}
	_ = json.Unmarshal(raw, &m) // Codex's own JSON; none leaves it empty
	if m == nil {
		m = config{}
	}
	return m
}

// removeStale removes the temp folders of ours a killed daemon left, a
// copy of config.toml among them; one younger than staleAfter may be a
// list's, a check's or a sign-in's still running.
func removeStale() {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), tempPrefix+"*"))
	for _, dir := range old {
		if fi, err := os.Lstat(dir); err == nil && fi.IsDir() && time.Since(fi.ModTime()) > staleAfter {
			_ = os.RemoveAll(dir)
		}
	}
}

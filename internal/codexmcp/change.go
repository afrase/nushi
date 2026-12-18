package codexmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/afrase/codex-acp-go/appserver"

	"github.com/afrase/nushi/internal/codex"
)

// Nushi changes your servers, and a project's, through Codex's own config
// writer, its app-server's config/batchWrite, which keeps comments, order
// and keys it doesn't know (its CLI's add rewrites the whole section and
// takes values on its command line). That writer can leave config.toml
// unreadable (docs/facts/codex.md), and writes only your file, so it
// never runs on the file itself: it runs on a copy in a throwaway home,
// the copy standing for your config.toml (a project's copied there too,
// project.go), Codex reads the result back, and only a result that is the
// file as before with exactly this change is swapped in, and only over
// the bytes it was made from (ADR 0171).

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
	turnOnSet // on with "enabled = true": a lower layer turns it off (project.go)
)

// op is a change of one server, of yours or a project's.
type op struct {
	kind  kind
	name  string
	entry json.RawMessage // add's and replace's
}

// Add adds a server to your config.toml (scope "user") or to the
// project's (project.go). A name already there is refused, and so is
// [toolsServer].
func (c Codex) Add(ctx context.Context, folder, scope, name, config string) error {
	if name == toolsServer {
		return fmt.Errorf("Codex chats in Nushi already have a server named %s (Nushi's own tools); pick another name", name)
	}
	entry, err := prepare(name, config)
	if err != nil {
		return err
	}
	return c.change(ctx, folder, scope, op{kind: add, name: name, entry: entry})
}

// Replace changes a server's config in one write (mcp's replacer): keys
// the form doesn't show come back from it as they were. One of yours
// named [toolsServer] (added in a terminal) isn't changed here, since
// Codex merges it into Nushi's own: removing it is the way out.
func (c Codex) Replace(ctx context.Context, folder, scope, name, config string) error {
	if name == toolsServer {
		return errMergedIntoTools
	}
	entry, err := prepare(name, config)
	if err != nil {
		return err
	}
	return c.change(ctx, folder, scope, op{kind: replace, name: name, entry: entry})
}

// Remove takes a server out of your config.toml or the project's file
// that has it, with the comment line just above its table, as Codex's
// writer does.
func (c Codex) Remove(ctx context.Context, folder, scope, name string) error {
	if err := (Codex{}).NameError(name); err != nil {
		return err
	}
	return c.change(ctx, folder, scope, op{kind: remove, name: name})
}

// SetOn turns a server off ("enabled = false") or on (the key taken out:
// Codex's default), in the file that has it: one of yours everywhere, a
// project's for everyone on the project. One named [toolsServer] isn't
// turned off: that would turn Nushi's tools off.
func (c Codex) SetOn(ctx context.Context, folder, scope, name string, on bool) error {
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
	return c.change(ctx, folder, scope, op{kind: k, name: name})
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
	case o.kind == turnOnSet:
		return []edit{{keyPath(o.name, "enabled"), json.RawMessage("true"), "replace"}}
	}
	return []edit{{keyPath(o.name, "enabled"), null, "replace"}}
}

// apply makes o's change to the config as decoded (config/read's user
// layer of the copy), or says why it can't be made, in w's words: the
// config Codex must read back.
func (o op) apply(c config, w where) error {
	servers, _ := c["mcp_servers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	server, there := servers[o.name].(map[string]any)
	switch {
	case o.kind == add && there && w.project():
		return fmt.Errorf("%s already has a server named %s", w.file, o.name)
	case o.kind != add && !there && w.project():
		return fmt.Errorf("%s has no server named %s", w.file, o.name)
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
	case turnOnSet:
		server["enabled"] = true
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

// change makes o, in your config.toml for scope "user" or the project's
// file for "project", through Codex's writer on a copy, and swaps the
// result in when Codex reads it back as meant (the note at the top). It
// runs to the end once begun, within changeFor.
func (c Codex) change(ctx context.Context, folder, scope string, o op) error {
	changing.Lock()
	defer changing.Unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), changeFor)
	defer cancel()
	removeStale()
	var w where
	var err error
	switch scope {
	case "user":
		w, err = c.yourFile(ctx)
	case "project":
		w, o, err = c.projectFile(ctx, folder, o)
	default:
		err = fmt.Errorf("Codex has no %s servers", scope)
	}
	if err != nil {
		return err
	}
	b0, missing, err := w.read()
	if err != nil {
		return err
	}
	if w.project() {
		if err := projectKeys(w, b0, o.name); err != nil {
			return err
		}
	}
	copied := ""
	s, err := c.start(ctx, "", &copySeed{project: w.project(), fill: func(home string) error {
		copied = filepath.Join(home, "config.toml")
		if err := reset(copied, b0, missing); err != nil || w.project() {
			return err // a project's copy holds its config.toml alone (copyInstructions)
		}
		return link(home, w.home, w.beside)
	}})
	if err != nil {
		return err
	}
	defer s.close()
	s.home, s.file, s.project = w.home, w.file, w.project()
	b1, err := s.write(ctx, o, w, copied, b0, missing)
	if err != nil {
		return err
	}
	return w.swap(b0, missing, b1)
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
func (s *session) write(ctx context.Context, o op, w where, copied string, b0 []byte, missing bool) ([]byte, error) {
	before, err := s.yours(ctx)
	if q, ok := errors.AsType[*codexError](err); ok {
		return nil, unreadCopy(o, w, q)
	}
	if err != nil {
		return nil, err
	}
	want := decoded(before)
	if err := o.apply(want, w); err != nil {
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
		return nil, fmt.Errorf("%s, so nothing was saved: change %s in %s", broken, o.name, w.file)
	}
	b1, err := os.ReadFile(copied) //nolint:gosec // the copy in our own temp folder
	if err != nil {
		return nil, err
	}
	return s.lineEnds(ctx, copied, b0, b1, want)
}

// unreadCopy is why a copy Codex can't read before the change was saved
// nothing, in Codex's words q: your config.toml read only in its own
// home (beside), or a project's file Codex takes only as a project's (a
// partial server entry, which merges with yours there; the keys Codex
// drops from a project's layer are refused before, projectKeys).
func unreadCopy(o op, w where, q *codexError) error {
	said := strings.TrimPrefix(q.text, readWhat)
	if w.project() {
		const what = "Codex can't read a copy of a project's config.toml"
		return &codexError{text: fmt.Sprintf("Codex can't change %s through its own writer: it reads some of its keys only as a project's, "+
			"so nothing was saved. Change %s in it yourself (Codex says%s)", w.file, o.name, said), logged: what}
	}
	const what = "Codex can't read a copy of config.toml without the files beside it"
	return &codexError{text: fmt.Sprintf("%s, so nothing was saved: change %s in %s (Codex says%s)", what, o.name, w.file, said), logged: what}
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
// "Invalid configuration: " (configSaid's), which the log doesn't get;
// for a project's file, naming it.
func (s *session) refusal(message string) error {
	const prefix = "Invalid configuration: "
	if len(message) > len(prefix) && message[:len(prefix)] == prefix {
		message = message[len(prefix):]
	}
	if s.project {
		err := s.configSaid("Codex refused the change to "+s.file, message)
		if q, ok := errors.AsType[*codexError](err); ok {
			q.logged = "Codex refused it"
		}
		return err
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

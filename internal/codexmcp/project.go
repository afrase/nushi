package codexmcp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/realpath"
)

// A project's servers are in the .codex/config.toml of each folder from
// the project's root down to the folder, the closest winning, merged key
// by key (docs/facts/codex.md): the root is the nearest folder holding
// one of project_root_markers (.git by default, and a worktree's .git
// file counts), or the folder itself when none above has one. Codex's
// writer writes only your config.toml, so a project's file is changed as
// a copy standing for yours (change.go) and swapped in held inside the
// root: an added server goes in the root's file, made with its .codex
// folder when missing; any other change goes in the file that has the
// server, a nested folder's too.

// defaultMarkers is project_root_markers when no config sets it.
var defaultMarkers = []string{".git"}

// markers is project_root_markers as Codex takes it: the highest layer's
// that sets it, a project's own aside (it doesn't move its root).
func markers(layers []layer) []string {
	for _, l := range layers {
		if l.Name.Type == "project" {
			continue
		}
		var c struct {
			Markers *[]string `json:"project_root_markers"`
		}
		if json.Unmarshal(l.Config, &c) == nil && c.Markers != nil {
			return *c.Markers
		}
	}
	return defaultMarkers
}

// projectRoot is folder's project root: the nearest folder, folder
// itself first, holding one of markers (marks), or folder when none does
// (or there are none).
func projectRoot(folder string, markers []string) string {
	if len(markers) == 0 {
		return folder
	}
	for d := folder; ; d = filepath.Dir(d) {
		for _, m := range markers {
			if marks(d, m) {
				return d
			}
		}
		if d == filepath.Dir(d) {
			return folder
		}
	}
}

// marks says dir holds marker as Codex 0.172.0 counts one (run,
// docs/facts/codex.md): a file or a folder of its name, but a .git folder
// only with a HEAD in it (an empty one doesn't count; a worktree's .git
// file does).
func marks(dir, marker string) bool {
	fi, err := os.Lstat(filepath.Join(dir, marker))
	if err != nil {
		return false
	}
	if marker == ".git" && fi.IsDir() {
		_, err = os.Lstat(filepath.Join(dir, marker, "HEAD"))
	}
	return err == nil
}

// folders are folder and each one above it up to root, closest first:
// those whose .codex/config.toml Codex reads for folder.
func folders(folder, root string) []string {
	out := []string{folder}
	for d := folder; d != root && d != filepath.Dir(d); {
		d = filepath.Dir(d)
		out = append(out, d)
	}
	return out
}

// dirOf is the folder of dirs whose .codex folder l is, by either
// spelling; ok is false when it is none of them.
func dirOf(l layer, dirs []string) (dir string, ok bool) {
	for _, d := range dirs {
		dot := filepath.Join(d, ".codex")
		if dot == l.Name.DotCodexFolder || realpath.Of(dot) == realpath.Of(l.Name.DotCodexFolder) {
			return d, true
		}
	}
	return "", false
}

// sourceOf is a project layer's file.
func sourceOf(l layer) string { return filepath.Join(l.Name.DotCodexFolder, "config.toml") }

// projectFile is the project's file o changes for folder, as Codex lists
// its layers there: the root's for an add, whose name no project file of
// folder's may have; for any other change the one file that has the
// server, which must be one of folder's own (folders). A name in two of
// them is refused, not to change the one not meant; so is a .codex that
// is Codex's own home. Turning on a server a lower layer turns off sets
// "enabled = true" rather than taking the key out.
func (c Codex) projectFile(ctx context.Context, folder string, o op) (where, op, error) {
	if !filepath.IsAbs(folder) || filepath.Clean(folder) != folder {
		return where{}, o, fmt.Errorf("%q is not an absolute folder", folder)
	}
	s, err := c.start(ctx, codex.Home(), nil)
	if err != nil {
		return where{}, o, err
	}
	defer s.close()
	layers, err := s.layers(ctx, folder)
	if err != nil {
		return where{}, o, err
	}
	root := projectRoot(folder, markers(layers))
	dirs := folders(folder, root)
	var has []int // the project layers that have the server
	at := -1      // the layer of the file changed, if it has one
	for i, l := range layers {
		if l.Name.Type != "project" {
			continue
		}
		if _, ok := l.servers()[o.name]; ok {
			has = append(has, i)
		}
		if d, ok := dirOf(l, dirs); ok && d == root && o.kind == add {
			at = i
		}
	}
	dir := root
	switch {
	case o.kind == add && len(has) > 0:
		return where{}, o, fmt.Errorf("%s already has a server named %s", sourceOf(layers[has[0]]), o.name)
	case o.kind == add:
	case len(has) == 0:
		return where{}, o, fmt.Errorf("the project has no server named %s here", o.name)
	case len(has) > 1:
		return where{}, o, fmt.Errorf("%s is in more than one of the project's files (%s and %s): change it in the one you mean yourself",
			o.name, sourceOf(layers[has[0]]), sourceOf(layers[has[1]]))
	default:
		at = has[0]
		var ok bool
		if dir, ok = dirOf(layers[at], dirs); !ok {
			return where{}, o, fmt.Errorf("Codex reads %s for this folder, but it isn't in the project: change %s there yourself", sourceOf(layers[at]), o.name)
		}
	}
	dot := filepath.Join(dir, ".codex")
	file := filepath.Join(dot, "config.toml")
	if realpath.Of(dot) == realpath.Of(codex.Home()) {
		return where{}, o, fmt.Errorf("%s is your own config.toml, not a project's: add or change the server as yours", file)
	}
	name, err := filepath.Rel(root, file)
	if err != nil || !filepath.IsLocal(name) {
		return where{}, o, fmt.Errorf("%s isn't inside the project at %s", file, root)
	}
	if o.kind == add || o.kind == replace {
		if err := clash(layers, at, o); err != nil {
			return where{}, o, err
		}
	}
	w := where{file: file, base: root, name: name, home: dot}
	if at >= 0 {
		if o.kind == turnOn && lowerOff(layers, at, o.name) {
			o.kind = turnOnSet
		}
	}
	return w, o, nil
}

// stdioOnly and httpOnly are the keys Codex 0.172.0 refuses on a server
// of the other transport ("url is not supported for stdio"; run,
// docs/facts/codex.md): a server with a command is stdio, else one with
// a url is HTTP.
var (
	stdioOnly = []string{"command", "args", "env", "env_vars", "cwd"}
	httpOnly  = []string{"url", "http_headers", "env_http_headers", "bearer_token_env_var", "bearer_token", "oauth_resource"}
)

// clash refuses an add or replace of a project's server whose entry,
// merged key by key with another layer's of its name as Codex merges
// them, mixes the two transports: Codex then can't read its config in a
// folder it trusts, so no chat there starts (Nushi's always trust) and
// the page can't list the servers to undo it (docs/facts/codex.md). The
// copy can't show it: it holds the project's file alone. at is the
// project layer the entry goes in, -1 for a root that has no file yet,
// which goes just above your layers.
func clash(layers []layer, at int, o op) error {
	var own map[string]json.RawMessage
	_ = json.Unmarshal(o.entry, &own) // entryOf's object
	if own == nil {
		return nil
	}
	ownFile := "this"
	var seq []map[string]json.RawMessage // lowest first, as Codex merges
	var files []string
	put := func(m map[string]json.RawMessage, file string) {
		seq, files = append(seq, m), append(files, file)
	}
	slot := len(layers) // the layer the new file sits above
	if at < 0 {
		if i := slices.IndexFunc(layers, func(l layer) bool { return l.Name.Type == "user" || l.Name.Type == "system" }); i >= 0 {
			slot = i
		}
		if slot == len(layers) {
			put(own, ownFile)
		}
	}
	for i, l := range slices.Backward(layers) {
		if i == at {
			put(own, ownFile)
			continue
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(l.servers()[o.name], &m) == nil && m != nil {
			put(m, fileOf(l))
		}
		if i == slot {
			put(own, ownFile)
		}
	}
	from := map[string]string{} // a merged key → the file whose value wins
	for i, m := range seq {
		for k := range m {
			from[k] = files[i]
		}
	}
	a, b := "command", httpOnly
	if _, ok := from["command"]; !ok {
		a, b = "url", stdioOnly[1:]
	}
	if _, ok := from[a]; !ok {
		return nil
	}
	for _, k := range b {
		if f, ok := from[k]; ok && (f != ownFile || from[a] != ownFile) {
			other, ka, kb := f, a, k
			if f == ownFile {
				other, ka, kb = from[a], k, a
			}
			return fmt.Errorf("Codex merges the project's %s key by key with the one in %s: its %s doesn't go with a %s, "+
				"and Codex would fail to start in this project, so nothing was saved. Use another name, or a server of the same kind as that one",
				o.name, other, kb, ka)
		}
	}
	return nil
}

// fileOf is the file a layer is, or its type when it has none.
func fileOf(l layer) string {
	if l.Name.Type == "project" {
		return sourceOf(l)
	}
	return cmp.Or(l.Name.File, l.Name.Type)
}

// lowerOff says a layer below layers[at] turns name off: the highest of
// them that sets its "enabled" says false, so taking the key out of
// layers[at] would leave it off.
func lowerOff(layers []layer, at int, name string) bool {
	for _, l := range layers[at+1:] {
		if on := enabledOf(l.servers()[name]); on != nil {
			return !*on
		}
	}
	return false
}

// trustSeen is whether Codex trusts a folder, as its last list there
// said (trustOf), by folder: the API asks just after it lists.
var trustSeen sync.Map // folder → [2]bool{trusted, known}

// trustOf says whether Codex trusts the folder layers are for, known
// only when it has a project's file: Codex lists one it doesn't trust
// with a disabledReason ("add <folder> as a trusted project").
func trustOf(layers []layer) (trusted, known bool) {
	for _, l := range layers {
		if l.Name.Type != "project" {
			continue
		}
		if l.DisabledReason != nil {
			return false, true
		}
		known = true
	}
	return known, known
}

// FolderTrust says whether Codex in a terminal trusts folder, so loads
// its project's servers (Nushi's chats always do: each thread opens
// trusted), known only where the folder has a project's file (mcp's
// knownTrust).
func (c Codex) FolderTrust(folder string) (trusted, known bool) {
	if v, ok := trustSeen.Load(folder); ok {
		t := v.([2]bool) //nolint:forcetypeassert // only Servers stores, a [2]bool
		return t[0], t[1]
	}
	if _, err := c.Servers(folder); err != nil {
		return false, false
	}
	if v, ok := trustSeen.Load(folder); ok {
		t := v.([2]bool) //nolint:forcetypeassert // as above
		return t[0], t[1]
	}
	return false, false
}

// signInFolder is where `codex mcp login` and `logout` run for name in
// folder: a project's server there is found only by a Codex run in the
// folder, and only once your config.toml trusts it (docs/facts/codex.md;
// a -c trust doesn't count), so one in a folder Codex doesn't trust is
// refused saying so. "" (an empty temp folder) for one of yours alone.
func (c Codex) signInFolder(ctx context.Context, folder, name string) (string, error) {
	if !filepath.IsAbs(folder) || filepath.Clean(folder) != folder {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, readFor)
	defer cancel()
	s, err := c.start(ctx, codex.Home(), nil)
	if err != nil {
		return "", err
	}
	defer s.close()
	layers, err := s.layers(ctx, folder)
	if err != nil {
		return "", err
	}
	for _, l := range layers {
		if _, ok := l.servers()[name]; !ok || l.Name.Type != "project" {
			continue
		}
		if trusted, _ := trustOf(layers); !trusted {
			return "", fmt.Errorf("Codex signs in to a project's server only in a folder you trust in Codex: "+
				"run codex in %s in a terminal and trust it, then try again", folder)
		}
		return folder, nil
	}
	return "", nil
}

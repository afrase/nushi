package antigravitytrust

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tailscale/hujson"

	"github.com/afrase/nushi/internal/folderfiles"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/regularfile"
)

// walk gathers what the card shows: the roots folderfiles walks, in
// order, the rows it can't vouch for (unread, without a sum: the card then
// asks every time), and the files that name plugins.
type walk struct {
	top, home string // the repository's root (the folder outside git), and the home folder
	roots     []string
	unread    []folderfiles.File
	names     map[string]bool
}

// maxNamed is the most plugins files one place leads through (its own and
// those it inherits, and theirs): a chain longer than any made by hand.
// agy follows longer ones (34 files, seen on 1.5.26), so a longer chain
// asks every time.
const maxNamed = 32

// place adds what agy loads from place, one of dir's places: a linked one
// shows as a link, which the card can't vouch for.
func (w *walk) place(dir, place string) {
	fi, err := os.Lstat(place)
	switch {
	case err != nil:
		return
	case fi.Mode()&fs.ModeSymlink != 0: // agy would follow it
		w.add(place)
		return
	}
	for _, n := range loaded {
		w.add(filepath.Join(place, n))
	}
	w.named(dir, filepath.Join(place, pluginsFile), false, map[string]bool{})
}

// add has the walk show path, unless it is shown already (in a folder
// that is).
func (w *walk) add(path string) {
	if !slices.ContainsFunc(w.roots, func(r string) bool { return realpath.Under(path, r) }) {
		w.roots = append(w.roots, path)
	}
}

// named adds what the plugins file at path names: its entries, folders of
// plugins, and the files it inherits (inherited: path is one), with
// theirs, each once. A relative path is from dir, the folder of the place
// that names it, else from the repository's root (agy's json_configs.md);
// one an inherited file names, from wherever agy may look (resolve). What the card can't follow
// asks every time, saying why (cantVouch): a file past maxNamed, one too
// large to read, one that isn't JSON with comments, and a path outside
// the repository. agy read comments and trailing commas, and followed a
// chain of 34 files and a file of 300 KB (seen on 1.5.26), so none of
// these is taken for naming nothing.
func (w *walk) named(dir, path string, inherited bool, seen map[string]bool) {
	if seen[path] {
		return
	}
	if len(seen) == maxNamed {
		w.cantVouch(path, fmt.Sprintf("not followed: Nushi follows at most %d plugins files from one place, so it can't tell which plugins this one has Antigravity load", maxNamed))
		return
	}
	seen[path] = true
	f, fi, err := regularfile.Open(path, false)
	if err != nil {
		return // not there, or not a regular file: shown as what it is, if anything
	}
	text, err := regularfile.ReadAll(f, fi, folderfiles.Shown)
	_ = f.Close()
	if err != nil {
		w.cantVouch(path, fmt.Sprintf("not read: Nushi reads at most %d KiB of a plugins file, so it can't tell which plugins this one has Antigravity load", folderfiles.Shown>>10))
		return
	}
	c, err := plugins(text)
	if err != nil {
		w.cantVouch(path, "not read: "+err.Error()+", so Nushi can't tell which plugins it has Antigravity load")
		return
	}
	w.names[path] = true
	for _, e := range c.Entries {
		for _, p := range w.resolve(dir, path, e.Path, inherited) {
			w.add(p)
		}
	}
	for _, e := range c.Inherits {
		for _, p := range w.resolve(dir, path, e.Path, inherited) {
			w.add(p)
			w.named(dir, p, true, seen)
		}
	}
}

// pluginsConfig is what a plugins file says: the plugin folders it
// names, and the files it inherits.
type pluginsConfig struct{ Entries, Inherits []struct{ Path string } }

// plugins reads a plugins file as agy does, comments and trailing commas
// allowed.
func plugins(text []byte) (pluginsConfig, error) {
	var c pluginsConfig
	std, err := hujson.Standardize(text)
	if err == nil {
		err = json.Unmarshal(std, &c)
	}
	if err != nil {
		return c, errors.New("it isn't JSON as Nushi reads it")
	}
	return c, nil
}

// cantVouch has the card show path without a sum, its text why: the
// folder then can't be remembered, and asks every time.
func (w *walk) cantVouch(path, why string) {
	w.unread = append(w.unread, folderfiles.File{Path: path, Text: []byte(why)})
}

// resolve is where agy finds the path the plugins file at from names,
// as far as the card shows it: none for one outside the repository and
// for one reached through a link, each shown unread. agy didn't load an
// absolute path out of the repository, a "../" one or one in the home
// folder (seen on 1.5.25 and 1.5.26), but Nushi doesn't read what lies
// there, so it can't vouch that it never will; what a link leads to may
// lie anywhere.
//
// A relative path in a place's own file is from dir, else from the
// repository's root, as agy's docs say, and names nothing when it is at
// neither. One in an inherited file is every place agy may take it from:
// dir, the folder holding the inherited file's own dot-folder, that file's
// folder, and the root. Which agy takes wasn't seen, so one found at none
// of them is shown unread, never taken as naming nothing.
func (w *walk) resolve(dir, from, path string, inherited bool) []string {
	switch {
	case path == "":
		w.cantVouch(dir, "named by an empty path in a plugins file: not read, as Nushi can't tell where Antigravity looks for it")
		return nil
	case path == "~" || strings.HasPrefix(path, "~/"):
		return w.inRepository(filepath.Join(w.home, path[1:]))
	case filepath.IsAbs(path):
		return w.inRepository(filepath.Clean(path))
	case !inherited:
		p := filepath.Join(dir, path)
		if _, err := os.Lstat(p); err != nil {
			p = filepath.Join(w.top, path)
		}
		return w.inRepository(p)
	}
	var found, inside []string
	there := false // something is at one of them, a link included
	for _, base := range []string{dir, filepath.Dir(filepath.Dir(from)), filepath.Dir(from), w.top} {
		p := filepath.Join(base, path)
		if slices.Contains(inside, p) || !realpath.Under(p, w.top) {
			continue
		}
		inside = append(inside, p)
		if _, err := os.Lstat(p); err == nil {
			there = true
			found = append(found, w.inRepository(p)...)
		}
	}
	switch {
	case len(inside) == 0:
		return w.inRepository(filepath.Join(dir, path)) // outside: shown unread
	case !there:
		w.cantVouch(inside[0], "named by an inherited plugins file, but not found where Nushi looks: not read, as Nushi can't tell where Antigravity looks for it")
	}
	return found
}

// inRepository is path, unless it lies outside the repository or is
// reached through a link: then it is shown unread (resolve).
func (w *walk) inRepository(p string) []string {
	if !realpath.Under(p, w.top) {
		w.cantVouch(p, "outside the repository: not read. Antigravity didn't load such a path when tried, but Nushi can't vouch for it")
		return nil
	}
	if _, err := os.Lstat(p); err == nil && realpath.Of(p) != p {
		w.cantVouch(p, "reached through a link, which Antigravity follows: not read")
		return nil
	}
	return []string{p}
}

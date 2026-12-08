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
	w.named(dir, filepath.Join(place, pluginsFile), map[string]bool{})
}

// add has the walk show path, unless it is shown already (in a folder
// that is).
func (w *walk) add(path string) {
	if !slices.ContainsFunc(w.roots, func(r string) bool { return realpath.Under(path, r) }) {
		w.roots = append(w.roots, path)
	}
}

// named adds what the plugins file at path names: its entries, folders of
// plugins, and the files it inherits, with theirs, each once. A relative
// path is from dir, the folder of the place that names it, else from the
// repository's root (agy's json_configs.md). What the card can't follow
// asks every time, saying why (cantVouch): a file past maxNamed, one too
// large to read, one that isn't JSON with comments, and a path outside
// the repository. agy read comments and trailing commas, and followed a
// chain of 34 files and a file of 300 KB (seen on 1.5.26), so none of
// these is taken for naming nothing.
func (w *walk) named(dir, path string, seen map[string]bool) {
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
		if p, ok := w.resolve(dir, e.Path); ok {
			w.add(p)
		}
	}
	for _, e := range c.Inherits {
		if p, ok := w.resolve(dir, e.Path); ok {
			w.add(p)
			w.named(dir, p, seen)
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

// resolve is where agy finds the path a plugins file names, and whether
// the card shows it: false for one outside the repository and for one
// reached through a link, each shown unread. agy didn't load an absolute
// path out of the repository, a "../" one or one in the home folder (seen
// on 1.5.25 and 1.5.26), but Nushi doesn't read what lies there, so it
// can't vouch that it never will; what a link leads to may lie anywhere.
func (w *walk) resolve(dir, path string) (string, bool) {
	var p string
	switch {
	case path == "":
		w.cantVouch(dir, "named by an empty path in a plugins file: not read, as Nushi can't tell where Antigravity looks for it")
		return "", false
	case path == "~" || strings.HasPrefix(path, "~/"):
		p = filepath.Join(w.home, path[1:])
	case filepath.IsAbs(path):
		p = filepath.Clean(path)
	default:
		p = filepath.Join(dir, path)
		if _, err := os.Lstat(p); err != nil {
			p = filepath.Join(w.top, path)
		}
	}
	if !realpath.Under(p, w.top) {
		w.cantVouch(p, "outside the repository: not read. Antigravity didn't load such a path when tried, but Nushi can't vouch for it")
		return "", false
	}
	if _, err := os.Lstat(p); err == nil && realpath.Of(p) != p {
		w.cantVouch(p, "reached through a link, which Antigravity follows: not read")
		return "", false
	}
	return p, true
}

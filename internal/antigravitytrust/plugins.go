package antigravitytrust

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/afrase/nushi/internal/folderfiles"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/regularfile"
)

// walk gathers what the card shows: the roots folderfiles walks, in
// order, the rows it can't read (unread), and the files that name plugins.
type walk struct {
	top, home string // the repository's root (the folder outside git), and the home folder
	roots     []string
	unread    []folderfiles.File
	names     map[string]bool
}

// maxNamed is the most plugins files one place leads through (its own and
// those it inherits, and theirs): a chain longer than any made by hand.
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
// plugins, and the files it inherits, with theirs, each once. agy loads
// only what lies in the repository (seen: an absolute path out of it, or
// one in the home folder, wasn't loaded), so what lies outside is left
// out: the file shows whole, and with it the path. A relative path is
// from dir, the folder of the place that names it, else from the
// repository's root (agy's json_configs.md).
func (w *walk) named(dir, path string, seen map[string]bool) {
	if seen[path] || len(seen) == maxNamed {
		return
	}
	seen[path] = true
	f, fi, err := regularfile.Open(path, false)
	if err != nil {
		return // not there, or not a regular file: shown as what it is, if anything
	}
	text, err := regularfile.ReadAll(f, fi, folderfiles.Shown)
	_ = f.Close()
	var c struct{ Entries, Inherits []struct{ Path string } }
	if err != nil || json.Unmarshal(text, &c) != nil {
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

// resolve is where agy finds the path a plugins file names, and whether
// the card shows it: false for one outside the repository, and for one
// reached through a link (true, but shown unread: what it leads to may lie
// anywhere).
func (w *walk) resolve(dir, path string) (string, bool) {
	var p string
	switch {
	case path == "":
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
		return "", false
	}
	if _, err := os.Lstat(p); err == nil && realpath.Of(p) != p {
		w.unread = append(w.unread, folderfiles.File{Path: p, Text: []byte("reached through a link, which Antigravity follows: not read")})
		return "", false
	}
	return p, true
}

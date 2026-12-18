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
	"slices"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/jsonsettings"
)

// where is the file a change is made in: your config.toml, or a
// project's .codex/config.toml (project.go).
type where struct {
	file string // its path, as the words name it
	// base and name are a project's: the project's root, which the swap
	// stays inside, and the file in it; "" for yours.
	base, name string
	// home is the folder the copy's home stands for (Codex's home, or the
	// project's .codex folder), for the words. beside, yours alone, are
	// the files in Codex's home your config names (an instructions file),
	// relative to it: linked into the copy's home, since Codex resolves a
	// path key against its file's folder. Your home is yours to trust; a
	// project's copy gets none of its files (copyInstructions).
	home   string
	beside []string
}

// project says w is a project's file.
func (w where) project() bool { return w.base != "" }

// read is w's bytes now, missing when there is none: a project's read
// as its swap will find it (no link out of the project followed).
func (w where) read() (b []byte, missing bool, err error) {
	if w.project() {
		b, err = jsonsettings.ReadIn(w.base, w.name)
	} else {
		b, err = jsonsettings.ReadFile(w.file)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, true, nil
	case err != nil && w.project():
		return nil, false, err // ReadIn's words name the file
	case err != nil:
		return nil, false, fmt.Errorf("reading %s: %w", w.file, err)
	}
	return b, false, nil
}

// swap replaces w with b1 while it still holds b0 (missing: none), keeping
// its mode: yours through EditText (a link to your dotfiles followed), a
// project's through EditTextIn, held inside the project (a new one 0644 in
// a new 0755 .codex folder).
func (w where) swap(b0 []byte, missing bool, b1 []byte) error {
	if !w.project() {
		_, err := jsonsettings.EditText(w.file, func(old []byte) ([]byte, error) {
			if !bytes.Equal(old, b0) {
				return nil, errors.New("config.toml changed while saving: try again")
			}
			return b1, nil
		})
		return err
	}
	_, err := jsonsettings.EditTextIn(w.base, w.name, func(old []byte, gone bool) ([]byte, error) {
		if gone != missing || !bytes.Equal(old, b0) {
			return nil, fmt.Errorf("%s changed while saving: try again", w.file)
		}
		return b1, nil
	})
	return err
}

// yourFile is your config.toml, with the files beside it your config
// names.
func (c Codex) yourFile(ctx context.Context) (where, error) {
	beside, err := c.beside(ctx)
	return where{file: configFile(), home: codex.Home(), beside: beside}, err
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
	var out []string
	for _, l := range layers {
		out = besideIn(l, codex.Home(), out)
	}
	return out, nil
}

// besideIn is out with each file in home that l's config names, relative
// to home (home by either spelling), but its config.toml: a regular file,
// never a folder.
func besideIn(l layer, home string, out []string) []string {
	homes := []string{home}
	if resolved, err := filepath.EvalSymlinks(home); err == nil && resolved != home {
		homes = append(homes, resolved)
	}
	var v any
	_ = json.Unmarshal(l.Config, &v) // Codex's own JSON
	for text := range texts(v) {
		for _, h := range homes {
			rel, err := filepath.Rel(h, text)
			if err != nil || !filepath.IsAbs(text) || !filepath.IsLocal(rel) || rel == "config.toml" || slices.Contains(out, rel) {
				continue
			}
			if fi, err := os.Stat(text); err == nil && fi.Mode().IsRegular() {
				out = append(out, rel)
			}
		}
	}
	return out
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

// link puts a link to each of beside's files (relative to from, Codex's
// home; never a project's) in the copy's home, a folder of the
// copy's own above one in a folder: never a link to a folder, so nothing
// Codex writes as it starts lands in the real one.
func link(home, from string, beside []string) error {
	for _, rel := range beside {
		at := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			return err
		}
		if err := os.Symlink(filepath.Join(from, rel), at); err != nil {
			return err
		}
	}
	return nil
}

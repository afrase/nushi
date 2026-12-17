// Package atomicfile replaces a file at once and durably: readers see the
// old file or the new, never half of one, and after a crash it is one of
// them, never an empty file (the new file's data is on disk before the
// rename, and the rename is synced too).
package atomicfile

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// durable says each write and rename is put on disk (fsync, F_FULLFSYNC
// on macOS); only a test binary turns it off (NotDurableInTests).
var durable = true

// NotDurableInTests stops the fsyncs for the rest of a test binary, from
// its TestMain before any test runs: there a crash is a hook's, never the
// disk's, so they change nothing a test sees, and on macOS each flushes
// the whole disk, which made a package of many small writes take minutes
// under load. It panics outside a test binary.
func NotDurableInTests() {
	if !testing.Testing() {
		panic("atomicfile: NotDurableInTests outside a test")
	}
	durable = false
}

// Durable says whether writes are put on disk: always, but in a test
// binary that called NotDurableInTests. Another writer of Nushi's (the
// assistant's git store) follows it.
func Durable() bool { return durable }

// Sync puts f on disk, as Replace does its files (durable).
func Sync(f *os.File) error {
	if !durable {
		return nil
	}
	return f.Sync()
}

// Rewrite replaces an agent's settings file at path with data (Replace):
// an existing file keeps its mode, and a new one is the owner's alone
// (0600), its folder made 0700 if it's missing too. A link at path is
// followed (your dotfiles'): the file it points at is replaced, the link
// kept. One that leads nowhere is replaced itself.
func Rewrite(path string, data []byte) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	mode := os.FileMode(0o600)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return Replace(path, data, mode)
}

// Replace writes data to path through a new temporary file beside it
// (a fresh name, never an existing file or symlink), then renames it over
// path.
func Replace(path string, data []byte, mode os.FileMode) error {
	s, err := Stage(path, bytes.NewReader(data), mode)
	if err != nil {
		return err
	}
	return s.Commit()
}

// Staged is a new file written beside the one it will replace and not yet
// renamed over it, for a caller that checks it first (the relay's update
// runs it once): Commit puts it in place, Discard removes it.
type Staged struct {
	path string // the file it replaces
	name string // its own, temporary
}

// Stage writes r to a new temporary file beside path (a fresh name, never
// an existing file or symlink) with mode, on disk, and leaves path as it
// is until Commit. On Windows the new file takes the old one's access
// list (createTemp).
func Stage(path string, r io.Reader, mode os.FileMode) (*Staged, error) {
	f, err := createTemp(path, mode)
	if err != nil {
		return nil, err
	}
	if err := write(f, r, mode); err != nil {
		_ = os.Remove(f.Name()) // the write's error is the one to return
		return nil, err
	}
	return &Staged{path: path, name: f.Name()}, nil
}

// Name is the staged file's own path, beside the one it replaces.
func (s *Staged) Name() string { return s.name }

// Commit renames the staged file over the one it replaces, durably. On a
// failure the staged file is removed and the old one is left.
func (s *Staged) Commit() error {
	if err := os.Rename(s.name, s.path); err != nil {
		_ = os.Remove(s.name) // the rename's error is the one to return
		return err
	}
	if dir, err := os.Open(filepath.Dir(s.path)); err == nil {
		syncDir(dir)
	}
	return nil
}

// Discard removes the staged file, leaving the old one.
func (s *Staged) Discard() { _ = os.Remove(s.name) }

// ReplaceIn is Replace for name inside root: neither it nor a folder on
// its way can lead out of root (a link there that does is refused), so a
// folder swapped for a link meanwhile can't send the write elsewhere. On
// Windows the new file takes the old one's access list (createIn).
func ReplaceIn(root *os.Root, name string, data []byte, mode os.FileMode) error {
	tmp := filepath.Join(filepath.Dir(name), ".nushi-"+rand.Text())
	f, err := createIn(root, name, tmp, mode)
	if err != nil {
		return err
	}
	err = write(f, bytes.NewReader(data), mode)
	if err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		_ = root.Remove(tmp) // the write's error is the one to return
		return err
	}
	if dir, err := root.Open(filepath.Dir(name)); err == nil {
		syncDir(dir)
	}
	return nil
}

// write fills the temporary file f from r with mode, on disk before it's
// closed (F_FULLFSYNC on macOS): renamed before then, a crash could leave
// an empty file in the old one's place.
func write(f *os.File, r io.Reader, mode os.FileMode) error {
	_, err := io.Copy(f, r)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = Sync(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// syncDir puts a rename in dir on disk, best effort: the rename is done
// either way.
func syncDir(dir *os.File) {
	_ = Sync(dir)
	_ = dir.Close()
}

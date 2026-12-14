package assistant

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/afrase/nushi/internal/atomicfile"
)

// errMismatch is a copy that differs from the home it was made from.
var errMismatch = errors.New("the copy didn't match the home")

// copyTree copies the home at from into to, a new folder, for a move
// across volumes: folders 0700, files with their permission bits (never
// set-id), links as links with their target as written, times kept;
// every file and folder on disk before it answers. Anything else (a
// fifo, a socket, a device) stops it, as a cannotError.
func copyTree(from, to string, hooks *moveHooks) error {
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		fi, err := d.Info()
		if err != nil {
			return err
		}
		switch t := fi.Mode().Type(); {
		case t == fs.ModeDir:
			return os.Mkdir(dst, 0o700)
		case t == fs.ModeSymlink:
			target, err := os.Readlink(path)
			if err == nil {
				err = os.Symlink(target, dst) //nolint:gosec // dst is in the new copy only this move writes; a link is made as written, never followed
			}
			return err
		case t != 0:
			return cannot("the home holds %s, which isn't a file, a folder or a link", filepath.ToSlash(rel))
		}
		if hooks.copyErr != nil {
			if err := hooks.copyErr(rel); err != nil {
				return err
			}
		}
		if err := copyFile(path, dst, fi); err != nil {
			return err
		}
		return hooks.faultAt("copied " + filepath.ToSlash(rel))
	})
	if err != nil {
		if errors.Is(err, errCrash) {
			return err
		}
		if _, ok := errors.AsType[cannotError](err); ok {
			return err
		}
		return writeReason(err, "the new home")
	}
	return finishTree(from, to)
}

// copyFile copies the regular file at from to the new file at to, with fi's permission bits,
// synced.
func copyFile(from, to string, fi fs.FileInfo) error {
	in, err := os.Open(from) //nolint:gosec // a file of the home being moved
	if err != nil {
		return err
	}
	defer in.Close()                                                                 //nolint:errcheck // read-only
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm()) //nolint:gosec // the copy's own new file
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Chmod(fi.Mode().Perm())
	}
	if err == nil {
		err = atomicfile.Sync(out)
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// finishTree gives the copy at to the times of the home at from, and
// puts its folders on disk, deepest first: a folder's time changes as
// its entries are made, so it is set once they all are.
func finishTree(from, to string) error {
	var dirs []string
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		fi, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			dirs = append(dirs, rel)
		case fi.Mode().IsRegular():
			return os.Chtimes(filepath.Join(to, rel), fi.ModTime(), fi.ModTime())
		}
		return nil
	})
	if err != nil {
		return writeReason(err, "the new home")
	}
	for _, dir := range slices.Backward(dirs) {
		dst := filepath.Join(to, dir)
		syncDir(dst)
		if fi, err := os.Stat(filepath.Join(from, dir)); err == nil {
			_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime()) // a folder's time is a nicety
		}
	}
	syncDir(filepath.Dir(to))
	return nil
}

// verifyTree says the copy at to is the home at from: the same paths,
// and for each the same type, permission bits, size, content and link
// target; errMismatch, as a cannotError, when it isn't.
func verifyTree(from, to string) error {
	seen := map[string]bool{}
	err := filepath.WalkDir(from, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		seen[rel] = true
		if rel == "." {
			return nil
		}
		return sameEntry(path, filepath.Join(to, rel))
	})
	if err == nil {
		err = filepath.WalkDir(to, func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if rel, _ := filepath.Rel(to, path); !seen[rel] {
				return fmt.Errorf("%w: %s is extra", errMismatch, rel)
			}
			return nil
		})
	}
	if err != nil {
		slog.Warn("the home's copy didn't verify", "err", err)
		return cannotError{errMismatch.Error()}
	}
	return nil
}

// sameEntry says a and b are the same entry of a tree, or how they
// differ.
func sameEntry(a, b string) error {
	ai, err := os.Lstat(a)
	if err != nil {
		return err
	}
	bi, err := os.Lstat(b)
	if err != nil {
		return err
	}
	switch {
	case ai.Mode().Type() != bi.Mode().Type():
		return fmt.Errorf("%w: %s is another kind", errMismatch, b)
	case ai.Mode().Type() == fs.ModeSymlink:
		at, aerr := os.Readlink(a)
		bt, berr := os.Readlink(b)
		if aerr != nil || berr != nil || at != bt {
			return fmt.Errorf("%w: link %s", errMismatch, b)
		}
		return nil
	case ai.IsDir():
		return nil
	case ai.Mode().Perm() != bi.Mode().Perm() || ai.Size() != bi.Size():
		return fmt.Errorf("%w: %s", errMismatch, b)
	}
	ah, err := fileHash(a)
	if err != nil {
		return err
	}
	bh, err := fileHash(b)
	if err != nil {
		return err
	}
	if !bytes.Equal(ah, bh) {
		return fmt.Errorf("%w: %s", errMismatch, b)
	}
	return nil
}

// fileHash is the sha256 of the file at path.
func fileHash(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a file of the home being moved
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

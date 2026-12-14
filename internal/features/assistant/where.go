package assistant

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/afrase/nushi/internal/atomicfile"
)

// Where the home lives (ADR 0168's amendment of 2026-12-14): in the
// user's home folder, at ~/.nushi/assistant, the person's memory, which
// outlives Nushi and its data folder; the git store and the state files
// stay in <data>/assistant. A daemon on a data folder of its own
// (NUSHI_DATA: dev runs, tests, live checks) keeps the home inside that
// folder, so it never reaches the real one.
const (
	nushiDir     = ".nushi"
	nushiHome    = "assistant"
	nushiLock    = "assistant.lock"
	partialHome  = ".assistant.partial"
	asideSuffix  = ".moving"
	moveFile     = "homemove.json"
	lockWaitHome = 2 * time.Second
)

// HomeFolder is where the assistant's home is for the data folder data:
// <userHome>/.nushi/assistant, or <data>/assistant/home when the daemon
// runs on a data folder of its own (ownData: NUSHI_DATA was set) or the
// user's home folder isn't known (""). It reads no environment.
func HomeFolder(data, userHome string, ownData bool) string {
	if ownData || userHome == "" {
		return filepath.Join(data, "assistant", homeDir)
	}
	return filepath.Join(userHome, nushiDir, nushiHome)
}

// cannotError is why the home can't be in its new place now, in words the
// chat shows: the old place stays in use, and the next start tries
// again.
type cannotError struct{ reason string }

func (e cannotError) Error() string { return e.reason }

// cannot is cannotError with reason.
func cannot(format string, a ...any) error { return cannotError{fmt.Sprintf(format, a...)} }

// nushiFolderCheck refuses a ~/.nushi the tests must never make: nil in
// the daemon; the package's TestMain refuses one outside the temp folder.
var nushiFolderCheck func(dir string) error

// makeNushiFolder makes dir (~/.nushi) 0700 when it is missing, or takes
// the one there, followed when it is a link, if it is a folder of the
// user's own that nobody else can write in; ownFolder (Windows' access
// list, nil elsewhere) then makes it the user's alone. shown is how the
// chat names it. Every refusal is a cannotError.
func makeNushiFolder(dir, shown string, ownFolder func(string) error) error {
	if nushiFolderCheck != nil {
		if err := nushiFolderCheck(dir); err != nil {
			return err
		}
	}
	fi, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.Mkdir(dir, 0o700); err != nil {
			return writeReason(err, shown)
		}
	case err != nil:
		return writeReason(err, shown)
	case fi.Mode()&fs.ModeSymlink != 0:
		if fi, err = os.Stat(dir); err != nil {
			return cannot("%s is a link to a folder that isn't there", shown)
		}
		fallthrough
	default:
		if !fi.IsDir() {
			return cannot("%s is a file, not a folder", shown)
		}
		if err := ownedAlone(fi, shown); err != nil {
			return err
		}
	}
	if ownFolder != nil {
		if err := ownFolder(dir); err != nil {
			return cannot("%s isn't yours alone: %v", shown, err)
		}
	}
	return nil
}

// writeReason is err, from making or writing in dir (shown so), in the
// chat's words.
func writeReason(err error, shown string) error {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return cannot("Nushi can't write in %s", shown)
	case errors.Is(err, syscall.ENOSPC):
		return cannot("there isn't enough free space for a copy")
	case errors.Is(err, syscall.ENOTDIR):
		return cannot("%s is a file, not a folder", shown)
	case inUse(err):
		return cannot("a program has a file of the home open")
	}
	return cannot("%v", err)
}

// tilde is path as the chat shows it: under home, from ~ (not on
// Windows, whose paths show whole).
func tilde(path, home string) string {
	if home == "" || filepath.Separator != '/' {
		return path
	}
	if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
		return "~/" + filepath.ToSlash(rel)
	}
	return path
}

// holdsHome says dir, followed when a link, is a home: a folder with
// every kept starter.
func holdsHome(dir string) bool {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return false
	}
	for _, name := range keptStarters {
		if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

// isFree says a home may be put at dir: nothing is there, or an empty
// folder (Finder's .DS_Store aside).
func isFree(dir string) bool {
	fi, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil || !fi.IsDir() {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name() != ".DS_Store" {
			return false
		}
	}
	return true
}

// clearFree removes a free dir (isFree) so a rename can put a home
// there.
func clearFree(dir string) error {
	if err := os.Remove(filepath.Join(dir, ".DS_Store")); err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
		return err
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// linksTo says path is a link that leads to dir: by its target as
// written, or by both real paths.
func linksTo(path, dir string) bool {
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	if filepath.Clean(target) == filepath.Clean(dir) {
		return true
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	other, err := filepath.EvalSymlinks(dir)
	return err == nil && resolved == other
}

// syncDir puts the renames in dir on disk, best effort (folders can't
// be synced on Windows).
func syncDir(dir string) {
	if f, err := os.Open(dir); err == nil { //nolint:gosec // a folder of the home's move
		_ = atomicfile.Sync(f)
		_ = f.Close()
	}
}

// within says path is dir or inside it, as written.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel) || filepath.Clean(path) == filepath.Clean(dir)
}

// shortErr is err's words without the paths os puts first.
func shortErr(err error) string {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err.Error()
	}
	if le, ok := errors.AsType[*os.LinkError](err); ok {
		return le.Err.Error()
	}
	return strings.TrimSpace(err.Error())
}

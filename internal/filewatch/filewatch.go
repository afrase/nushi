// Package filewatch reads a file, any its user can read, and reads it
// again whenever it changes: the preview beside a chat. Place says which
// file a path means.
package filewatch

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/regularfile"
)

// MaxSize is the largest file sent whole; a larger one is only named.
const MaxSize = 5 << 20

// File is a file as it is now.
type File struct {
	Path     string // absolute
	Data     []byte // nil when TooLarge or Missing
	Size     int64
	TooLarge bool
	Missing  bool   // not there, or not a regular file
	Links    uint64 // its hard links, as the file read had them
	Mode     fs.FileMode
	Mine     bool // the daemon's user owns it
}

// Place is the file, absolute, that path means in a chat with these roots
// (its folder, then its worktree). Any file may be read, as the agent
// beside it may read any (ADR 0068's amendment of 2026-12-23): path is
// absolute, relative to the first root, a ".." followed out of it, or from
// a leading ~, the daemon's home folder, as a model writes one in a link.
// Links are followed when it's read.
func Place(roots []string, path string) (string, error) {
	path = expandHome(path)
	if !filepath.IsAbs(path) && len(roots) > 0 {
		path = filepath.Join(roots[0], path)
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("no folder to read from")
	}
	path = filepath.Clean(path)
	// Looking for a Windows share signs in to the machine it names, and the
	// app looks for every path a message has, with no click: only a drive's
	// letter or the chat's own share is looked at, not the other spellings
	// (`\\?\UNC\…`, `\??\UNC\…`, a device).
	if v := filepath.VolumeName(path); len(v) > len("C:") &&
		!slices.ContainsFunc(roots, func(r string) bool { return strings.EqualFold(filepath.VolumeName(r), v) }) {
		return "", errors.New("the file isn't on a drive of this machine")
	}
	return path, nil
}

// expandHome is path with a leading ~ (alone, or ~/) as the home folder,
// else path; a home that can't be found leaves it, to be refused.
func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	return filepath.Join(home, path[1:])
}

// artifacts are the extensions of files made to be looked at: those the
// app's isArtifact takes (app/lib/preview/preview.dart), which offer
// Preview on a tool row. Both sides' tests read testdata/artifacts.json,
// so a type added to one and not the other fails.
var artifacts = map[string]bool{
	"md": true, "markdown": true,
	"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true,
	"html": true, "htm": true, "svg": true, "pdf": true, "csv": true,
	"mmd": true, "mermaid": true,
}

// Artifact says path is of a type the preview shows as an artifact.
func Artifact(path string) bool {
	return artifacts[strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))]
}

// Check says the file at path can show: nil for a regular file, links
// followed; fs.ErrNotExist when it isn't there, regularfile.ErrNotRegular
// for a folder, a fifo or a device, and another error when it can't be
// looked at. It opens nothing: it's asked of every path a message names,
// and on a Mac opening a file in Documents, say, has the system ask the
// user.
func Check(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return regularfile.ErrNotRegular
	}
	return nil
}

// Exists says path is a regular file.
func Exists(path string) bool { return Check(path) == nil }

// Read reads the file at path, links followed. One that isn't there, or
// isn't a regular file, is Missing.
func Read(path string) (File, error) {
	f := File{Path: path}
	file, fi, err := regularfile.Open(path, true)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, regularfile.ErrNotRegular) {
		f.Missing = true
		return f, nil
	}
	if err != nil {
		return f, err
	}
	defer file.Close() //nolint:errcheck // read-only
	b, err := regularfile.ReadAll(file, fi, MaxSize)
	if errors.Is(err, regularfile.ErrTooLarge) { // or it grew past while read
		f.Size, f.TooLarge = max(fi.Size(), MaxSize+1), true
		return f, nil
	}
	if err != nil {
		return f, err
	}
	f.Data, f.Size, f.Mode = b, int64(len(b)), fi.Mode()
	if links, mine, ok := regularfile.Owner(file, fi); ok {
		f.Links, f.Mine = links, mine
	}
	return f, nil
}

// stamp is what says a file changed: its size and time, or that it's gone.
type stamp struct {
	size  int64
	mod   time.Time
	there bool
}

func stampOf(path string) stamp {
	fi, err := os.Stat(path)
	if err != nil {
		return stamp{}
	}
	return stamp{size: fi.Size(), mod: fi.ModTime(), there: true}
}

// Watch sends the file at path, then again each time it changes (looked at
// every every), until ctx ends (nil) or send fails or the file can't be
// read (that error).
func Watch(ctx context.Context, path string, every time.Duration, send func(File) error) error {
	last := stampOf(path)
	f, err := Read(path)
	if err != nil {
		return err
	}
	if err := send(f); err != nil {
		return err
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		now := stampOf(path)
		if now == last {
			continue
		}
		last = now
		f, err := Read(path)
		if err != nil {
			return err
		}
		if err := send(f); err != nil {
			return err
		}
	}
}

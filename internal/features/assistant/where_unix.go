//go:build !windows

package assistant

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// ownedAlone says why the folder fi (shown so) isn't the user's alone:
// another user owns it, or others may write in it, so they could swap
// the home for a folder of their own.
func ownedAlone(fi fs.FileInfo, shown string) error {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return cannot("%s belongs to another user", shown)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return cannot("other users can write in %s", shown)
	}
	return nil
}

// crossDevice says a rename failed because its two places are on two
// volumes.
func crossDevice(err error) bool { return errors.Is(err, syscall.EXDEV) }

// inUse says a rename or a remove failed because a program holds a file
// open: never on macOS and Linux, where an open file moves.
func inUse(error) bool { return false }

// renameHome is os.Rename.
func renameHome(from, to string) error { return os.Rename(from, to) }

// linksLeftBehind says the old place is left as a link to the new one
// after a move: on macOS and Linux, where beta 2 ran.
const linksLeftBehind = true

package assistant

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// ownedAlone is nil: the daemon's OwnFolder gives the folder its access
// list on Windows (Deps.OwnFolder).
func ownedAlone(fs.FileInfo, string) error { return nil }

// crossDevice says a rename failed because its two places are on two
// volumes.
func crossDevice(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) || errors.Is(err, syscall.EXDEV)
}

// inUse says a rename or a remove failed because a program holds a file
// open.
func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// renameHome is os.Rename tried three times over about a second: an
// antivirus or the indexer holds a file of a folder that just changed
// for a moment.
func renameHome(from, to string) error {
	var err error
	for range 3 {
		if err = os.Rename(from, to); err == nil || !inUse(err) {
			return err
		}
		time.Sleep(400 * time.Millisecond)
	}
	return err
}

// linksLeftBehind is false: beta 2 never ran on Windows, so nothing
// needs the old place, and a link there needs a privilege.
const linksLeftBehind = false

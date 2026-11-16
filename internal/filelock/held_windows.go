package filelock

import (
	"errors"

	"golang.org/x/sys/windows"
)

// heldAt says whether another handle, this process's own or another's,
// holds an exclusive lock on the file at path. Windows tells whether a
// range is locked only to an attempt to lock it, and taking the lock to
// let it go races an agent starting at that moment (ADR 0101). But a
// LockFileEx lock refuses other handles' reads of its range, the file
// empty or not, so reading its first byte tells, and a read takes nothing:
// the file is opened sharing read, write and delete, so the agent can
// still lock, write or remove it meanwhile (ADR 0162). A shared lock
// isn't seen; an agent's lock is exclusive. A file that can't be opened
// at all because a process has it open without sharing is held too.
func heldAt(path string) bool {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
	}
	defer windows.CloseHandle(h) //nolint:errcheck // read-only
	var b [1]byte
	var n uint32
	err = windows.ReadFile(h, b[:], &n, &windows.Overlapped{}) // at offset 0
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

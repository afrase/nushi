package atomicfile

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// createIn makes tmp inside root, the new file that will replace name,
// with name's access list. A rename leaves the new file with what its
// folder passes down, and Windows has no mode bits for write to keep, so
// a file kept from other accounts (its list protected, an entry added, or
// moved in from a folder that passed down less) would otherwise open to
// them on its first save (ADR 0162). tmp is made as usual first; when its
// list is name's, the usual case, that is all, and a save needs no right
// to change access lists. Otherwise that file goes before a byte is
// written, and tmp is made again through the folder's own handle with
// name's list in the create itself (NtCreateFile), so it never holds
// another list, and no path is followed. The owner is the daemon's user
// either way. Alternate data streams (a download's zone mark) don't carry
// over, as a rename drops a Mac file's extended attributes.
func createIn(root *os.Root, name, tmp string, mode os.FileMode) (*os.File, error) {
	want, keep, err := accessOf(root, name)
	if err != nil {
		return nil, err
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil || !keep {
		return f, err
	}
	got, _, err := accessOf(root, tmp)
	if err == nil && got != nil && got.String() == want.String() {
		return f, nil
	}
	_ = f.Close()
	_ = root.Remove(tmp) // empty: nothing was written to it
	if err != nil {
		return nil, err
	}
	return createWith(root, tmp, want)
}

// createWith makes tmp inside root with sd's access list from its
// creation, through the folder's handle, shared with no one while it's
// open. The handle is the caller's to write and close.
func createWith(root *os.Root, tmp string, sd *windows.SECURITY_DESCRIPTOR) (*os.File, error) {
	path := filepath.Join(root.Name(), tmp)
	dir, err := root.Open(filepath.Dir(tmp))
	if err != nil {
		return nil, err
	}
	defer dir.Close() //nolint:errcheck // only a handle to create in
	base, err := windows.NewNTUnicodeString(filepath.Base(tmp))
	if err != nil {
		return nil, err
	}
	oa := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(dir.Fd()), ObjectName: base, SecurityDescriptor: sd}
	oa.Length = uint32(unsafe.Sizeof(oa))
	var h windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	if err := windows.NtCreateFile(&h, windows.GENERIC_WRITE|windows.FILE_READ_ATTRIBUTES|windows.WRITE_DAC|windows.SYNCHRONIZE,
		&oa, &iosb, nil, windows.FILE_ATTRIBUTE_NORMAL, 0, // shared with no one
		windows.FILE_CREATE, windows.FILE_NON_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0); err != nil {
		if st, ok := errors.AsType[windows.NTStatus](err); ok {
			err = st.Errno() // as os's errors are: fs.ErrPermission and the rest match
		}
		return nil, &os.PathError{Op: "create", Path: path, Err: err}
	}
	// The create keeps the entries but not the list's mark of having been
	// inherited: set again on this handle as it was, entry for entry (by
	// name, Windows would take the entries marked inherited from this folder
	// instead, which for a file moved in aren't the ones it had).
	if control, _, err := sd.Control(); err == nil && control&windows.SE_DACL_AUTO_INHERITED != 0 {
		// Asked for, the kernel keeps the mark, and takes the entries marked
		// inherited from this file's own list, which are the same.
		_ = sd.SetControl(windows.SE_DACL_AUTO_INHERIT_REQ, windows.SE_DACL_AUTO_INHERIT_REQ)
	}
	if err := windows.SetKernelObjectSecurity(h, windows.DACL_SECURITY_INFORMATION, sd); err != nil {
		_ = windows.CloseHandle(h)
		_ = root.Remove(tmp) // empty: nothing was written to it
		return nil, &os.PathError{Op: "create", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// accessOf is the access list of the regular file name inside root, as a
// descriptor holding only that list and its flags. ok is false when there
// is no such file, name is a link (a rename replaces the link, never what
// it leads to), or the volume keeps no lists (FAT).
func accessOf(root *os.Root, name string) (sd *windows.SECURITY_DESCRIPTOR, ok bool, err error) {
	fi, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !fi.Mode().IsRegular() {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, false, err
	}
	defer f.Close() //nolint:errcheck // read-only
	sd, err = windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, false, err
	}
	if _, _, err := sd.DACL(); errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) {
		return nil, false, nil
	}
	return sd, true, nil
}

// createTemp makes the new file Stage writes beside path, in path's
// folder, with createIn's rules.
func createTemp(path string, mode os.FileMode) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close() //nolint:errcheck // only a handle to create in
	return createIn(root, filepath.Base(path), ".nushi-"+rand.Text(), mode)
}

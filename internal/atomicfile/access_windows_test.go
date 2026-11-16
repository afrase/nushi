package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/afrase/nushi/internal/testcheck"
)

// daclOf is the file at path's access list as SDDL, and whether it is
// kept from its folder's.
func daclOf(t *testing.T, path string) (string, bool) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	testcheck.NoErr(t, err)
	control, _, err := sd.Control()
	testcheck.NoErr(t, err)
	return sd.String(), control&windows.SE_DACL_PROTECTED != 0
}

// setDACL gives the file or folder at path the access list sddl names
// ("D:P(...)" kept from its folder's, "D:(...)" adding to what it passes
// down).
func setDACL(t *testing.T, path, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	testcheck.NoErr(t, err)
	dacl, _, err := sd.DACL()
	testcheck.NoErr(t, err)
	control, _, err := sd.Control()
	testcheck.NoErr(t, err)
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control&windows.SE_DACL_PROTECTED != 0 {
		info = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	testcheck.NoErr(t, windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, info, nil, nil, dacl, nil))
}

// me is this process's user's SID, as SDDL writes it.
func me(t *testing.T) string {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	testcheck.NoErr(t, err)
	return user.User.Sid.String()
}

// A file whose access list isn't what its folder passes down keeps it
// through ReplaceIn and Replace: kept from its folder's (the daemon's user
// alone), with an entry the folder didn't pass down, or moved in from a
// folder that passed down less. One that inherits still does.
func TestReplaceInKeepsAccess(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	testcheck.NoErr(t, err)
	defer root.Close() //nolint:errcheck // a test's

	for _, c := range []struct {
		name, sddl string
		protected  bool
	}{
		{"private.txt", "D:P(A;;FA;;;" + me(t) + ")", true},
		{"added.txt", "D:(A;;FR;;;WD)", false},
		{"moved.txt", "", false},
		{"shared.txt", "", false},
	} {
		path := filepath.Join(dir, c.name)
		if c.name == "moved.txt" {
			// Made in a folder for this user alone, then moved here: its
			// entries are marked inherited, but from that folder.
			private := filepath.Join(t.TempDir(), "private")
			testcheck.NoErr(t, os.Mkdir(private, 0o700))
			setDACL(t, private, "D:P(A;OICI;FA;;;"+me(t)+")")
			testcheck.Write(t, filepath.Join(private, c.name), "old")
			testcheck.NoErr(t, os.Rename(filepath.Join(private, c.name), path))
		} else {
			testcheck.Write(t, path, "old")
		}
		if c.sddl != "" {
			setDACL(t, path, c.sddl)
		}
		before, protected := daclOf(t, path)
		if protected != c.protected {
			t.Fatalf("%s: the test's list didn't take", c.name)
		}
		testcheck.NoErr(t, ReplaceIn(root, c.name, []byte("new"), 0o644))
		if after, protected := daclOf(t, path); after != before || protected != c.protected {
			t.Errorf("%s after ReplaceIn: %s (kept %v), want %s", c.name, after, protected, before)
		}
		testcheck.NoErr(t, Replace(path, []byte("newer"), 0o644))
		if after, _ := daclOf(t, path); after != before {
			t.Errorf("%s after Replace: %s, want %s", c.name, after, before)
		}
		if b, _ := os.ReadFile(path); string(b) != "newer" {
			t.Errorf("%s: %q", c.name, b)
		}
	}
	testcheck.NoErr(t, ReplaceIn(root, "new.txt", []byte("new"), 0o644))
	leftovers(t, dir)
}

// A folder that withholds the right to change access lists from what's
// made in it (an OWNER RIGHTS entry, as a hardened share does) still
// saves a file that only inherits its list: nothing needs changing.
func TestReplaceInNeedsNoListRight(t *testing.T) {
	dir := t.TempDir()
	private := filepath.Join(dir, "private.md")
	testcheck.Write(t, private, "old")
	setDACL(t, private, "D:P(A;;FA;;;"+me(t)+")")
	before, _ := daclOf(t, private)
	// Modify for this user, and for whoever owns a file made below
	// (OWNER RIGHTS, inherit-only): no WRITE_DAC there.
	setDACL(t, dir, "D:P(A;;FA;;;"+me(t)+")(A;OICIIO;0x1301bf;;;"+me(t)+")(A;OICIIO;0x1301bf;;;OW)")
	path := filepath.Join(dir, "doc.md")
	testcheck.Write(t, path, "old")
	root, err := os.OpenRoot(dir)
	testcheck.NoErr(t, err)
	defer root.Close() //nolint:errcheck // a test's
	testcheck.NoErr(t, ReplaceIn(root, "doc.md", []byte("new"), 0o644))
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Errorf("%q", b)
	}
	// A list of its own can't be given there: the save fails, as a
	// permission error, and leaves the file as it was.
	if err := ReplaceIn(root, "private.md", []byte("new"), 0o644); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a list of its own where none can be given: %v", err)
	}
	if after, _ := daclOf(t, private); after != before {
		t.Errorf("its list after the failed save: %s, want %s", after, before)
	}
	if b, _ := os.ReadFile(private); string(b) != "old" {
		t.Errorf("after the failed save: %q", b)
	}
	leftovers(t, dir)
}

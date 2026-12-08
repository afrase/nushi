package regularfile

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/afrase/nushi/internal/testcheck"
)

// A file the test made is the user's, with its links counted; a system
// file (TrustedInstaller's) isn't.
func TestOwnerWindows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	testcheck.Write(t, path, "a")
	testcheck.NoErr(t, os.Link(path, path+".2"))
	for _, c := range []struct {
		path  string
		links uint64
		mine  bool
	}{
		{path, 2, true},
		{filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe"), 0, false},
	} {
		f, fi, err := Open(c.path, true)
		if err != nil {
			t.Fatal(err)
		}
		links, mine, ok := Owner(f, fi)
		_ = f.Close()
		if !ok || mine != c.mine || c.links != 0 && links != c.links || links == 0 {
			t.Errorf("%s: %d links, mine %v, ok %v", c.path, links, mine, ok)
		}
	}
}

// A descriptor with no owner (some volumes and redirectors give one) can't
// say, so the file opens read-only; one owned by the process's user is
// the user's.
func TestOwnedByMeWindows(t *testing.T) {
	sd, err := windows.NewSecurityDescriptor()
	testcheck.NoErr(t, err)
	if mine, ok := ownedByMe(sd); mine || ok {
		t.Errorf("no owner: mine %v, ok %v", mine, ok)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, sd.SetOwner(user.User.Sid, false))
	if mine, ok := ownedByMe(sd); !mine || !ok {
		t.Errorf("the user's: mine %v, ok %v", mine, ok)
	}
}

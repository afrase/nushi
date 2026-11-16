package regularfile

import (
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// Owner is the hard links of f, an open file (GetFileInformationByHandle's
// link count; a Windows stat, fi, has none), and whether the daemon's user
// owns it: the owner in its security descriptor is the process's user, or
// a group the process makes what it creates belong to (an elevated
// administrator's Administrators), as the data folder's check counts it
// (ADR 0162). ok is false when the handle can't say.
func Owner(f *os.File, _ fs.FileInfo) (links uint64, mine, ok bool) {
	h := windows.Handle(f.Fd())
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return 0, false, false
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return 0, false, false
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return 0, false, false
	}
	return uint64(info.NumberOfLinks), isMe(owner), true
}

// isMe says sid is this process's user, or an enabled group of its token
// that may own what the process creates.
func isMe(sid *windows.SID) bool {
	token := windows.GetCurrentProcessToken()
	if user, err := token.GetTokenUser(); err == nil && user.User.Sid.Equals(sid) {
		return true
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		return false
	}
	for _, g := range groups.AllGroups() {
		if g.Attributes&windows.SE_GROUP_OWNER != 0 && g.Attributes&windows.SE_GROUP_ENABLED != 0 && g.Sid.Equals(sid) {
			return true
		}
	}
	return false
}

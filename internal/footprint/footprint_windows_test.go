package footprint

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/afrase/nushi/internal/testcheck"
)

// Without GetProcessMemoryInfo (a system that lacks it, as here a name
// psapi doesn't have), Of reads 0 and Snapshot says memory isn't read
// here, where calling it would panic.
func TestNoMemoryInfo(t *testing.T) {
	had := getProcessMemoryInfo
	t.Cleanup(func() { getProcessMemoryInfo = had })
	getProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("NushiNoSuchFunction")
	if n := Of(os.Getpid()); n != 0 {
		t.Errorf("Of = %d", n)
	}
	if _, err := Snapshot(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Snapshot: %v", err)
	}
}

// Of counts memory this process takes for itself: 64 MiB more once it
// has written that much.
func TestOfCountsPrivateBytes(t *testing.T) {
	before := Of(os.Getpid())
	b := make([]byte, 64<<20)
	for i := range len(b) / 4096 {
		b[i*4096] = 1
	}
	after := Of(os.Getpid())
	runtime.KeepAlive(b)
	if before == 0 || after < before+60<<20 {
		t.Errorf("before %d, after %d", before, after)
	}
}

// A process the user can't open and ones that aren't there read 0. The
// one that can't be opened is started here with a DACL that grants nobody
// anything, and opened with SeDebugPrivilege off (withoutDebug): CI's
// runner has it on, and with it a process opens any other, the System
// process (pid 4) included, whatever its DACL.
func TestOfUnreadable(t *testing.T) {
	sd, err := windows.SecurityDescriptorFromString("D:") // an empty DACL
	testcheck.NoErr(t, err)
	cmd := exec.Command("ping", "-n", "30", "127.0.0.1")
	cmd.SysProcAttr = &syscall.SysProcAttr{ProcessAttributes: &syscall.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(syscall.SecurityAttributes{})),
		SecurityDescriptor: uintptr(unsafe.Pointer(sd)), //nolint:gosec // the descriptor CreateProcess reads, kept alive past Start
	}}
	testcheck.NoErr(t, cmd.Start())
	runtime.KeepAlive(sd)
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	locked := cmd.Process.Pid
	withoutDebug(t, func(wasOn bool) {
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(locked)); err == nil { //nolint:gosec // a Windows pid is 32-bit
			_ = windows.CloseHandle(h)
			t.Fatalf("a process whose DACL grants nothing opened (SeDebugPrivilege was on: %v)", wasOn)
		}
		for _, pid := range []int{locked, 0, -1, 1 << 30} {
			if n := Of(pid); n != 0 {
				t.Errorf("Of(%d) = %d", pid, n)
			}
		}
	})
}

// withoutDebug runs f on this thread with SeDebugPrivilege off, as a
// process not run as an administrator, or one that didn't turn it on,
// has it: a copy of the process's token on this thread alone, put back
// when f returns. f is told whether the process had it on.
func withoutDebug(t *testing.T, f func(wasOn bool)) {
	t.Helper()
	runtime.LockOSThread() // left locked unless it reverts: a goroutine's locked thread ends with it
	testcheck.NoErr(t, windows.ImpersonateSelf(windows.SecurityImpersonation))
	defer func() {
		if windows.RevertToSelf() == nil {
			runtime.UnlockOSThread()
		}
	}()
	var tok windows.Token
	testcheck.NoErr(t, windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, true, &tok))
	defer tok.Close() //nolint:errcheck // a token handle
	off := windows.Tokenprivileges{PrivilegeCount: 1}
	testcheck.NoErr(t, windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeDebugPrivilege"), &off.Privileges[0].Luid))
	var was windows.Tokenprivileges
	var n uint32
	testcheck.NoErr(t, windows.AdjustTokenPrivileges(tok, false, &off, uint32(unsafe.Sizeof(was)), &was, &n))
	f(was.PrivilegeCount == 1 && was.Privileges[0].Attributes&windows.SE_PRIVILEGE_ENABLED != 0)
}

// This process is among its parent's children, the start of each read
// as the walk asked.
func TestSnapshotFindsThisProcess(t *testing.T) {
	p, err := Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(p.Children(os.Getppid()), os.Getpid()) {
		t.Errorf("this test's parent's children: %v", p.Children(os.Getppid()))
	}
}

// A parent id names the child's parent unless that process is known to
// have started after the child: its id was given again.
func TestParented(t *testing.T) {
	for _, c := range []struct {
		parent, child     int64
		okParent, okChild bool
		want              bool
	}{
		{100, 200, true, true, true},
		{200, 200, true, true, true},
		{300, 200, true, true, false},
		{300, 200, false, true, true}, // a start that can't be read keeps it, as proctree does
		{300, 200, true, false, true},
	} {
		if got := parented(c.parent, c.okParent, c.child, c.okChild); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

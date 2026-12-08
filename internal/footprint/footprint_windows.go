package footprint

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

// getProcessMemoryInfo is psapi's GetProcessMemoryInfo, which x/sys
// doesn't wrap; the system's own DLL, by its full path (no cgo).
var getProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

// processMemoryCountersEx is PROCESS_MEMORY_COUNTERS_EX.
type processMemoryCountersEx struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

// Of returns the memory process pid takes in bytes: its private bytes
// (PROCESS_MEMORY_COUNTERS_EX's PrivateUsage, Task Manager's "Commit
// size"), the memory it alone holds, in RAM or paged out, as macOS's
// footprint counts what it has compressed or swapped. Memory it shares
// (its DLLs' code, a mapped file) isn't counted, so Tree's sum over a tree
// counts none of it twice. 0 when it can't be read: gone, or one the
// user can't open (a service's, a protected process).
func Of(pid int) uint64 {
	if pid <= 0 || uint64(pid) > math.MaxUint32 || getProcessMemoryInfo.Find() != nil { // Call would panic
		return 0
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a process handle
	var c processMemoryCountersEx
	c.Cb = uint32(unsafe.Sizeof(c))
	if ok, _, _ := getProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.Cb)); ok == 0 { //nolint:gosec // the call's own struct
		return 0
	}
	return uint64(c.PrivateUsage)
}

// readable says whether memory can be read: psapi's
// GetProcessMemoryInfo is there. Without it Snapshot fails with
// errors.ErrUnsupported, and the app stops asking.
func readable() error {
	if err := getProcessMemoryInfo.Find(); err != nil {
		return fmt.Errorf("reading memory: %w: %w", errors.ErrUnsupported, err)
	}
	return nil
}

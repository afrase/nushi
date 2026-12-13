package main

import (
	"log/slog"
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

// setExecutionState is SetThreadExecutionState, which golang.org/x/sys/windows
// doesn't wrap: the thread's previous state, 0 on failure. A test swaps in
// its own.
var (
	procSetThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")
	setExecutionState           = func(flags uintptr) (uintptr, error) {
		r, _, err := procSetThreadExecutionState.Call(flags)
		return r, err
	}
)

// SetThreadExecutionState's flags (winbase.h).
const (
	esContinuous     = 0x80000000 // ES_CONTINUOUS: the state holds until changed
	esSystemRequired = 0x00000001 // ES_SYSTEM_REQUIRED: no idle sleep
)

// keepAwake keeps the machine from idle sleep until stop, as caffeinate
// -i does on the Mac: SetThreadExecutionState's continuous
// system-required state. The state is the calling thread's, so a goroutine
// locked to its own OS thread sets it and holds it until stop, then clears
// it; it ends with the daemon too, as the thread does (ADR 0162). Closing
// the lid or choosing Sleep still sleeps, as on Linux. The reason it is
// given goes nowhere: SetThreadExecutionState takes none.
func keepAwake(string) (stop func()) {
	done := make(chan struct{})
	set := setExecutionState // read once, here: a test may swap it after
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if r, err := set(esContinuous | esSystemRequired); r == 0 {
			slog.Warn("keeping the machine awake", "err", err)
			return
		}
		<-done
		_, _ = set(esContinuous) // back to the thread's normal state
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

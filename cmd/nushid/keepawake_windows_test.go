package main

import (
	"errors"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/afrase/nushi/internal/testcheck"
)

// keepAwake sets the continuous system-required state and clears it on
// stop, both on one OS thread (the state is the thread's); stop twice is
// harmless. A refused call is only logged. The system's own state can't
// tell: another program may hold the same one.
func TestKeepAwake(t *testing.T) {
	type call struct {
		thread uint32
		flags  uintptr
	}
	var mu sync.Mutex
	var calls []call
	old := setExecutionState
	t.Cleanup(func() { setExecutionState = old })
	setExecutionState = func(flags uintptr) (uintptr, error) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, call{windows.GetCurrentThreadId(), flags})
		return esContinuous, nil
	}
	seen := func() []call {
		mu.Lock()
		defer mu.Unlock()
		return append([]call(nil), calls...)
	}
	stop := keepAwake("A scheduled run of the assistant is working")
	if !testcheck.Eventually(func() bool { return len(seen()) == 1 }) {
		t.Fatal("never set")
	}
	stop()
	stop()
	if !testcheck.Eventually(func() bool { return len(seen()) == 2 }) {
		t.Fatal("never cleared")
	}
	got := seen()
	if got[0].flags != esContinuous|esSystemRequired || got[1].flags != esContinuous || got[0].thread != got[1].thread {
		t.Errorf("calls %+v", got)
	}

	refused := make(chan struct{})
	setExecutionState = func(uintptr) (uintptr, error) { close(refused); return 0, errors.New("refused") }
	keepAwake("Remote access is on")()
	select { // the goroutine is done with the stub before the test is
	case <-refused:
	case <-time.After(5 * time.Second):
		t.Fatal("never asked")
	}
}

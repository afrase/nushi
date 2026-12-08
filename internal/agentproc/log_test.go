package agentproc

import (
	"strings"
	"sync"
	"testing"
)

// A bridge's Log names each line for the bridge, marks a debug line so the
// daemon logs it only at DEBUG, takes lines from many goroutines whole,
// and writes nothing once closed.
func TestLog(t *testing.T) {
	var out strings.Builder
	l := NewLog(&out, "fake-acp")
	l.Warnf("started %d", 1)
	l.Debugf("rpc %s", "get_state")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { l.Warnf("beside") })
	}
	wg.Wait()
	if n, err := l.Write([]byte("raw\n")); n != 4 || err != nil {
		t.Errorf("Write = %d, %v", n, err)
	}
	l.Close()
	l.Warnf("too late")
	if n, err := l.Write([]byte("too late\n")); n != 9 || err != nil {
		t.Errorf("Write once closed = %d, %v; want all of it, no error", n, err)
	}
	want := "fake-acp: started 1\nDEBUG fake-acp: rpc get_state\n" + strings.Repeat("fake-acp: beside\n", 8) + "raw\n"
	if out.String() != want {
		t.Errorf("wrote %q, want %q", out.String(), want)
	}
}

// The line Last writes, why the bridge ends, stays its last: the chat
// shows a bridge's last stderr line as why its agent quit.
func TestLogLast(t *testing.T) {
	var out strings.Builder
	l := NewLog(&out, "fake-acp")
	l.Warnf("before")
	l.Last("Fake quit (exit 1: boom)")
	l.Warnf("after")
	l.Last("another")
	if got, want := out.String(), "fake-acp: before\nFake quit (exit 1: boom)\n"; got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}
}

// A nil Log, as a bridge's part built without one in a test, writes
// nothing and doesn't fail.
func TestNilLog(t *testing.T) {
	var l *Log
	l.Warnf("x")
	l.Debugf("x")
	l.Last("x")
	l.Close()
	if n, err := l.Write([]byte("x")); n != 1 || err != nil {
		t.Errorf("Write = %d, %v", n, err)
	}
}

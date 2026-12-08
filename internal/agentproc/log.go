package agentproc

import (
	"fmt"
	"io"
	"sync"
)

// Log is a bridge's own lines to its stderr, which the daemon logs with
// the chat's attributes as any agent's stderr: one write at a time from
// any of its goroutines, and none once it is closed (the bridge's Serve
// has returned, and its caller may close what it wraps) or once its last
// line went (Last). A nil Log writes nothing.
type Log struct {
	name string

	mu sync.Mutex
	w  io.Writer // nil: closed, or the last line went
}

// NewLog is a Log to w (nil: nowhere), each of its lines named for the
// bridge's command ("ante-acp: …").
func NewLog(w io.Writer, name string) *Log {
	if w == nil {
		w = io.Discard
	}
	return &Log{w: w, name: name}
}

// Warnf writes a line, which the daemon logs at INFO.
func (l *Log) Warnf(format string, args ...any) {
	l.printf("", format, args...)
}

// Debugf writes a line the daemon logs only at DEBUG (DebugPrefix).
func (l *Log) Debugf(format string, args ...any) {
	l.printf(DebugPrefix, format, args...)
}

// printf writes a line: prefix, the bridge's name, then format's text.
func (l *Log) printf(prefix, format string, args ...any) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w != nil {
		_, _ = fmt.Fprintf(l.w, prefix+l.name+": "+format+"\n", args...)
	}
}

// Last writes line as it is, and nothing follows it: the chat shows a
// bridge's last stderr line as why its agent quit.
func (l *Log) Last(line string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w != nil {
		_, _ = fmt.Fprintln(l.w, line)
		l.w = nil
	}
}

// Write writes p as it is, for a writer the bridge hands on (another Log
// over this one), dropped once the Log is closed. It says all of p went,
// as io.Writer asks of a nil error: a failed write to stderr can't be
// helped, and a short count would stop a copy.
func (l *Log) Write(p []byte) (int, error) {
	if l == nil {
		return len(p), nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w != nil {
		_, _ = l.w.Write(p)
	}
	return len(p), nil
}

// Close ends the Log: nothing is written after it returns.
func (l *Log) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.w = nil
}

package ante

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/testcheck"
)

// A host that stopped says how it ended and why: its exit, and the last
// line Ante wrote to stderr; the bridge's log has its start and its exit,
// as pi's has (an out-of-memory kill reads "signal: killed").
func TestStoppedSaysWhy(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "ante")
	testcheck.Write(t, bin, "#!/bin/sh\necho 'Error: settings.json is broken' >&2\nexit 1\n")
	testcheck.NoErr(t, os.Chmod(bin, 0o700))
	var log lockedBuffer
	h, err := startHost(bridged(bin, nil, agentproc.NewLog(&log, Command)), t.TempDir(), agentproc.NewLog(io.Discard, Command))
	testcheck.NoErr(t, err)
	<-h.exited
	if err := h.send(opInterrupt); err == nil || err.Error() != "Ante's host has stopped (exit 1): Error: settings.json is broken" {
		t.Errorf("got %v", err)
	}
	h.kill()
	testcheck.Wait(t, "the host's exit in the log", func() bool {
		return strings.Contains(log.String(), " exit status 1\n")
	})
	if got := log.String(); !strings.HasPrefix(got, Command+": started pid=") || !strings.Contains(got, `args=["serve" "--stdio"]`) ||
		!strings.Contains(got, Command+": exited pid=") {
		t.Errorf("log %q", got)
	}
}

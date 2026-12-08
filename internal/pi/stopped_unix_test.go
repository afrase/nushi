//go:build unix

package pi

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/testcheck"
)

// A pi that stopped says how it ended and why: its exit, and the last
// line it wrote to stderr, as Ante's host does (an out-of-memory kill
// reads "SIGKILL", not a crash).
func TestStoppedSaysHow(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "pi")
	testcheck.Write(t, bin, "#!/bin/sh\necho 'Error: models.json is broken' >&2\nexit 1\n")
	testcheck.NoErr(t, os.Chmod(bin, 0o700))
	log := agentproc.NewLog(io.Discard, "pi-acp")
	p, err := startProc(func(cwd string, args ...string) (agentproc.Program, error) {
		return spawn(bin, cwd, args, io.Discard, log)
	}, log, t.TempDir())
	testcheck.NoErr(t, err)
	<-p.exited
	err = p.stopped()
	if err == nil || err.Error() != "the agent has stopped (exit 1): Error: models.json is broken" {
		t.Errorf("got %v", err)
	}
	if !errors.Is(err, errStopped) {
		t.Errorf("%v isn't errStopped", err)
	}
}

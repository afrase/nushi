//go:build unix

package gitstore

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A ctx that ends while the gc after a commit runs leaves the commit
// made and its hash given: the caller's Undo needs it.
func TestCommitGivesItsHashWhenCtxEndsInTheGC(t *testing.T) {
	needGit(t)
	realGit, err := exec.LookPath("git")
	testcheck.NoErr(t, err)
	s, gitDir, tree := open(t, t.TempDir())

	// A git in front of the real one that, for gc, says it started and
	// then waits on a pipe nobody writes, until ctx's end kills it.
	dir := t.TempDir()
	started, hold := filepath.Join(dir, "started"), filepath.Join(dir, "hold")
	testcheck.NoErr(t, syscall.Mkfifo(started, 0o600))
	testcheck.NoErr(t, syscall.Mkfifo(hold, 0o600))
	bin := filepath.Join(dir, "bin")
	testcheck.NoErr(t, os.Mkdir(bin, 0o700))
	script := "#!/bin/sh\nfor a; do\n  if [ \"$a\" = gc ]; then\n" +
		"    echo gc > \"$NUSHI_TEST_GC_STARTED\"\n    exec cat \"$NUSHI_TEST_GC_HOLD\"\n  fi\ndone\n" +
		"exec \"$NUSHI_TEST_REAL_GIT\" \"$@\"\n"
	testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700))
	t.Setenv("NUSHI_TEST_GC_STARTED", started)
	t.Setenv("NUSHI_TEST_GC_HOLD", hold)
	t.Setenv("NUSHI_TEST_REAL_GIT", realGit)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		f, err := os.Open(started)
		if err == nil {
			_, _ = io.ReadAll(f)
			_ = f.Close()
		}
		cancel()
	}()
	t.Cleanup(func() {
		// Lets the reader go if no gc ever opened the pipe.
		if f, err := os.OpenFile(started, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			_ = f.Close()
		}
	})

	testcheck.Write(t, filepath.Join(tree, "bread.md"), "Rye, two loaves.\n")
	hash, changed, err := s.Commit(ctx, "Bakery")
	if err != nil || !changed {
		t.Fatalf("Commit = %q, %v, %v; want the commit's hash", hash, changed, err)
	}
	if head := strings.TrimSpace(inStore(t, gitDir, tree, "rev-parse", "HEAD")); hash != head {
		t.Fatalf("hash = %q, want HEAD %q", hash, head)
	}
}

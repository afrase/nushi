//go:build unix

package freehand

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// A `freehand models` that runs past its time is ended with what it
// started (procgroup.Bound): one that left a process holding its stdout
// can't keep the run, and the chat's pickers, waiting on it.
func TestListModelsEndsWhatItStartedAtItsTime(t *testing.T) {
	bin := filepath.Join(t.TempDir(), CLI)
	testcheck.Write(t, bin, "#!/bin/sh\nsleep 30 &\nsleep 30\n")
	testcheck.NoErr(t, os.Chmod(bin, 0o700))
	start := time.Now()
	_, err := listModels(context.Background(), bin, 200*time.Millisecond)
	if err == nil {
		t.Error("a run past its time listed models")
	}
	// The timeout, and Bound's second for what's left to let go of stdout,
	// with room for a slow machine; not the 30 s the grandchild sleeps.
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}

// A `freehand models` that prints past modelsMaxOutput runs to its end
// and fails saying so; before, a writer that took a short count either
// cut the list silently (its last line half a model) or killed freehand
// with SIGPIPE.
func TestListModelsSaysWhenItPrintedTooMuch(t *testing.T) {
	bin := filepath.Join(t.TempDir(), CLI)
	testcheck.Write(t, bin, "#!/bin/sh\nyes local/fake-model | head -c 9000000\necho done >&2\n")
	testcheck.NoErr(t, os.Chmod(bin, 0o700))
	_, err := listModels(context.Background(), bin, time.Minute)
	if err == nil || err.Error() != "freehand models printed more than 4 MB" {
		t.Errorf("got %v", err)
	}
	testcheck.Write(t, bin, "#!/bin/sh\nseq 1000 | sed s,^,local/m,\n")
	if models, err := listModels(context.Background(), bin, time.Minute); err != nil || len(models) != 1000 {
		t.Errorf("1000 lines: %d models, %v", len(models), err)
	}
}

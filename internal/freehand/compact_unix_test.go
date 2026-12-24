//go:build unix

package freehand

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The script runs on Freehand's own Python, away from the chat's folder,
// and what it says back is read; one that is stopped is ended.
func TestRunCompactScript(t *testing.T) {
	dir := t.TempDir()
	bin, python := filepath.Join(dir, CLI), filepath.Join(dir, "python")
	testcheck.Write(t, bin, "#!"+python+"\n")
	testcheck.Write(t, python, `#!/bin/sh
{ pwd; echo "$1"; cat; } > '`+dir+`/ran'
echo '{"summary":"The beds are drawn.","tokens":400}'
`)
	testcheck.NoErr(t, os.Chmod(python, 0o700))
	got, err := runCompactScript(t.Context(), bin, "/beds/s1", "the \"sizes\"", io.Discard)
	if err != nil || got != (compacted{Summary: "The beds are drawn.", Tokens: 400}) {
		t.Errorf("%+v, %v", got, err)
	}
	if ran, _ := os.ReadFile(filepath.Join(dir, "ran")); string(ran) != "/\n-c\n"+`{"keep":"the \"sizes\"","session":"/beds/s1"}` {
		t.Errorf("ran %q", ran)
	}
	testcheck.Write(t, python, "#!/bin/sh\necho Traceback >&2\nexit 1\n")
	if _, err := runCompactScript(t.Context(), bin, "/beds/s1", "", io.Discard); err == nil {
		t.Error("a script that failed compacted")
	}
	testcheck.Write(t, python, "#!/bin/sh\nexec sleep 30\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := runCompactScript(ctx, bin, "/beds/s1", "", io.Discard); err == nil {
		t.Error("a stopped script compacted")
	}
}

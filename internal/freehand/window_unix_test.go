//go:build unix

package freehand

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// Freehand is asked for a window in a home of its own, which goes after,
// and never in the user's; one that hangs is ended at its time.
func TestAskWindowLeavesNothing(t *testing.T) {
	user, tmp := t.TempDir(), t.TempDir()
	t.Setenv("FREEHAND_HOME", user)
	t.Setenv("TMPDIR", tmp)
	out := t.TempDir()
	bin := filepath.Join(out, CLI)
	testcheck.Write(t, bin, `#!/bin/sh
echo "$FREEHAND_HOME $*" > '`+out+`/ran'
mkdir -p "$FREEHAND_HOME/sessions/20261223-000003-a7b8c9"
echo '{"model":"meadow-3","context_window":90000}' > "$FREEHAND_HOME/sessions/20261223-000003-a7b8c9/config.json"
while read -r line; do
  id=$(echo "$line" | sed 's/.*"id":\([^,}]*\).*/\1/')
  case "$line" in
  *'"initialize"'*) echo "{\"jsonrpc\":\"2.0\",\"id\":$id,\"result\":{\"protocolVersion\":1}}" ;;
  *'"session/new"'*) echo "{\"jsonrpc\":\"2.0\",\"id\":$id,\"result\":{\"sessionId\":\"20261223-000003-a7b8c9\"}}" ;;
  esac
done
`)
	testcheck.NoErr(t, os.Chmod(bin, 0o700))
	got, err := askWindow(t.Context(), bin, "-meadow-3")
	if err != nil || got != 90000 {
		t.Errorf("window = %d, %v", got, err)
	}
	ran, _ := os.ReadFile(filepath.Join(out, "ran"))
	if s := string(ran); !strings.HasPrefix(s, tmp+"/nushi-freehand-") || !strings.HasSuffix(s, " acp\n") || !strings.Contains(s, " --model=-meadow-3 ") {
		t.Errorf("ran %q", s)
	}

	testcheck.Write(t, bin, "#!/bin/sh\nexec sleep 30\n")
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := askWindow(ctx, bin, "meadow-3"); err == nil {
		t.Error("a freehand that says nothing gave a window")
	}
	for _, dir := range []string{user, tmp} {
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("left in %s: %v", dir, left)
		}
	}
}

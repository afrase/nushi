package claudemcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Add gives Claude the server's config on stdin: its headers and
// environment hold tokens, and an argument shows in the process list.
func TestAddGivesTheConfigOnStdin(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nhere=$(dirname \"$0\")\nprintf '%s\\n' \"$@\" > \"$here/args\"\ncat > \"$here/stdin\"\n"
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o700))
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	const config = `{"type":"http","url":"https://docs.example.com/mcp","headers":{"Authorization":"Bearer sample-value"}}`
	testcheck.NoErr(t, (Claude{}).Add(t.Context(), t.TempDir(), "user", "docs", config))

	args, err := os.ReadFile(filepath.Join(dir, "args"))
	testcheck.NoErr(t, err)
	if got, want := string(args), "mcp\nadd-json\n--scope\nuser\n--\ndocs\n-\n"; got != want {
		t.Errorf("claude's arguments = %q, want %q", got, want)
	}
	if strings.Contains(string(args), "sample-value") {
		t.Error("the config's secret is among claude's arguments")
	}
	in, err := os.ReadFile(filepath.Join(dir, "stdin"))
	testcheck.NoErr(t, err)
	if string(in) != config {
		t.Errorf("claude's stdin = %q, want the config", in)
	}
}

// A failing `claude mcp` is refused in claude's own words, its first
// maxSaid bytes marked as cut: what it printed is never read whole into
// memory and shown.
func TestAFailureKeepsTheHeadOfWhatClaudeSaid(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nyes 'MCP server docs already exists in user config' | head -c 2000000\nexit 1\n"
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o700))
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	err := (Claude{}).Remove(t.Context(), t.TempDir(), "user", "docs")
	if err == nil || len(err.Error()) > maxSaid+len("…") || !strings.HasPrefix(err.Error(), "MCP server docs already exists in user config\n") ||
		!strings.HasSuffix(err.Error(), "…") {
		t.Errorf("%d bytes: %.60q", len(fmt.Sprint(err)), fmt.Sprint(err))
	}
}

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/testcheck"
)

// scalesRan has the test binary be an MCP server on its stdin and stdout,
// which first writes the folder it runs in to the file that scalesRan names.
const scalesRan = "NUSHI_E2E_SCALES"

func serveScales() int {
	wd, _ := os.Getwd()
	if os.WriteFile(os.Getenv(scalesRan), []byte(wd), 0o600) != nil || mcpserver.Serve(context.Background(), os.Stdin, os.Stdout, scales{}) != nil {
		return 1
	}
	return 0
}

// scales is that server's one tool.
type scales struct{}

func (scales) List(context.Context) (json.RawMessage, string, error) {
	return json.RawMessage(`[{"name":"weigh","description":"Weighs a loaf","inputSchema":{"type":"object"}}]`), "", nil
}

func (scales) Call(context.Context, string, json.RawMessage) (string, bool, error) {
	return "750 grams", false, nil
}

// scalesEntry is that server's entry, and the file it writes when it runs.
func scalesEntry(t *testing.T) (entry, ran string) {
	t.Helper()
	path, err := os.Executable()
	testcheck.NoErr(t, err)
	ran = filepath.Join(t.TempDir(), "ran")
	return `{"command":"` + path + `","env":{"` + scalesRan + `":"` + ran + `"}}`, ran
}

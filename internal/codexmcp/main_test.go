package codexmcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/testcheck"
)

// Codex's config is read from its home (CODEX_HOME, else ~/.codex): the
// test's, never the user's. Run with fakeCLI set, the test binary is a
// fake `codex` instead (fakeCodexCLI).
func TestMain(m *testing.M) {
	if os.Getenv(fakeCLI) != "" {
		os.Exit(fakeCodexCLI())
	}
	if os.Getenv(fakeMCP) != "" {
		os.Exit(fakeMCPServer())
	}
	testcheck.RunInTempHome(m)
}

// fakeCLI names the file the fake codex writes what it was run with to.
const fakeCLI = "NUSHI_TEST_FAKE_CODEX"

// fakeCodexCLI is `codex mcp login|logout`: it writes its arguments, its
// folder and CODEX_HOME to the file fakeCLI names, a line each, and with
// NUSHI_TEST_FAKE_CODEX_FAIL set fails as Codex does, its last line
// quoting a token.
func fakeCodexCLI() int {
	wd, _ := os.Getwd()
	record := strings.Join(os.Args[1:], " ") + "\n" + wd + "\n" + os.Getenv("CODEX_HOME") + "\n"
	if err := os.WriteFile(os.Getenv(fakeCLI), []byte(record), 0o600); err != nil {
		return 3
	}
	if os.Getenv(fakeCLI+"_FAIL") != "" {
		_, _ = fmt.Fprintln(os.Stdout, "Opening the browser")
		_, _ = fmt.Fprintln(os.Stderr, "Error: OAuth login failed: token s3cret-oven-token refused")
		return 1
	}
	_, _ = fmt.Fprintln(os.Stdout, "Successfully logged in to the MCP server.")
	return 0
}

// fakeMCP has the test binary serve MCP on its stdin and stdout instead
// (fakeMCPServer): the stdio server the live test gives Codex.
const fakeMCP = "NUSHI_TEST_FAKE_MCP"

// fakeMCPServer serves one tool, "knead", through Nushi's own MCP server
// code, with no daemon behind it.
func fakeMCPServer() int {
	if err := mcpserver.Serve(context.Background(), os.Stdin, os.Stdout, kneadTool{}); err != nil {
		return 1
	}
	return 0
}

type kneadTool struct{}

func (kneadTool) List(context.Context) (json.RawMessage, string, error) {
	return json.RawMessage(`[{"name":"knead","description":"Kneads the dough","inputSchema":{"type":"object"}}]`), "", nil
}

func (kneadTool) Call(context.Context, string, json.RawMessage) (string, bool, error) {
	return "kneaded", false, nil
}

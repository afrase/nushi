package api

import (
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/features/trust"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
)

// mcpJSONAgent says a folder with a .mcp.json runs its servers, as
// Claude's trust check does.
type mcpJSONAgent struct{}

func (mcpJSONAgent) Runs(folder string) ([]model.FolderRun, string, error) {
	file := filepath.Join(folder, ".mcp.json")
	if _, err := os.Stat(file); err != nil {
		return nil, "", nil //nolint:nilerr // nothing to run
	}
	return []model.FolderRun{{File: file, What: "An MCP server", Command: "mail-server"}}, "key", nil
}
func (mcpJSONAgent) Key(string) string                      { return "key" }
func (mcpJSONAgent) Trusted(string, []string) (bool, error) { return false, nil }

// withMCPJSON is a new folder holding a .mcp.json.
func withMCPJSON(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, ".mcp.json"), `{"mcpServers":{"mail":{"command":"mail-server"}}}`)
	return dir
}

// The assistant's home holds the servers added for the assistant alone
// in its .mcp.json, which the trust gate would leave unchecked for good:
// the home is Nushi's own folder, so it is checked, by any spelling of
// its path; any other folder with a .mcp.json still waits for trust.
func TestMcpHealthInTheAssistantsHome(t *testing.T) {
	cfg := &countedChecks{}
	st := store.New(t.TempDir())
	svc := chats.New(t.Context(), []chats.Kind{{Harness: model.HarnessInfo{Name: "a", Title: "A"}}},
		chats.Options{Remembered: st, Sessions: st, Scratch: t.TempDir()})
	home := withMCPJSON(t)
	link := filepath.Join(t.TempDir(), "home")
	testcheck.NoErr(t, os.Symlink(home, link))
	c := client(t, New(Services{Chats: svc, Trust: trust.New(map[string]trust.Agent{"a": mcpJSONAgent{}}, st),
		MCP:       map[string]*mcp.Service{"a": mcp.New("a", cfg, nil)},
		Assistant: &fakeAssistant{state: model.Assistant{On: true, Agent: "a", Home: home}}}))
	list := func(folder string) *nushiv1.ListMcpServersResponse {
		t.Helper()
		resp, err := c.ListMcpServers(t.Context(), connect.NewRequest(&nushiv1.ListMcpServersRequest{Folder: folder, CheckHealth: true, Agent: "a"}))
		testcheck.NoErr(t, err)
		return resp.Msg
	}

	if got := list(withMCPJSON(t)); cfg.checks.Load() != 0 || got.CheckError != notCheckedUntrusted {
		t.Fatalf("another folder with a .mcp.json: %d checks, check error %q", cfg.checks.Load(), got.CheckError)
	}
	for i, folder := range []string{home, link} {
		got := list(folder)
		if cfg.checks.Load() != int32(i+1) || got.CheckError != "" || got.Servers[0].State != "connected" {
			t.Fatalf("the home as %s: %d checks, %v", folder, cfg.checks.Load(), got)
		}
	}
	if trusted, err := st.TrustedFolders(); err != nil || len(trusted) != 0 {
		t.Errorf("checking the home trusted %v, %v", trusted, err)
	}
}

package api

import (
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/features/trust"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/pi"
	"github.com/afrase/nushi/internal/pigmcp"
	"github.com/afrase/nushi/internal/shellenv"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
)

// The owner's report, 2026-12-09: PiG uninstalled, its agent folder left
// behind, and Settings › MCP servers still drew it, its check failed in
// red and its Project group said to run pig to trust the folder. The
// daemon says what the app needs to leave it out, the same as for an
// agent never installed: ListAgents gives it with no path, not ready,
// "Not installed", while its MCP config still reads (its servers, a
// folder it doesn't trust) and its check fails for want of the CLI. The
// app keys on the path (agents.dart's installed), not on that error's
// words.
func TestAnAgentGoneWithItsConfigLeft(t *testing.T) {
	bin := t.TempDir() // no pig in it
	agentDir := filepath.Join(t.TempDir(), "pig-agent")
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	testcheck.Write(t, filepath.Join(agentDir, "mcp.json"), `{"mcpServers":{"notes":{"command":"notes-mcp"}}}`)

	found := agents.New([]agents.Agent{{Name: "pig", Title: "PiG", CLI: "pig"}}, agents.Run(nil), shellenv.Off([]string{"PATH=" + bin}))
	st := store.New(t.TempDir())
	svc := chats.New(t.Context(), []chats.Kind{{Harness: model.HarnessInfo{Name: "pig", Title: "PiG"}, MCP: true}},
		chats.Options{Remembered: st, Sessions: st, Scratch: t.TempDir()})
	found.UseChats(svc)
	cfg := pigmcp.PiG{Flavor: pi.PiG, Run: func() (model.AgentRun, error) { return found.Run("pig") }}
	c := client(t, New(Services{Chats: svc, Agents: found, Trust: trust.New(map[string]trust.Agent{"pig": pi.Trust{}}, st),
		MCP: map[string]*mcp.Service{"pig": mcp.New("pig", cfg, nil)}}))

	list, err := c.ListAgents(t.Context(), connect.NewRequest(&nushiv1.ListAgentsRequest{}))
	testcheck.NoErr(t, err)
	if a := list.Msg.Agents; len(a) != 1 || !a[0].Mcp || a[0].Path != "" || a[0].Ready || a[0].Problem != "Not installed" {
		t.Fatalf("ListAgents = %v, want PiG with MCP, no path, not ready, Not installed", a)
	}

	folder := t.TempDir()
	resp, err := c.ListMcpServers(t.Context(), connect.NewRequest(&nushiv1.ListMcpServersRequest{Folder: folder, CheckHealth: true, Agent: "pig"}))
	testcheck.NoErr(t, err)
	if got, want := resp.Msg.CheckError, "PiG isn't installed: there's no pig on PATH"; got != want {
		t.Errorf("check error %q, want %q", got, want)
	}
	if s := resp.Msg.Servers; len(s) != 1 || s[0].Name != "notes" || s[0].Scope != "user" {
		t.Errorf("servers %v, want the one its folder keeps", s)
	}
	if ft := resp.Msg.FolderTrusted; ft == nil || *ft {
		t.Errorf("folder_trusted %v, want false", ft)
	}
}

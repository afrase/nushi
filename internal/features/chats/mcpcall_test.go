package chats

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// A copy saved before Nushi kept an MCP call's server and tool has the
// harness read them again from the title, for a call and for an ask, so
// an old show or dev server call is still one; other items are left as
// they were.
func TestSavedMCPCallsAreReadAgain(t *testing.T) {
	_, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	items := []model.Item{
		{ID: "s", Kind: model.ToolCall, Title: "mcp__nushi__show", ToolKind: "other", Input: `{"path":"a.html"}`},
		{ID: "p", Kind: model.Permission, Title: "mcp__nushi__preview_start"},
		{ID: "g", Kind: model.ToolCall, Title: "mcp__github__search_issues", Tool: "mcp__github__search_issues"},
		{ID: "b", Kind: model.ToolCall, Title: "mcp__nushi__show", Tool: "Bash", ToolKind: "execute"},
		{ID: "m", Kind: model.AgentMessage, Title: "mcp__nushi__show"},
		{ID: "k", Kind: model.ToolCall, Title: "x", MCPServer: "kept", MCPTool: "as is"},
	}
	c.mu.Lock()
	c.savedLocked(items)
	c.mu.Unlock()
	if !isShow(items[0]) || !isPreviewStart(items[1]) {
		t.Errorf("Nushi's calls: %+v, %+v", items[0], items[1])
	}
	if items[2].MCPServer != "github" || items[2].MCPTool != "search_issues" {
		t.Errorf("an MCP call: %q, %q", items[2].MCPServer, items[2].MCPTool)
	}
	if items[3].MCPServer != "" || items[4].MCPServer != "" {
		t.Errorf("a command named so, or a message: %+v, %+v", items[3], items[4])
	}
	if items[5].MCPServer != "kept" || items[5].MCPTool != "as is" {
		t.Errorf("a call read before: %+v", items[5])
	}
}

// A read of another chat (chats_list, chat_read; ADR 0158) is none of
// Nushi's calls that show or start something, and writes nothing.
func TestAReadOfAChatIsNoShowOrWrite(t *testing.T) {
	for _, tool := range []string{"chats_list", "chat_read"} {
		it := model.Item{ID: "r", Kind: model.ToolCall, Title: "mcp__nushi__" + tool, ToolKind: "other", Status: "completed",
			MCPServer: ToolsServer, MCPTool: tool, Input: `{"id":"chat-1"}`}
		if isShow(it) || isPreviewStart(it) || isServerTool(it) || len(writtenBy([]model.Item{it})) > 0 {
			t.Errorf("%s read as a show, a dev server's call or a write", tool)
		}
	}
}

// The card of an ask for one of Nushi's tools has the call's input, by
// which it names the chats: Claude's from the ask, Codex's from the call
// it is for. A call without arguments differs from one whose arguments
// aren't known.
func TestANushiToolsAskHasItsInput(t *testing.T) {
	_, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.addLocked(model.Item{ID: "codex", Kind: model.ToolCall, Title: "mcp.nushi.chats_delete", MCPServer: ToolsServer, MCPTool: "chats_delete", Input: `{"arguments":{"ids":["rye"]}}`})
	c.mu.Unlock()
	for _, tt := range []struct {
		call acp.ToolCallUpdate
		want string
	}{
		{acp.ToolCallUpdate{ToolCallID: "a", Title: "mcp__nushi__chats_delete", RawInput: json.RawMessage(`{"ids":["bun"]}`)}, "bun"},
		{acp.ToolCallUpdate{ToolCallID: "codex"}, "rye"},
		{acp.ToolCallUpdate{ToolCallID: "b", Title: "mcp__nushi__chat_send", RawInput: json.RawMessage(`{"id":"bun","text":"Hi"}`)}, "bun"},
		{acp.ToolCallUpdate{ToolCallID: "c", Title: "mcp__nushi__chats_archive", RawInput: json.RawMessage(` {} `)}, "{}"},
		{acp.ToolCallUpdate{ToolCallID: "d", Title: "mcp__nushi__chats_archive"}, ""},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			_, _ = c.RequestPermission(ctx, &acp.RequestPermissionRequest{SessionID: "s1", ToolCall: tt.call,
				Options: []acp.PermissionOption{{OptionID: "yes", Name: "Yes", Kind: "allow_once"}}})
		}()
		eventually(t, c, func() bool { return len(c.waiting) == 1 })
		c.mu.Lock()
		got := c.items[len(c.items)-1].Input
		c.mu.Unlock()
		cancel()
		eventually(t, c, func() bool { return len(c.waiting) == 0 })
		if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
			t.Errorf("%s: the card's input is %q, want %q", tt.call.ToolCallID, got, tt.want)
		}
	}
}

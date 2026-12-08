package opencode

import (
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// A direct call of one of Nushi's tools is read by its title; a Code Mode
// script and another server's tool aren't.
func TestToolCallReadsADirectCallOfNushisTools(t *testing.T) {
	for title, want := range map[string]string{
		"nushi_show":          "show",
		"nushi_preview_start": "preview_start",
		"execute":             "",
		"nushi_":              "",
		"docs_show":           "",
		"shell":               "",
	} {
		it := model.Item{Kind: model.ToolCall, Title: title, ToolKind: "other"}
		harness.ToolCall(&it, nil, nil)
		if it.MCPTool != want || (want != "") != (it.MCPServer == toolsServer) {
			t.Errorf("%s: read as %q, %q", title, it.MCPServer, it.MCPTool)
		}
	}
}

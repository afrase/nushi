package opencode

import (
	"strings"

	"github.com/afrase/nushi/internal/model"
)

// toolsServer is the name Nushi gives its own tools' MCP server
// (chats.ToolsServer, which an agent package doesn't import; knownagents'
// test holds the two together).
const toolsServer = "nushi"

// readMCP reads a direct call of one of Nushi's tools: opencode titles it
// `nushi_<tool>`, its input the tool's arguments. It makes one only where
// the user's config denies its Code Mode tool (`execute`); else it calls
// them from a script there, one call that names no file, which isn't read
// (docs/facts/opencode.md).
func readMCP(it *model.Item) {
	if tool, ok := strings.CutPrefix(it.Title, toolsServer+"_"); ok && tool != "" {
		it.MCPServer, it.MCPTool = toolsServer, tool
	}
}

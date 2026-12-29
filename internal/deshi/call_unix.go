//go:build unix

package deshi

import (
	"encoding/json"
	"strings"
	"time"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/toolcall"
)

// toolServers is the library's one tool for the tools of all servers.
const toolServers = "mcp"

// toolCall shows an image read by its path and a server tool by its server
// and name, with its own arguments as the input. A lookup is a search, so
// asking what show does isn't taken for showing a file.
func (v *view) toolCall(call harness.Call, at time.Time) *command {
	c := &command{asked: true, item: model.Item{ID: call.Call + v.mark, Kind: model.ToolCall, Title: firstLine(call.Tool),
		ToolKind: "other", Tool: call.Tool, Status: "pending", Started: at}}
	v.commands[call.Call] = c
	if call.Tool == "view_image" {
		c.item.ToolKind, c.item.Input = "read", string(call.Input)
		var args struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(call.Input, &args) == nil && args.Path != "" {
			c.item.Title, c.item.Paths = firstLine("View image "+args.Path), []string{args.Path}
		}
		return c
	}
	server, tool, arguments := wanted(call.Input)
	switch {
	case call.Tool != toolServers || server == "":
		c.item.Input = string(call.Input)
	case tool == "":
		c.item.Title, c.item.ToolKind = firstLine("Looked up "+server), "search"
	case arguments == nil:
		c.item.Title, c.item.ToolKind = firstLine("Looked up "+tool+" in "+server), "search"
	default:
		c.item.Title = firstLine(tool + " (" + server + ")")
		c.item.MCPServer, c.item.MCPTool, c.item.Input = server, tool, string(arguments)
	}
	return c
}

// wanted reads the input of toolServers. arguments is nil when there are none,
// and then the library calls nothing: it says what the server or the tool is
// for. Some models write them as a text that holds the object.
func wanted(input json.RawMessage) (server, tool string, arguments json.RawMessage) {
	var in struct {
		Server, Tool string
		Arguments    json.RawMessage
	}
	if json.Unmarshal(input, &in) != nil {
		return "", "", nil
	}
	var text string
	switch {
	case len(in.Arguments) == 0 || json.Unmarshal(in.Arguments, &text) == nil && text == "": // null too
		return in.Server, in.Tool, nil
	case json.Valid([]byte(text)):
		return in.Server, in.Tool, json.RawMessage(text)
	}
	return in.Server, in.Tool, in.Arguments
}

// answered takes what the model is told of such a call.
func (v *view) answered(c *command, b harness.CommandResult) {
	if v.pictures != nil {
		c.item.Images = v.pictures(c.item.ID, b.Images)
	}
	c.item.Status, c.item.Text = "completed", toolcall.Fence(b.Text)
	switch {
	case b.How == "stopped" && c.item.MCPTool == askTool.Name: // by a message or a Stop
		c.item.Text = "The question was taken back."
	case b.How != "ended":
		c.item.Status = "failed"
	case b.Failed:
		c.item.Status, c.item.Text = "failed", toolcall.Fence(ownWords(b.Text, len(b.Images)))
	default:
		c.item.Text = ownWords(b.Text, len(b.Images))
	}
}

// ownWords is what a tool said, without the lines that the library adds for the
// model: the last one says how it went, and some before it name the pictures,
// of which the row shows so many.
func ownWords(text string, shown int) string {
	text, _ = cutLast(text)
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0 && shown > 0 && strings.HasPrefix(lines[i], "[image: "); i-- {
		if strings.HasSuffix(lines[i], ", shown below]") {
			lines = append(lines[:i], lines[i+1:]...)
			shown--
		}
	}
	return strings.Join(lines, "\n")
}

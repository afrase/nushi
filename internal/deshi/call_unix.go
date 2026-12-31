//go:build unix

package deshi

import (
	"encoding/json"
	"strings"
	"time"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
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
		c.plan = v.program == program && server == ToolsServer && tool == planTool.Name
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

// answered takes what came of such a call.
func (v *view) answered(c *command, b harness.CommandResult) {
	if v.pictures != nil {
		c.item.Images = v.pictures(c.item.ID, b.Images)
	}
	c.item.Status = "completed"
	if b.How == "stopped" && c.item.MCPTool == askTool.Name { // by a message or a Stop
		c.item.Text = "The question was taken back."
		return
	}
	how, out := outcome(b), written(b)
	if b.How == "stopped" && c.item.MCPServer != "" && !c.plan {
		how = strings.TrimSuffix(how, ".") + ". " + maybeDone
	}
	if b.How != "ended" || b.Failed {
		c.item.Status, out = "failed", fenced(out)
	}
	c.item.Text = paragraphs(how, out, unseen(b.Files))
	if c.item.Status == "failed" && c.item.Text == "" {
		c.item.Text = noReason
	}
}

const (
	// maybeDone follows a stop: the server had the call already.
	maybeDone = "The tool may have done it all the same."
	noReason  = "No reason was given."
)

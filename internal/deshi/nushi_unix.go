//go:build unix

package deshi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/mcpserver"
)

// nushi is the tool server of Nushi's own tools for one session. It calls them
// in this process, by the key that the chat has for the session (ADR 0043).
type nushi struct {
	name  string
	key   string
	tools Tools
	id    acp.SessionID
	ask   Ask
	prune func() bool
	// shown gets the id of a call to ask's row once the chat shows it.
	shown <-chan string
}

// serve gives the session Nushi's tools, by the key in the entry of the MCP
// server that the chat names for them. What the entry would start isn't
// started. An entry of any other server isn't used.
func (s *session) serve(id acp.SessionID, ask Ask, entries []acp.MCPServer) {
	from := s.host.nushisTools()
	for _, e := range entries {
		if e.Stdio == nil || from == nil {
			continue
		}
		if i := slices.IndexFunc(e.Stdio.Env, func(v acp.EnvVariable) bool { return v.Name == mcpserver.KeyEnv }); i >= 0 {
			s.chat.Serve(nushi{
				name: e.Stdio.Name, key: e.Stdio.Env[i].Value, tools: from, id: id, ask: ask, shown: s.asks,
				prune: s.host.wished().PruneContext,
			})
			return
		}
	}
}

func (n nushi) Name() string { return n.name }

// Tools also offers ask where a person can answer. Deshi checks this list
// before each message and call, so an open chat follows the pruning switch.
func (n nushi) Tools(context.Context) (string, []harness.Tool, error) {
	granted, grant, err := n.tools.Granted(n.key)
	if err != nil {
		return "", nil, err
	}
	var hints []string
	var out []harness.Tool
	if !grant.Hidden {
		hints = append(hints, "When interacting with the user, prefer Nushi MCP tools.")
		out = append(out, askTool)
	}
	if grant.Issue != nil {
		// The first message need not name the issue. Never include its text.
		hints = append(hints, "Jira issue: "+grant.Issue.Key+".")
	}
	if n.prune != nil && n.prune() {
		hints = append(hints, "When space is tight, prune_context trims tool results without changing history.")
		out = append(out, harness.PruneContextTool())
	}
	for _, t := range granted {
		out = append(out, harness.Tool{Name: t.Name, Description: t.Description, Schema: t.InputSchema})
	}
	return strings.Join(hints, " "), out, nil
}

// Call runs a tool. Its error is the tool's own word, which the model reads.
func (n nushi) Call(ctx context.Context, tool string, arguments json.RawMessage) (harness.ToolResult, error) {
	call := n.tools.Call
	if tool == askTool.Name && n.tools.Seen(n.key) {
		call = n.question
	}
	text, err := call(ctx, n.key, tool, arguments)
	switch {
	case ctx.Err() != nil: // called off: no word of the tool's
		return harness.ToolResult{}, ctx.Err()
	case err != nil:
		return harness.ToolResult{Text: err.Error(), Failed: true}, nil //nolint:nilerr // an error here would say that nobody knows what was done
	}
	return harness.ToolResult{Text: text}, nil
}

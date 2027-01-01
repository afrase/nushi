//go:build unix

package deshi

import (
	"context"
	"encoding/json"
	"slices"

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
	plans func() bool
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
			key := e.Stdio.Env[i].Value
			issue := from.IssueKey(key)
			s.show.Lock()
			s.jiraKey = issue
			s.show.Unlock()
			s.chat.Serve(nushi{
				name: e.Stdio.Name, key: key, tools: from, id: id, ask: ask, shown: s.asks,
				plans: s.host.livePlans, prune: s.host.pruneContext,
			})
			return
		}
	}
}

// addIssue supplies the key separately from tool discovery. A new chat
// or a chat after compaction need not name its issue in the message.
func (s *session) addIssue(p *harness.Prompt) {
	s.show.Lock()
	defer s.show.Unlock()
	if s.jiraKey != "" && !s.view.hasMessage {
		p.Notes = append(p.Notes, harness.Note{Kind: "jira", Text: s.jiraKey})
	}
}

func (n nushi) Name() string { return n.name }

// Deshi checks Tools before each message and call, so both switches apply
// even if the model remembers a tool from earlier in the chat.
func (n nushi) Tools(context.Context) (string, []harness.Tool, error) {
	granted, grant, err := n.tools.Granted(n.key)
	if err != nil {
		return "", nil, err
	}
	var out []harness.Tool
	if !grant.Hidden {
		out = append(out, askTool)
		if n.plans() {
			out = append(out, planTool)
		}
	}
	if n.prune != nil && n.prune() {
		out = append(out, harness.PruneContextTool())
	}
	for _, t := range granted {
		out = append(out, harness.Tool{Name: t.Name, Description: t.Description, Schema: t.InputSchema})
	}
	return "", out, nil
}

// Call runs a tool. Its error is the tool's own word, which the model reads.
func (n nushi) Call(ctx context.Context, tool string, arguments json.RawMessage) (harness.ToolResult, error) {
	call := n.tools.Call
	switch {
	case !n.tools.Seen(n.key):
	case tool == askTool.Name:
		call = n.question
	case tool == planTool.Name && n.plans():
		call = updatePlan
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

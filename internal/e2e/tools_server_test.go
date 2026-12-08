package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/daemon/daemontest"
	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/testcheck"
)

// newSessions are the MCP servers each session/new gave its agent, in
// order, as the agents read them off their pipes, and the sessions each
// session/load asked for.
type newSessions struct {
	mu       sync.Mutex
	asks     [][]acp.MCPServer
	loads    []acp.SessionID
	loadAsks [][]acp.MCPServer
	inits    int // the agents started: each initialize
}

// started is how many agents were started (initialize).
func (n *newSessions) started() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.inits
}

// reader is a writer of one agent's input, a line a message.
func (n *newSessions) reader() io.Writer { return &sessionLines{to: n} }

func (n *newSessions) all() [][]acp.MCPServer {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.asks)
}

// loadedWith is the MCP servers each session/load gave its agent, in
// order.
func (n *newSessions) loadedWith() [][]acp.MCPServer {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.loadAsks)
}

// loaded is the sessions session/load asked the agents for, in order.
func (n *newSessions) loaded() []acp.SessionID {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.loads)
}

// sessionLines is one agent's input, its unfinished line held.
type sessionLines struct {
	to   *newSessions
	line []byte
}

func (s *sessionLines) Write(p []byte) (int, error) {
	s.line = append(s.line, p...)
	for {
		i := bytes.IndexByte(s.line, '\n')
		if i < 0 {
			return len(p), nil
		}
		var m struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		var created acp.NewSessionRequest
		var load acp.LoadSessionRequest
		if json.Unmarshal(s.line[:i], &m) == nil {
			s.to.mu.Lock()
			switch {
			case m.Method == "session/new" && json.Unmarshal(m.Params, &created) == nil:
				s.to.asks = append(s.to.asks, created.MCPServers)
			case m.Method == "session/load" && json.Unmarshal(m.Params, &load) == nil:
				s.to.loads = append(s.to.loads, load.SessionID)
				s.to.loadAsks = append(s.to.loadAsks, load.MCPServers)
			case m.Method == "initialize":
				s.to.inits++
			}
			s.to.mu.Unlock()
		}
		s.line = s.line[i+1:]
	}
}

// A new chat's session/new gives its agent Nushi's tools server: this
// nushid as tools-mcp, with the daemon's socket and a key the tools
// accept. Its tools are the preview's and the dev servers', never one
// that reaches GitHub: an agent can never merge through Nushi (ADR 0069,
// 0100).
func TestANewSessionGetsTheToolsServer(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	folder := t.TempDir()
	a.start(&nushiv1.StartChatRequest{Agent: "claude-fake", Folder: folder})
	asks := d.sent.all()
	if len(asks) != 1 || len(asks[0]) != 1 || asks[0][0].Stdio == nil {
		t.Fatalf("session/new gave %+v, want the tools server", asks)
	}
	server := asks[0][0].Stdio
	env := map[string]string{}
	for _, v := range server.Env {
		env[v.Name] = v.Value
	}
	if server.Name != chats.ToolsServer || server.Command != daemontest.ToolsCommand || !slices.Equal(server.Args, []string{mcpserver.Command}) ||
		env[mcpserver.SocketEnv] != daemontest.ToolsSocket || env[mcpserver.KeyEnv] == "" {
		t.Fatalf("the tools server is %+v", server)
	}
	key := env[mcpserver.KeyEnv]

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, d.url+"/tools/list", http.NoBody)
	testcheck.NoErr(t, err)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	testcheck.NoErr(t, err)
	defer func() { _ = resp.Body.Close() }()
	var list struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	testcheck.NoErr(t, json.NewDecoder(resp.Body).Decode(&list))
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Contains(names, "show") || slices.ContainsFunc(names, func(n string) bool {
		return strings.Contains(n, "merge") || strings.Contains(n, "github") || strings.Contains(n, "pull")
	}) {
		t.Errorf("the chat's tools are %q", names)
	}
	testcheck.Write(t, filepath.Join(folder, "report.html"), "<h1>the report</h1>")
	if text, failed := show(t, d, key, "report.html"); failed {
		t.Errorf("the key from session/new: %q", text)
	}
}

// A Freehand or opencode chat gets Nushi's tools on session/new and again
// on the session/load that reopens it, with a key the tools take. Neither
// asks before a call: Freehand's model reaches them from its bash tool
// (`freehand mcp call`), opencode's from a Code Mode script (ADR 0068's
// amendment of 2026-12-08).
func TestAChatOfAnAgentThatNeverAsksGetsTheToolsServer(t *testing.T) {
	for _, agent := range []string{"freehand", "opencode"} {
		t.Run(agent, func(t *testing.T) {
			d := startDaemon(t, t.TempDir(), &acptest.History{})
			a := open(t, d)
			folder := t.TempDir()
			id := a.start(&nushiv1.StartChatRequest{Agent: agent, Folder: folder})
			keyOf := func(what string, servers []acp.MCPServer) string {
				t.Helper()
				if len(servers) != 1 || servers[0].Stdio == nil || servers[0].Stdio.Name != chats.ToolsServer {
					t.Fatalf("%s gave %+v, want the tools server", what, servers)
				}
				for _, v := range servers[0].Stdio.Env {
					if v.Name == mcpserver.KeyEnv {
						return v.Value
					}
				}
				t.Fatalf("%s gave the tools server no key", what)
				return ""
			}
			asks := d.sent.all()
			if len(asks) != 1 {
				t.Fatalf("%d session/new, want 1", len(asks))
			}
			key := keyOf("session/new", asks[0])
			testcheck.Write(t, filepath.Join(folder, "report.html"), "<h1>the report</h1>")
			if text, failed := show(t, d, key, "report.html"); failed {
				t.Errorf("the key from session/new: %q", text)
			}

			a = d.reopen(t)
			a.say(id, "second turn")
			loads := d.sent.loadedWith()
			if len(loads) == 0 {
				t.Fatal("the reopened chat sent no session/load")
			}
			key = keyOf("session/load", loads[len(loads)-1])
			if text, failed := show(t, d, key, "report.html"); failed {
				t.Errorf("the key from session/load: %q", text)
			}
		})
	}
}

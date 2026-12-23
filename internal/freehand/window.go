package freehand

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/model"
)

// windowTimeout bounds one run of askWindow, which takes about 0.3 s.
const windowTimeout = 10 * time.Second

// window is the context window of cfg's model in tokens, 0 when Freehand
// knows none: what models.json has for it (what the model's service or
// `freehand models --sync` said), else Freehand's own tables, by
// Config.AskWindow, asked once a model in a bridge, a failure included.
// Copilot's "auto" picks a model for each request, so it has no window.
//
//nolint:contextcheck // its answer is kept for every later caller, so it runs on the bridge's context, not the first one's
func (b *bridge) window(cfg sessionConfig, cache modelsCache) int {
	name := cfg.text("model")
	if name == "" || cfg.text("provider") == "copilot" && name == "auto" {
		return 0
	}
	if m := cache.Models[name]; m.ContextWindow > 0 {
		return m.ContextWindow
	}
	if b.cfg.AskWindow == nil {
		return 0
	}
	// Held while Freehand is asked, on purpose: a turn's end that asks for
	// the same model meanwhile waits for the one answer.
	b.windowsMu.Lock()
	defer b.windowsMu.Unlock()
	if w, ok := b.windows[name]; ok {
		return w
	}
	ctx, cancel := context.WithTimeout(b.ctx, windowTimeout)
	defer cancel()
	w, err := b.cfg.AskWindow(ctx, name)
	if err != nil {
		b.warn.Warnf("the context window of %q: %v", name, err)
	}
	if b.windows == nil {
		b.windows = map[string]int{}
	}
	b.windows[name] = w
	return w
}

// askWindow asks the freehand at bin for modelName's context window, 0 when
// it knows none. No command of Freehand's says it, but the config.json of a
// new session does, so it opens one in a FREEHAND_HOME of its own, removed
// after: nothing of the user's is read or written, no sign-in or key is
// used, and no request is made, as a session makes none before a prompt
// (the address given takes none either).
func askWindow(ctx context.Context, bin, modelName string) (int, error) {
	home, err := os.MkdirTemp("", "nushi-freehand-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(home) //nolint:errcheck // a temp folder
	args := []string{"--model=" + modelName, "--provider=openai-chat", "--api-base=http://127.0.0.1:1/v1", "acp"}
	p, err := agentproc.Pipe(bin, args, home, append(os.Environ(), "FREEHAND_HOME="+home), nil, false)
	if err != nil {
		return 0, err
	}
	defer p.Kill() // and waits, so the folder is let go of
	conn := acp.NewAgentConn(p.Out, p.In, func(*acp.AgentConn) acp.Client { return acp.UnimplementedClient{} },
		acp.WithWriteLimit(model.MaxAgentMessage), acp.WithReadLimit(agentproc.MaxRead))
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		return 0, fmt.Errorf("freehand acp: %w", err)
	}
	s, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: home, MCPServers: []acp.MCPServer{}})
	if err != nil {
		return 0, fmt.Errorf("freehand acp: %w", err)
	}
	sid := string(s.SessionID)
	if err := validateSessionID(sid); err != nil {
		return 0, err
	}
	root, err := os.OpenRoot(filepath.Join(home, "sessions"))
	if err != nil {
		return 0, err
	}
	defer root.Close() //nolint:errcheck // read only
	var cfg struct {
		Window int `json:"context_window"`
	}
	if !readInto(root, filepath.Join(sid, "config.json"), &cfg) {
		return 0, errors.New("the new session's config.json doesn't read")
	}
	return max(cfg.Window, 0), nil
}

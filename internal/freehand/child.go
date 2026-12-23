package freehand

import (
	"context"
	"errors"
	"fmt"
	"sync"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
)

// Child is a started `freehand acp`: the bridge's connection to it, and
// how its process ended.
type Child struct {
	Conn *acp.AgentConn
	// Ended says, once Conn has ended, how the process did ("exit 0",
	// "SIGKILL"; "" when that isn't known) and the line of its stderr
	// that says why, masked and cut (agentproc.Piped's How and Said). It
	// waits a bounded time for the exit. nil: nothing is known.
	Ended func() (how, said string)
}

// child is the running Child, with how it ended read once.
type child struct {
	Child
	once      sync.Once
	how, said string
}

func (c *child) ended() (how, said string) {
	c.once.Do(func() {
		if c.Ended != nil {
			c.how, c.said = c.Ended()
		}
	})
	return c.how, c.said
}

// stopGrace is how long `freehand acp` has to end once its connection
// shuts down, before the bridge closes it and kills it: agentproc.StopGrace,
// under the daemon's own wait for the bridge. A variable only so a test
// can shorten it.
var stopGrace = agentproc.StopGrace

func (b *bridge) closeChild() {
	b.childMu.Lock()
	c := b.child
	b.child = nil
	b.childMu.Unlock()
	if c == nil {
		return
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), stopGrace)
	defer cancel()
	if err := c.Conn.Shutdown(stopCtx); err != nil {
		_ = c.Conn.Close()
	}
}

func (b *bridge) childConn() (*acp.AgentConn, error) {
	b.childMu.Lock()
	defer b.childMu.Unlock()
	if b.child != nil {
		return b.child.Conn, nil
	}
	if b.cfg.Problem != nil {
		return nil, b.cfg.Problem
	}
	if b.cfg.StartChild == nil {
		return nil, errors.New("freehand-acp: child launcher not configured")
	}
	started, err := b.cfg.StartChild(&childClient{b: b})
	if err != nil {
		return nil, err
	}
	b.child = &child{Child: started}
	go b.watch(b.child)
	return started.Conn, nil
}

// watch ends Nushi's connection once `freehand acp` has ended, so the chat
// sees its agent quit, the bridge's last line saying how it ended and why
// (the chat shows it as why its agent quit), unless Nushi is loading a
// session (loading): that load answers with why Freehand quit
// (quitLoading), and Nushi, whose reopen failed, ends the bridge itself.
// Closed here first, the answer would be lost and the chat would see only
// the connection's end.
func (b *bridge) watch(c *child) {
	<-c.Conn.Done()
	b.mu.Lock()
	keep := b.closed || b.loading > 0
	b.mu.Unlock()
	if !keep && b.client != nil {
		b.warn.Warnf("Freehand quit%s, so the bridge ends", c.why())
		_ = b.client.Close()
	}
}

// why is how the process ended and the line of its stderr that says why,
// as " (SIGKILL)", " (exit 1: Error: …)"; "" when neither is known.
func (c *child) why() string {
	how, said := c.ended()
	switch {
	case how != "" && said != "":
		return fmt.Sprintf(" (%s: %s)", how, said)
	case how != "" || said != "":
		return " (" + how + said + ")"
	}
	return ""
}

// quitLoading says `freehand acp` quit while loading the chat: how it
// ended and the line of its stderr that says why; then, when not "",
// what that means for the load (", so the effort change wasn't
// applied"). Freehand that quits with 0 and says nothing is most likely
// a long chat whose replay overran Freehand's output (docs/facts/
// freehand.md), which a terminal's `freehand --resume` still opens, so
// the words say so. No final period: the bridge's last stderr line is
// shown inside the chat's "The agent quit unexpectedly (…)".
func (b *bridge) quitLoading(then string) string {
	var how, said string
	b.childMu.Lock()
	c := b.child
	b.childMu.Unlock()
	text := "Freehand quit while loading the chat"
	if c != nil {
		how, said = c.ended()
		text += c.why()
	}
	text += then
	if how == "exit 0" && said == "" {
		text += ". Freehand can fail to load a long chat; it still resumes with freehand --resume in a terminal"
	}
	return text
}

// quit says err, from a call to conn, failed because `freehand acp`
// ended under it: not because Nushi went, or the bridge is stopping it.
func (b *bridge) quit(conn *acp.AgentConn, err error) bool {
	if err == nil || conn.Err() == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.closed
}

// changeWord is what a pick of option key changes, for words.
func changeWord(key string) string {
	if key == "model" {
		return "model"
	}
	return "effort"
}

type childClient struct {
	acp.UnimplementedClient
	b *bridge
}

func (c *childClient) SessionUpdate(ctx context.Context, n *acp.SessionNotification) error {
	var working bool
	if s := c.b.getSession(string(n.SessionID)); s != nil {
		s.mu.Lock()
		suppress := s.suppressReplay
		working = s.busy
		s.mu.Unlock()
		if suppress {
			return nil
		}
	}
	if c.b.client == nil {
		return nil
	}
	err := c.b.client.SessionUpdate(ctx, n)
	// A long turn's usage is kept up as its tools finish; a replay's calls
	// (no turn) read nothing.
	if working && toolFinished(n.Update) {
		c.b.tellUsage(string(n.SessionID), nil)
	}
	return err
}

// toolFinished says u is a tool call's end.
func toolFinished(u acp.SessionUpdate) bool {
	t := u.ToolCallUpdate
	return u.SessionUpdate == "tool_call_update" && t != nil &&
		(t.Status == acp.ToolCallStatusCompleted || t.Status == acp.ToolCallStatusFailed)
}

func (c *childClient) RequestPermission(ctx context.Context, req *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	if c.b.client == nil {
		return nil, errors.New("client disconnected")
	}
	return c.b.client.RequestPermission(ctx, req)
}

// CreateElicitation passes a form Freehand asks for on to Nushi, which
// said in initialize (passed on unchanged) that it answers forms.
func (c *childClient) CreateElicitation(ctx context.Context, req *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	if c.b.client == nil {
		return nil, errors.New("client disconnected")
	}
	return c.b.client.CreateElicitation(ctx, req)
}

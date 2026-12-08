package ante

import (
	"context"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/ante/antetest"
)

// Ante's host dying mid-turn, with a prompt sent behind that turn: the
// turn fails, the prompt fails too (the host stopped, or the connection
// closed), neither hangs, and the bridge ends its connection, as its last
// session's host is gone: the client sees the agent quit and opens the
// chat again on a new bridge, where before every later prompt failed as
// "no open session" on a bridge that lived on. (acp-go's connection can't
// run in a synctest bubble, which would say when the prompt waits.)
func TestHostDiesMidTurn(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string, 1)}
	c, die := startDying(t, store)
	s, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	ask := func(text string) func(context.Context) (*acp.PromptResponse, error) {
		t.Helper()
		w, err := c.StartPrompt(ctx, &acp.PromptRequest{SessionID: s.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: text}}}})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	turn := ask("wait")
	<-store.Waiting
	queued := ask("and then this")
	die()
	if r, err := turn(ctx); err == nil {
		t.Errorf("the turn: %+v; want an error", r)
	}
	if r, err := queued(ctx); err == nil {
		t.Errorf("the prompt behind it: %+v; want an error", r)
	}
	ended(ctx, t, c)
}

// A host that dies between turns ends the bridge too: nothing runs to
// fail, and the next prompt would find no session.
func TestHostDiesBetweenTurns(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir()}
	c, die := startDying(t, store)
	s, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	prompt(t, c, s.SessionID, "hello")
	die()
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	ended(ctx, t, c)
}

// Closing the bridge's last session stops its host, which isn't its
// death: the bridge stays, and a new session runs on it.
func TestClosingTheLastSessionKeepsTheBridge(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir()}
	c := start(t, store)
	s, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	prompt(t, c, s.SessionID, "hello")
	if _, err := c.CloseSession(t.Context(), &acp.CloseSessionRequest{SessionID: s.SessionID}); err != nil {
		t.Fatal(err)
	}
	s2, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatalf("a new session after the close: %v", err)
	}
	if r := prompt(t, c, s2.SessionID, "again"); r.StopReason != "end_turn" {
		t.Errorf("a new session: %+v", r)
	}
}

// ended waits for the bridge to end the client's connection.
func ended(ctx context.Context, t *testing.T, c *peer) {
	t.Helper()
	select {
	case <-c.Done():
	case <-ctx.Done():
		t.Fatal("the bridge kept its connection with no host left")
	}
}

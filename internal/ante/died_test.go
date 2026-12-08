package ante

import (
	"context"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/ante/antetest"
)

// A host that dies between turns ends the bridge, as one that dies
// mid-turn does (acptest.BridgeLifecycle): nothing runs to fail, and the
// next prompt would find no session.
func TestHostDiesBetweenTurns(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir()}
	c, die := startDying(t, store)
	s, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	c.Turn(t, s.SessionID, "hello")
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
	c.Turn(t, s.SessionID, "hello")
	if _, err := c.CloseSession(t.Context(), &acp.CloseSessionRequest{SessionID: s.SessionID}); err != nil {
		t.Fatal(err)
	}
	s2, err := c.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatalf("a new session after the close: %v", err)
	}
	if r := c.Turn(t, s2.SessionID, "again"); r.StopReason != "end_turn" {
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

package ante

import (
	"context"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/ante/antetest"
)

// A steer while /compact runs (a turn Ante runs no model in, so nothing
// takes a steer) is refused as PromptRequired, so the client sends it as
// the next prompt; it used to be Injected and lost.
func TestSteerDuringCompact(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string, 1)}
	c := start(t, store)
	s, err := c.NewSession(context.Background(), &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	c.Turn(t, s.SessionID, "hello")
	compact := c.Begin(t, store.Waiting, s.SessionID, "/compact wait")
	if ok, err := c.Steer(t.Context(), s.SessionID, []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "go on"}}}); ok || err != nil {
		t.Errorf("steer = %v, %v; want PromptRequired", ok, err)
	}
	if err := c.Cancel(context.Background(), &acp.CancelNotification{SessionID: s.SessionID}); err != nil {
		t.Fatal(err)
	}
	compact()
}

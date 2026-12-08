package pi

import (
	"context"
	"io"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/pi/pitest"
)

// A pi that answers no Stop (PiG 0.5.3 after /sprite, docs/facts/pig.md)
// is killed once its abort has waited abortWait: the turn ends cancelled,
// as the Stop asked, and the session opens again on its file at the next
// prompt. Before the kill the turn ran on for good; before the reopen
// the Stop failed the turn as "the agent has stopped" and ended the
// bridge, which the daemon showed as a crash.
func TestPiThatIgnoresAStopIsKilled(t *testing.T) {
	was := abortWait
	abortWait = 50 * time.Millisecond
	t.Cleanup(func() { abortWait = was })
	store := &pitest.Store{Sessions: t.TempDir(), Waiting: make(chan string, 1)}
	c := start(t, store, io.Discard)
	s := openNew(t, c, t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	w, err := c.StartPrompt(ctx, &acp.PromptRequest{SessionID: s.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "deaf"}}}})
	if err != nil {
		t.Fatal(err)
	}
	next(ctx, t, store.Waiting, "the deaf run's wait")
	if err := c.Cancel(ctx, &acp.CancelNotification{SessionID: s.SessionID}); err != nil {
		t.Fatal(err)
	}
	if r, err := w(ctx); err != nil || r.StopReason != "cancelled" {
		t.Errorf("the stopped turn: %+v, %v; want cancelled", r, err)
	}
	if r := c.Turn(t, s.SessionID, "hello"); r.StopReason != "end_turn" {
		t.Errorf("the next prompt: %+v", r)
	}
}

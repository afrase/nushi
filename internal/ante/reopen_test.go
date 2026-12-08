package ante

import (
	"context"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/ante/antetest"
)

// A chat's host that dies while a side chat is open on the same bridge
// (side chats share the chat's agent) leaves the bridge running for the
// side chat, so the chat's session opens again at its next prompt, also
// once the side chat has closed; and the side chat's host dying beside
// the chat's does the same for the side chat. Before, every later prompt
// of the session whose host died failed as "no open session", for good.
func TestADeadSessionOpensAgainBesideAnother(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string, 1)}
	c := start(t, store)
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	open := func() acp.SessionID {
		t.Helper()
		s, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: "/work"})
		if err != nil {
			t.Fatal(err)
		}
		return s.SessionID
	}
	main, side := open(), open()
	dies := func(sid acp.SessionID, n int) { // a turn on sid whose host, the nth, dies in it
		t.Helper()
		w, err := c.StartPrompt(ctx, &acp.PromptRequest{SessionID: sid, Prompt: []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "wait"}}}})
		if err != nil {
			t.Fatal(err)
		}
		<-store.Waiting
		c.killHost(n)
		if r, err := w(ctx); err == nil { // its answer comes once the bridge has handled the death
			t.Errorf("the turn its host died in: %+v; want an error", r)
		}
	}
	said := func(sid acp.SessionID, text string) {
		t.Helper()
		if r := prompt(t, c, sid, text); r.StopReason != "end_turn" {
			t.Errorf("%q: %+v", text, r)
		}
		if texts := c.texts(sid); len(texts) == 0 || !strings.HasSuffix(texts[len(texts)-1], ":You said: "+text) {
			t.Errorf("after %q: %q", text, texts)
		}
	}
	dies(main, 0)
	said(main, "hello")
	dies(side, 1) // the side chat's, beside the chat's opened again
	said(side, "and here")
	dies(main, 2) // the chat's opened again
	if _, err := c.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: side}); err != nil {
		t.Fatal(err)
	}
	said(main, "again")
	if c.Err() != nil {
		t.Errorf("the bridge ended: %v", c.Err())
	}
}

// A prompt waiting behind a turn whose host died, beside another session,
// runs on the session opened again: nothing of it had reached Ante.
func TestAPromptBehindADeadTurnRunsOnTheReopenedSession(t *testing.T) {
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string, 1)}
	c := start(t, store)
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	main, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: "/work"}); err != nil {
		t.Fatal(err)
	}
	ask := func(text string) func(context.Context) (*acp.PromptResponse, error) {
		t.Helper()
		w, err := c.StartPrompt(ctx, &acp.PromptRequest{SessionID: main.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: text}}}})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	turn := ask("wait")
	<-store.Waiting
	queued := ask("and then this")
	c.killHost(0)
	if r, err := turn(ctx); err == nil {
		t.Errorf("the turn: %+v; want an error", r)
	}
	if r, err := queued(ctx); err != nil || r.StopReason != "end_turn" {
		t.Errorf("the prompt behind it: %+v, %v", r, err)
	}
}

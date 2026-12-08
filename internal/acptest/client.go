package acptest

import (
	"context"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/acp-go/steering"
	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/testcheck"
)

// turnTimeout bounds a turn a test waits for: one that never ends fails
// its test then, not at go test's 10 minutes.
const turnTimeout = 10 * time.Second

// Peer is a test's client of a bridge (Connect): the connection to the
// bridge, and the Client that keeps what the bridge sent.
type Peer struct {
	*acp.AgentConn
	*Client
	in     io.Closer     // the bridge's input, the client's side
	served chan struct{} // closed once serve has returned
}

// Connect runs serve, a bridge's Serve, for a client on pipes, and gives
// that client. Once the test ends the bridge's input closes, as the
// daemon stopping it does, and the test waits for serve to return (a
// serve that doesn't fails it). Nothing is sent yet: the caller
// initializes the connection.
func Connect(t *testing.T, serve func(in io.Reader, out io.Writer)) *Peer {
	t.Helper()
	toBridgeR, toBridgeW := io.Pipe()
	fromBridgeR, fromBridgeW := io.Pipe()
	p := &Peer{Client: &Client{}, in: toBridgeW, served: make(chan struct{})}
	go func() {
		defer close(p.served)
		serve(toBridgeR, fromBridgeW)
		_ = fromBridgeW.Close()
	}()
	p.AgentConn = acp.NewAgentConn(fromBridgeR, toBridgeW, func(*acp.AgentConn) acp.Client { return p.Client })
	t.Cleanup(func() {
		p.Leave()
		select {
		case <-p.served:
		case <-time.After(turnTimeout): // the daemon would have killed it long since
			t.Error("the bridge's Serve never returned")
		}
	})
	return p
}

// Leave closes the bridge's input, as the daemon stopping the bridge
// does; Served then says when serve has returned.
func (p *Peer) Leave() { _ = p.in.Close() }

// Served is closed once the bridge's serve has returned.
func (p *Peer) Served() <-chan struct{} { return p.served }

// Steer hands prompt to the session's running turn, and says whether it
// took it (steering's Injected).
func (p *Peer) Steer(ctx context.Context, sid acp.SessionID, prompt []acp.ContentBlock) (bool, error) {
	outcome, err := steering.Steer(ctx, p.AgentConn, string(sid), prompt)
	return outcome == steering.Injected, err
}

// Turn sends text as a prompt and gives the turn's answer; an error
// fails the test.
func (p *Peer) Turn(t *testing.T, sid acp.SessionID, text string) *acp.PromptResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	defer cancel()
	r, err := p.Prompt(ctx, &acp.PromptRequest{SessionID: sid, Prompt: Text(text)})
	if err != nil {
		t.Fatalf("prompt %q: %v", text, err)
	}
	return r
}

// Begin sends text as a prompt that waits (a fake's "wait") and returns
// once the fake says on waiting it waits in it, so a Stop or a steer
// finds it running; wait gives the turn's answer, an error failing the
// test.
func (p *Peer) Begin(t *testing.T, waiting <-chan string, sid acp.SessionID, text string) (wait func() *acp.PromptResponse) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), turnTimeout)
	t.Cleanup(cancel)
	w, err := p.StartPrompt(ctx, &acp.PromptRequest{SessionID: sid, Prompt: Text(text)})
	if err != nil {
		t.Fatalf("prompt %q: %v", text, err)
	}
	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatalf("prompt %q: the fake never waited", text)
	}
	return func() *acp.PromptResponse {
		t.Helper()
		r, err := w(ctx)
		if err != nil {
			t.Fatalf("prompt %q: %v", text, err)
		}
		return r
	}
}

// Text is a prompt of text alone.
func Text(text string) []acp.ContentBlock {
	return []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: text}}}
}

// Client is the client's side of a bridge a test runs: it keeps what the
// bridge sends, picks a permission's first option, and answers forms as
// AnswerForms says (unanswered until then, as a client that shows none).
type Client struct {
	acp.UnimplementedClient
	mu      sync.Mutex
	updates []acp.SessionNotification
	asked   []acp.RequestPermissionRequest
	forms   []acp.CreateElicitationRequest
	answer  func(*acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error)
}

// SessionUpdate keeps n.
func (c *Client) SessionUpdate(_ context.Context, n *acp.SessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updates = append(c.updates, *n)
	return nil
}

// RequestPermission keeps r and picks its first option.
func (c *Client) RequestPermission(_ context.Context, r *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	c.mu.Lock()
	c.asked = append(c.asked, *r)
	c.mu.Unlock()
	return &acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Selected: &acp.SelectedPermissionOutcome{OptionID: r.Options[0].OptionID}}}, nil
}

// CreateElicitation keeps r and answers it as AnswerForms said.
func (c *Client) CreateElicitation(ctx context.Context, r *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	c.mu.Lock()
	c.forms = append(c.forms, *r)
	answer := c.answer
	c.mu.Unlock()
	if answer == nil {
		return c.UnimplementedClient.CreateElicitation(ctx, r)
	}
	return answer(r)
}

// AnswerForms has answer answer each form from now on.
func (c *Client) AnswerForms(answer func(*acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.answer = answer
}

// Updates are the updates the bridge sent so far, in order.
func (c *Client) Updates() []acp.SessionNotification {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.updates)
}

// Asked are the permissions the bridge asked for so far.
func (c *Client) Asked() []acp.RequestPermissionRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.asked)
}

// Forms are the forms the bridge asked to fill so far.
func (c *Client) Forms() []acp.CreateElicitationRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.forms)
}

// Texts are the session's message and thought chunks so far, joined per
// message, as kind:id:text (kind user, agent or thought).
func (c *Client) Texts(sid acp.SessionID) []string {
	var out []string
	last := ""
	for _, n := range c.Updates() {
		var ch *acp.ContentChunk
		kind := ""
		switch u := n.Update; {
		case n.SessionID != sid:
		case u.UserMessageChunk != nil:
			ch, kind = u.UserMessageChunk, "user"
		case u.AgentMessageChunk != nil:
			ch, kind = u.AgentMessageChunk, "agent"
		case u.AgentThoughtChunk != nil:
			ch, kind = u.AgentThoughtChunk, "thought"
		}
		if ch == nil {
			continue
		}
		key := kind + ":" + string(ch.MessageID)
		if key == last {
			out[len(out)-1] += ch.Content.Text.Text
		} else {
			out = append(out, key+":"+ch.Content.Text.Text)
		}
		last = key
	}
	return out
}

// Kinds are the kinds of the session's updates so far, in order, joined
// by spaces.
func (c *Client) Kinds(sid acp.SessionID) string {
	var out []string
	for _, n := range c.Updates() {
		if n.SessionID == sid {
			out = append(out, n.Update.SessionUpdate)
		}
	}
	return strings.Join(out, " ")
}

// Find is the first of the session's updates of kind that ok accepts
// (nil: any), waiting a little for it; none fails the test.
func (c *Client) Find(t *testing.T, sid acp.SessionID, kind string, ok func(acp.SessionUpdate) bool) acp.SessionUpdate {
	t.Helper()
	var found acp.SessionUpdate
	if !testcheck.Eventually(func() bool {
		for _, n := range c.Updates() {
			if n.SessionID == sid && n.Update.SessionUpdate == kind && (ok == nil || ok(n.Update)) {
				found = n.Update
				return true
			}
		}
		return false
	}) {
		t.Fatalf("no %s", kind)
	}
	return found
}

// Answer is an AnswerForms that answers every form with resp.
func Answer(resp *acp.CreateElicitationResponse) func(*acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	return func(*acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) { return resp, nil }
}

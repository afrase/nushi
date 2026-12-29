package chats

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// inside is a fake agent in the daemon's own process: each prompt's turn
// ends with what a test puts in ends.
type inside struct {
	*proc

	tell func(model.AgentEvent)
	in   func(session string, e model.AgentEvent)
	ask  Ask
	// ends answers the turns, in order.
	ends    chan error
	refuse  chan error // when it has one, the next StartPrompt fails with it
	cancels chan error // when it has one, a Cancel ends the turn with it
	went    chan []acp.ContentBlock
	goes    chan struct{} // a Continue came
	free    chan error    // each Free's answer
	history model.HistoryTold
	lists   []model.Command // told of each session it opens, before the answer
	last    *inside         // the one opened last, for a fork or a move
	used    *acp.Usage      // of each turn
	looks   chan struct{}   // when it isn't nil, a StartPrompt says so here, and waits until it is called off
}

// busyError says another program works in the session.
type busyError struct{}

func (busyError) Error() string                { return "busy" }
func (busyError) InUse() (program, cmd string) { return "The bakery's CLI", "" }

func (a *inside) StartPrompt(ctx context.Context, req *acp.PromptRequest) (func(context.Context) (*acp.PromptResponse, error), error) {
	if a.looks != nil {
		a.looks <- struct{}{}
		select {
		case <-ctx.Done():
			return nil, unsentError{ctx.Err()}
		case <-time.After(5 * time.Second):
			return nil, errors.New("nobody called it off")
		}
	}
	select {
	case err := <-a.refuse:
		return nil, err
	default:
	}
	a.went <- req.Prompt
	return a.turn, nil
}

// unsentError says a message never got to the agent.
type unsentError struct{ error }

func (unsentError) Unsent() {}

func (a *inside) Cancel(ctx context.Context, n *acp.CancelNotification) error {
	select {
	case err := <-a.cancels:
		a.ends <- err
	default:
	}
	return a.proc.Cancel(ctx, n)
}

func (a *inside) turn(ctx context.Context) (*acp.PromptResponse, error) {
	select {
	case err := <-a.ends:
		return &acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: a.used}, err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-a.done:
		return nil, acp.ErrClosed
	}
}

func (a *inside) Continue(context.Context, acp.SessionID) (func(context.Context) (*acp.PromptResponse, error), error) {
	a.goes <- struct{}{}
	return a.turn, nil
}

func (a *inside) Free(context.Context, acp.SessionID) error { return <-a.free }

func (a *inside) NewSession(ctx context.Context, req *acp.NewSessionRequest) (*acp.NewSessionResponse, error) {
	resp, err := a.proc.NewSession(ctx, req)
	if err == nil {
		a.list(resp.SessionID)
	}
	return resp, err
}

func (a *inside) ForkSession(ctx context.Context, req *acp.ForkSessionRequest) (*acp.ForkSessionResponse, error) {
	resp, err := a.proc.ForkSession(ctx, req)
	if err == nil {
		a.list(resp.SessionID)
	}
	return resp, err
}

func (a *inside) list(id acp.SessionID) {
	if a.lists != nil {
		a.in(string(id), model.CommandsListed{Commands: a.lists})
	}
}

func (a *inside) LoadSession(_ context.Context, req *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error) {
	a.list(req.SessionID)
	a.in(string(req.SessionID), a.history)
	return &acp.LoadSessionResponse{}, nil
}

// insideChat is a chat of such an agent.
func insideChat(t *testing.T) (*Service, *inside, *chat, *follower) {
	t.Helper()
	return insideChatOf(t, func(a *inside) Agent { return a })
}

// insideChatOf is insideChat with the agent as makes it.
func insideChatOf(t *testing.T, as func(*inside) Agent) (*Service, *inside, *chat, *follower) {
	t.Helper()
	f := &follower{}
	a := &inside{ends: make(chan error, 4), refuse: make(chan error, 4), cancels: make(chan error, 1), went: make(chan []acp.ContentBlock, 4), goes: make(chan struct{}, 4), free: make(chan error)}
	open := func(tell func(string, model.AgentEvent), ask Ask, _ *slog.Logger) (Agent, error) {
		b := a
		if a.last != nil { // the first may still be read from
			b = &inside{ends: a.ends, refuse: a.refuse, cancels: a.cancels, went: a.went, goes: a.goes, free: a.free, history: a.history, lists: a.lists}
		}
		a.last = b
		b.proc = &proc{&fakeAgent{steerable: true}, make(chan struct{})}
		b.in, b.ask = tell, ask
		b.tell = func(e model.AgentEvent) { tell("s1", e) }
		return as(b), nil
	}
	svc := newService(t, []Kind{{Harness: insideHarness{}, Open: open}},
		Options{Publish: f.event, Timing: Timing{FreePoll: time.Millisecond}})
	t.Cleanup(svc.Close)
	return svc, a, startChat(t, svc, t.TempDir()), f
}

// bake sends "Bake", which starts a turn, and gives the message's id.
func (a *inside) bake(t *testing.T, svc *Service, c *chat) string {
	t.Helper()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Bake"}, SendIdle))
	id, ok := model.MessageID((<-a.went)[0].Text.Meta)
	if !ok {
		t.Fatal("the message went without its id")
	}
	return id
}

// A Stop reaches an agent that hasn't taken the message yet, as while it looks at a
// disk that doesn't answer: the message waits in the queue, or is back in the box.
func TestAStopBeforeTheMessageIsTaken(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.looks = make(chan struct{}, 1)
	for _, back := range []bool{true, false} {
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Bake"}, SendIdle))
		<-a.looks
		m, err := svc.Stop(t.Context(), c.id, back)
		testcheck.NoErr(t, err)
		if back != (m != nil && m.Text == "Bake") {
			t.Errorf("taken back: %v, it gave %v", back, m)
		}
		idle(t, c)
		c.mu.Lock()
		if waits := len(c.queue) == 1; waits == back {
			t.Errorf("taken back: %v, the queue has %v", back, c.queue)
		}
		c.mu.Unlock()
		if got := shownLines(c); strings.Contains(got, "Bake") || strings.Contains(got, "failed") {
			t.Errorf("it shows %s", got)
		}
	}
}

// shownLines is the transcript as kind letters and texts.
func shownLines(c *chat) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return lines(c.items)
}

func lines(items []model.Item) string {
	letters := map[model.ItemKind]string{model.UserMessage: "U", model.AgentMessage: "A", model.Thought: "T", model.ToolCall: "C", model.Notice: "N", model.Question: "Q"}
	var out []string
	for _, it := range items {
		out = append(out, letters[it.Kind]+" "+it.Text)
	}
	return strings.Join(out, "|")
}

func wantShown(t *testing.T, c *chat, want string) {
	t.Helper()
	testcheck.Eventually(func() bool { return shownLines(c) == want })
	if got := shownLines(c); got != want {
		t.Errorf("shown %q, want %q", got, want)
	}
}

// A message goes with the id its item has, a retry's wait shows in one mark
// that then counts, and what streamed of the failed try goes.
func TestAnAgentInTheDaemonRetries(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	id := a.bake(t, svc, c)
	if c.items[0].ID != id {
		t.Errorf("the item is %q, the message went as %q", c.items[0].ID, id)
	}
	a.tell(model.MessagePiece{Kind: model.AgentMessage, ID: "r3", Text: "Half a lo"})
	again := time.Now().Add(8 * time.Second)
	a.tell(model.RequestLost{Drop: []string{"r3"}, Why: "Overloaded", Again: again})
	wantShown(t, c, "U Bake|N Overloaded, trying again")
	if !c.items[1].Again.Equal(again) {
		t.Errorf("the mark waits until %v", c.items[1].Again)
	}
	a.tell(model.RequestAgain{Sent: true})
	wantShown(t, c, "U Bake|N Retried")
	if why := c.items[1].RetriedWhy; why != "Overloaded" {
		t.Errorf("retried because of %q", why)
	}
	a.tell(model.RequestLost{Why: "The server failed", Again: again})
	a.tell(model.RequestAgain{Sent: true})
	wantShown(t, c, "U Bake|N Retried 2 times")
	a.tell(model.RequestLost{Why: "Overloaded", Again: again})
	wantShown(t, c, "U Bake|N Overloaded, trying again")
	a.tell(model.RequestAgain{}) // stopped before it went
	wantShown(t, c, "U Bake|N Retried 2 times")
	if why := c.items[1].RetriedWhy; why != "The server failed" {
		t.Errorf("the last try that went was because of %q", why)
	}
	if !c.items[1].Again.IsZero() {
		t.Error("the mark still waits")
	}
	a.ends <- nil
	idle(t, c)
}

// A message sent while the agent waits to try again comes after the mark,
// which still ends its wait and counts on from there.
func TestAMessageDuringARetrysWait(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	a.tell(model.RequestLost{Why: "Overloaded", Again: time.Now().Add(time.Minute)})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "With seeds"}, SendQueue))
	wantShown(t, c, "U Bake|N Overloaded, trying again|U With seeds")
	a.tell(model.RequestLost{Why: "Overloaded", Again: time.Now().Add(time.Minute)})
	wantShown(t, c, "U Bake|N Overloaded, trying again|U With seeds")
	a.tell(model.RequestAgain{Sent: true})
	a.tell(model.MessagePiece{Kind: model.AgentMessage, ID: "r9", Text: "Baked"})
	a.ends <- nil
	idle(t, c)
	wantShown(t, c, "U Bake|N Retried 2 times|U With seeds|A Baked")
	if !c.items[1].Again.IsZero() {
		t.Error("the mark still waits")
	}
}

// A message that waits to go into a turn of the agent's own, and a second
// one behind it, go back to the held queue in their order when a Stop comes
// first. They go with the next message.
func TestAStopBeforeTheAgentHasTheMessage(t *testing.T) {
	svc, a, c, f := insideChat(t)
	a.tell(model.TurnStarted{Shown: true})
	id := a.bake(t, svc, c)
	a.tell(model.CallChanged{Item: model.Item{ID: "c4", Kind: model.ToolCall, Text: "Kneading", Status: "completed"}})
	a.refuseSteer, a.steerGate = true, make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "With seeds"}, SendQueue))
	wantShown(t, c, "U Bake|C Kneading|U With seeds")
	n := f.count()
	a.cancels <- unsentError{errors.New("stopped first")}
	if m, err := svc.Stop(t.Context(), c.id, false); err != nil || m != nil {
		t.Errorf("it gave back %+v, %v", m, err)
	}
	close(a.steerGate)
	wantShown(t, c, "C Kneading|N Stopped")
	eventually(t, c, func() bool { return len(c.queue) == 2 })
	if c.queue[0].ID != id || c.queue[1].Text != "With seeds" || !c.held {
		t.Errorf("the queue is %+v, held %v", c.queue, c.held)
	}
	if got := f.ends(c.id, n); !slices.Equal(got, []model.TurnEnd{model.TurnStopped}) {
		t.Errorf("it ended %v", got)
	}
}

// With nothing shown after it, a Stop gives that message back to edit, and
// doesn't say the agent has it.
func TestAStopGivesTheMessageBack(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	a.cancels <- unsentError{errors.New("stopped first")}
	if m, err := svc.Stop(t.Context(), c.id, true); err != nil || m == nil || m.Text != "Bake" {
		t.Errorf("it gave back %+v, %v", m, err)
	}
	idle(t, c)
	wantShown(t, c, "N Stopped")
	if len(c.queue) != 0 {
		t.Errorf("the queue is %+v", c.queue)
	}
}

// A turn the agent runs by itself ends as one of Nushi's does: with a
// verdict, its words and its tokens.
func TestAnAgentInTheDaemonsOwnTurn(t *testing.T) {
	svc, a, c, f := insideChat(t)
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	n := f.count()
	a.tell(model.TurnStarted{Shown: true})
	if !ownTurnOf(c) {
		t.Fatal("no turn runs")
	}
	a.tell(model.TurnEnded{Went: &model.TurnWent{End: model.TurnFailed, Failure: "the oven is off", Notice: model.NoticeTurnFailed, MendedAt: model.ToConnections(), Input: 7, Output: 3}})
	wantShown(t, c, "U Bake|N On its own|N The turn failed: the oven is off")
	if got := f.ends(c.id, n); ownTurnOf(c) || !slices.Equal(got, []model.TurnEnd{model.TurnFailed}) {
		t.Errorf("it ended %v", got)
	}
	if c.usage.Input != 7 || c.usage.Output != 3 {
		t.Errorf("used %+v", c.usage)
	}
	if o := c.items[len(c.items)-1].Options; !slices.Equal(o, model.ToConnections()) {
		t.Errorf("the notice leads to %+v", o)
	}
}

// Its own turn can begin before Nushi has seen the end of the last one.
func TestItsOwnTurnBeforeTheLastIsOver(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	a.tell(model.TurnStarted{Shown: true})
	if ownTurnOf(c) {
		t.Fatal("two turns run")
	}
	a.ends <- nil
	eventually(t, c, func() bool { return c.ownTurn && c.op == opNone })
	a.tell(model.TurnEnded{Went: &model.TurnWent{End: model.TurnDone}})
	if ownTurnOf(c) {
		t.Error("its own turn runs on")
	}
}

// A message sent while a turn runs goes into it at once.
func TestAMessageSteersAtOnce(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "With seeds"}, SendQueue))
	wantShown(t, c, "U Bake|U With seeds")
	eventually(t, c, func() bool { return !c.steering })
	id, _ := model.MessageID(a.steerBlocks[0].Text.Meta)
	if !c.items[1].Steered || c.items[1].ID != id {
		t.Errorf("steered %+v as %q", c.items[1], id)
	}
	a.ends <- nil
	idle(t, c)
}

// While another program works in the session the message waits in the queue,
// with one notice, and goes once that one is done.
func TestAMessageWaitsForAnotherProgram(t *testing.T) {
	svc, a, c, f := insideChat(t)
	a.refuse <- busyError{}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Bake"}, SendIdle))
	a.free <- busyError{}
	waits := "N The bakery's CLI is working in this chat. Your message goes once it is done."
	wantShown(t, c, waits)
	eventually(t, c, func() bool { return len(c.queue) == 1 && c.queue[0].Text == "Bake" })
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "And clean up"}, SendQueue))
	eventually(t, c, func() bool { return len(c.queue) == 2 })
	if slices.Contains(f.ends(c.id, 0), model.TurnFailed) {
		t.Error("a turn failed")
	}
	a.free <- nil
	<-a.went
	wantShown(t, c, waits+"|U Bake|U And clean up")
	a.ends <- nil
	idle(t, c)
}

// Continue goes on after a failed turn with no new message; a message the
// agent never took goes again instead.
func TestContinue(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	id := a.bake(t, svc, c)
	a.ends <- errors.New("the oven is off")
	idle(t, c)
	wantShown(t, c, "U Bake|N The turn failed: the oven is off")
	testcheck.NoErr(t, svc.Continue(t.Context(), c.id))
	<-a.goes
	a.tell(model.MessagePiece{Kind: model.AgentMessage, ID: "r9", Text: "Baked."})
	a.ends <- nil
	idle(t, c)
	wantShown(t, c, "U Bake|N The turn failed: the oven is off|A Baked.")

	a.refuse <- errors.New("the disk is full")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "More"}, SendIdle))
	idle(t, c)
	eventually(t, c, func() bool { return c.unsent != "" })
	more := c.unsent
	testcheck.NoErr(t, svc.Continue(t.Context(), c.id))
	blocks := <-a.went
	if got, _ := model.MessageID(blocks[0].Text.Meta); got != more || got == id || blocks[0].Text.Text != "More" {
		t.Errorf("%q went as %q, want %q", blocks[0].Text.Text, got, more)
	}
	a.ends <- nil
	idle(t, c)
}

// A Continue has no message of its own: one steered into it stays when a Stop
// ends it before the agent began.
func TestAStoppedContinueKeepsASteeredMessage(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	a.ends <- errors.New("the oven is off")
	idle(t, c)
	testcheck.NoErr(t, svc.Continue(t.Context(), c.id))
	<-a.goes
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "With seeds"}, SendQueue))
	eventually(t, c, func() bool { return len(c.items) == 3 && !c.steering })
	a.cancels <- unsentError{errors.New("stopped first")}
	_, err := svc.Stop(t.Context(), c.id, false)
	testcheck.NoErr(t, err)
	idle(t, c)
	wantShown(t, c, "U Bake|N The turn failed: the oven is off|U With seeds|N Stopped")
	if len(c.queue) != 0 || c.unsent != "" {
		t.Errorf("the queue is %+v, unsent %q", c.queue, c.unsent)
	}
}

// An in-process agent sleeps by closing its session. It must release both
// the transcript and the agent itself before anyone wakes the chat.
func TestAnAgentInTheDaemonSleeps(t *testing.T) {
	copies := newCopies(t)
	svc, a, c, _ := insideChat(t)
	c.mu.Lock()
	c.copies = copies
	c.mu.Unlock()
	id := a.bake(t, svc, c)
	svc.doze(c, 0) // never during a turn
	a.tell(model.MessagePiece{Kind: model.AgentMessage, ID: "r1", Text: "Baked."})
	a.ends <- nil
	idle(t, c)
	wantShown(t, c, "U Bake|A Baked.")
	c.mu.Lock()
	a.history.Items = slices.Clone(c.items)
	c.mu.Unlock()

	svc.doze(c, 0)
	eventually(t, c, func() bool { return c.asleep && c.inCopy && c.items == nil && c.retiring == nil })
	if !a.ended() {
		t.Fatal("the session stayed open")
	}
	got, err := svc.Get(c.id)
	testcheck.NoErr(t, err)
	if !got.Status.Asleep || got.Status.CanSleep || lines(got.Items) != "U Bake|A Baked." || got.Items[0].ID != id {
		t.Fatalf("after reading the copy: %v, %q", got.Status, lines(got.Items))
	}
	testcheck.NoErr(t, svc.Wake(c.id))
	idle(t, c)
	wantShown(t, c, "U Bake|A Baked.")
	testcheck.NoErr(t, svc.Sleep(c.id))
	eventually(t, c, func() bool { return c.asleep && c.inCopy && c.items == nil && c.retiring == nil })
}

// The history decides what was said and in which order; what only the chat
// knows stays where it was.
func TestTheHistoryDecides(t *testing.T) {
	user := func(id, text string) model.Item { return model.Item{ID: id, Kind: model.UserMessage, Text: text} }
	agent := func(id, text string) model.Item { return model.Item{ID: id, Kind: model.AgentMessage, Text: text} }
	notice := func(id, status, text string) model.Item {
		return model.Item{ID: id, Kind: model.Notice, Status: status, Text: text}
	}
	failed := func(id string) model.Item { return notice(id, model.NoticeTurnFailed, "The turn failed: no flour") }
	rewound := func(id string) model.Item { return notice(id, model.NoticeRewound, "Rewound") }
	call := func(id, text string) model.Item { return model.Item{ID: id, Kind: model.ToolCall, Text: text} }
	question := func(id, text string) model.Item {
		return model.Item{ID: id, Kind: model.Question, Status: "answered", Text: text}
	}
	for _, c := range []struct {
		name       string
		have, told []model.Item
		gone       []string
		sending    string
		earlier    bool
		want       string
	}{
		{name: "what the chat missed comes in",
			have: []model.Item{user("m1", "Bake"), agent("r2", "I ba")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "I bake."), user("m2", "More"), agent("r5", "More.")},
			want: "U Bake|A I bake.|U More|A More."},
		{name: "the same words twice are two messages",
			have: []model.Item{user("m1", "Go on"), user("m2", "Go on")},
			told: []model.Item{user("m1", "Go on"), agent("r2", "Yes."), user("m2", "Go on"), agent("r5", "Yes.")},
			want: "U Go on|A Yes.|U Go on|A Yes."},
		{name: "a notice stays after what it followed, and says the end",
			have: []model.Item{user("m1", "Bake"), failed("n1")},
			told: []model.Item{user("m1", "Bake"), notice("e4", model.NoticeTurnFailed, "The turn was interrupted")},
			want: "U Bake|N The turn failed: no flour"},
		{name: "an end that the history told before stays",
			have: []model.Item{user("m1", "Bake"), notice("e4", model.NoticeTurnFailed, "The turn was interrupted")},
			told: []model.Item{user("m1", "Bake"), notice("e4", model.NoticeTurnFailed, "The turn was interrupted")},
			want: "U Bake|N The turn was interrupted"},
		{name: "an end the chat didn't see is told",
			have: []model.Item{user("m1", "Bake")},
			told: []model.Item{user("m1", "Bake"), notice("e4", model.NoticeCancelled, "")},
			want: "U Bake|N Stopped"},
		{name: "a message that never went stays",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m2", "More"), failed("n1")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes.")},
			want: "U Bake|A Yes.|U More|N The turn failed: no flour"},
		{name: "so does one with the agent's own work after it",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m2", "More"), agent("r5", "It rises.")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), agent("r5", "It rises.")},
			want: "U Bake|A Yes.|U More|A It rises."},
		{name: "an end of a turn before says nothing of a later one",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Half"), notice("n1", model.NoticeCancelled, "Stopped")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Half"), user("i5", "From the CLI"), agent("r7", "I start"), notice("e9", model.NoticeTurnFailed, "The turn was interrupted")},
			want: "U Bake|A Half|N Stopped|U From the CLI|A I start|N The turn was interrupted"},
		{name: "an end is told once when the history has a message later than the chat",
			have: []model.Item{user("m1", "Bake"), user("m2", "With seeds"), agent("r2", "Yes."), notice("n1", model.NoticeCancelled, "Stopped")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m2", "With seeds"), notice("e9", model.NoticeCancelled, "")},
			want: "U Bake|A Yes.|U With seeds|N Stopped"},
		{name: "the message that is being sent goes last",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m2", "More")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("i5", "From the CLI"), agent("r7", "Hello.")}, sending: "m2",
			want: "U Bake|A Yes.|U From the CLI|A Hello.|U More"},
		{name: "what the history no longer has goes",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m2", "Burn it"), agent("r5", "No.")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes.")}, gone: []string{"m2", "r5"},
			want: "U Bake|A Yes."},
		{name: "a message whose turn died with the agent's own stays",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m2", "More"), agent("r5", "It ri")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes.")},
			want: "U Bake|A Yes.|U More"},
		{name: "back to before a message, how the turn before it ended stays",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), failed("n1"), user("m2", "More"), agent("r5", "No."), notice("n2", model.NoticeCancelled, "Stopped"), user("m3", "Never sent")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), rewound("w9")}, gone: []string{"m2", "r5"},
			want: "U Bake|A Yes.|N The turn failed: no flour|N Rewound"},
		{name: "back to after a step, how its turn ended goes",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), failed("n1")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), rewound("w9")},
			want: "U Bake|A Yes.|N Rewound"},
		{name: "what came after a rewind stays after it",
			have: []model.Item{user("m1", "Bake"), rewound("w3"), notice("n1", model.NoticeCommand, "Named")},
			told: []model.Item{user("m1", "Bake"), rewound("w3")}, gone: []string{"r2"},
			want: "U Bake|N Rewound|N Named"},
		{name: "a command that ran on in the chat this one is forked from cuts nothing",
			have: []model.Item{user("m1", "Bake"), rewound("w3"), call("c2", "Prove"), user("m4", "Shape"), notice("n1", model.NoticeCancelled, "Stopped"), user("m5", "Never sent")},
			told: []model.Item{user("m1", "Bake"), rewound("w3"), user("m4", "Shape")}, gone: []string{"c2"},
			want: "U Bake|N Rewound|U Shape|N Stopped|U Never sent"},
		{name: "a command that runs on is where the cut part begins",
			have: []model.Item{user("m1", "Bake"), call("c2", "Knead"), call("c3", "Prove"), failed("n1")},
			told: []model.Item{user("m1", "Bake"), call("c2", "Knead"), rewound("w9"), call("c3", "Prove")},
			want: "U Bake|C Knead|N Rewound|C Prove"},
		{name: "so it is after a rewind before a message",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), notice("n1", model.NoticeCancelled, "Stopped"), user("m3", "Prove"), call("c4", "Prove"), failed("n2")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), rewound("w9"), call("c4", "Prove")}, gone: []string{"m3"},
			want: "U Bake|A Yes.|N Stopped|N Rewound|C Prove"},
		{name: "one that ran on after an earlier rewind stays with what follows it",
			have: []model.Item{user("m1", "Bake"), rewound("w3"), call("c2", "Prove"), notice("n1", model.NoticeCommand, "Named"), user("m4", "Shape"), agent("r5", "Shaped.")},
			told: []model.Item{user("m1", "Bake"), rewound("w3"), call("c2", "Prove"), rewound("w9")}, gone: []string{"m4", "r5"},
			want: "U Bake|N Rewound|C Prove|N Named|N Rewound"},
		{name: "what is sent after another program's rewind stays, in its order",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m3", "Shape"), user("m4", "With seeds")},
			told: []model.Item{user("m1", "Bake"), rewound("w9")}, gone: []string{"r2"}, sending: "m3",
			want: "U Bake|N Rewound|U Shape|U With seeds"},
		{name: "also once the history has it",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m3", "Shape"), user("m4", "With seeds")},
			told: []model.Item{user("m1", "Bake"), rewound("w9"), user("m3", "Shape")}, gone: []string{"r2"}, sending: "m3",
			want: "U Bake|N Rewound|U Shape|U With seeds"},
		{name: "a step gone back to twice at once has no end of its turn left",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), failed("n1")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), rewound("w5"), user("i6", "From the CLI"), rewound("w9")},
			want: "U Bake|A Yes.|N Rewound|U From the CLI|N Rewound"},
		{name: "a question stays after the call that asked it",
			have: []model.Item{user("m1", "Bake"), call("c2", "Rye"), question("q1", "Which flour?"), agent("r3", "Rye it is.")},
			told: []model.Item{user("m1", "Bake"), call("c2", "Rye"), agent("r3", "Rye it is.")},
			want: "U Bake|C Rye|Q Which flour?|A Rye it is."},
		{name: "also when the chat goes back to after that call",
			have: []model.Item{user("m1", "Bake"), call("c2", "Rye"), question("q1", "Which flour?"), agent("r3", "Rye it is."), failed("n1")},
			told: []model.Item{user("m1", "Bake"), call("c2", "Rye"), rewound("w9")}, gone: []string{"r3"},
			want: "U Bake|C Rye|Q Which flour?|N Rewound"},
		{name: "and to after the call alone",
			have: []model.Item{user("m1", "Bake"), call("c2", "Rye"), question("q1", "Which flour?"), failed("n1")},
			told: []model.Item{user("m1", "Bake"), call("c2", "Rye"), rewound("w9")},
			want: "U Bake|C Rye|Q Which flour?|N Rewound"},
		{name: "but goes with a call that is gone",
			have: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), user("m3", "More"), call("c4", "Rye"), question("q1", "Which flour?")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes."), rewound("w9")}, gone: []string{"m3", "c4"},
			want: "U Bake|A Yes.|N Rewound"},
		{name: "an earlier session's items stay",
			have: []model.Item{user("a1", "Old"), agent("b2", "Old answer"), user("m1", "Bake")},
			told: []model.Item{user("m1", "Bake"), agent("r2", "Yes.")}, earlier: true,
			want: "U Old|A Old answer|U Bake|A Yes."},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := lines(joined(c.have, model.HistoryTold{Items: c.told, Gone: c.gone}, c.earlier, c.sending)); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// A message in both is the chat's own, with its files; one the chat lacks
// gets its images from the history.
func TestAMessageOfTheHistory(t *testing.T) {
	have := []model.Item{{ID: "m1", Kind: model.UserMessage, Text: "Look @plan.txt", Files: []string{"plan.txt"}}}
	told := []model.Item{{ID: "m1", Kind: model.UserMessage, Text: "Look"}, {ID: "m2", Kind: model.UserMessage, Text: "And this"}}
	asked := ""
	got := joined(have, model.HistoryTold{Items: told, Images: func(id string) []model.Image {
		asked += id
		return []model.Image{{MimeType: "image/png", Data: []byte("x")}}
	}}, false, "")
	if len(got) != 2 || len(got[0].Files) != 1 || len(got[1].Images) != 1 || got[1].Images[0].Hash == "" || asked != "m2" {
		t.Errorf("got %+v, images of %q", got, asked)
	}
}

// A call's images come from the history once: the chat then has them.
func TestTheImagesOfACall(t *testing.T) {
	have := []model.Item{{ID: "c1", Kind: model.ToolCall, Images: []model.Image{{MimeType: "image/png", Hash: "kept", Size: 9}}}, {ID: "c2", Kind: model.ToolCall}}
	told := []model.Item{{ID: "c1", Kind: model.ToolCall}, {ID: "c2", Kind: model.ToolCall}, {ID: "c3", Kind: model.ToolCall}}
	asked := ""
	got := joined(have, model.HistoryTold{Items: told, Images: func(id string) []model.Image {
		asked += id
		return []model.Image{{MimeType: "image/png", Data: []byte("x")}}
	}}, false, "")
	if len(got) != 3 || len(got[0].Images) != 1 || got[0].Images[0].Hash != "kept" || len(got[1].Images) != 1 || got[2].Images[0].Hash == "" || asked != "c2c3" {
		t.Errorf("got %+v, images of %q", got, asked)
	}
}

// A question that still waits when the history is told again goes on waiting.
func TestAWaitingQuestionAndTheHistory(t *testing.T) {
	have := []model.Item{{ID: "m1", Kind: model.UserMessage}, {ID: "c2", Kind: model.ToolCall}, {ID: "q1", Kind: model.Question, Status: "pending"}}
	for sending, want := range map[string]string{"m1": "pending", "": "cancelled"} {
		if got := joined(have, model.HistoryTold{Items: slices.Clone(have[:2])}, false, sending); len(got) != 3 || got[2].Status != want {
			t.Errorf("with %q under way: %+v", sending, got)
		}
	}
}

// An agent in the daemon asks the user with a question card, and has the
// answer. One that belongs to no session of the chat's is refused.
func TestAnAgentInTheDaemonAsks(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.bake(t, svc, c)
	form := func(session string) *acp.CreateElicitationRequest {
		return &acp.CreateElicitationRequest{Message: "Which flour?", Form: &acp.ElicitationFormMode{SessionID: acp.SessionID(session),
			RequestedSchema: acp.ElicitationSchema{Type: acp.ElicitationSchemaTypeObject, Properties: acp.ElicitationProperties{
				{Name: "answer", Schema: acp.ElicitationPropertySchema{String: &acp.StringPropertySchema{Enum: []string{"Rye", "Spelt"}}}}}}}}
	}
	if _, err := a.ask(t.Context(), form("another")); err == nil {
		t.Error("it asked in another session")
	}
	type answer struct {
		*acp.CreateElicitationResponse

		err error
	}
	came := make(chan answer, 1)
	go func() {
		r, err := a.ask(t.Context(), form("s1"))
		came <- answer{r, err}
	}()
	wantShown(t, c, "U Bake|Q Which flour?")
	testcheck.NoErr(t, svc.AnswerQuestion(c.id, c.items[1].ID, map[string][]string{"answer": {"Rye"}}))
	if r := <-came; r.err != nil || r.Accept == nil || *r.Accept.Content["answer"].String != "Rye" {
		t.Errorf("it got %+v, %v", r.CreateElicitationResponse, r.err)
	}
	a.ends <- nil
	idle(t, c)
}

// Reopened, the chat shows the agent's history.
func TestAnAgentInTheDaemonReopens(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	id := a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	a.history = model.HistoryTold{Items: []model.Item{{ID: id, Kind: model.UserMessage, Text: "Bake"}, {ID: "r2", Kind: model.AgentMessage, Text: "Baked."}}}
	testcheck.NoErr(t, svc.Reload(c.id))
	wantShown(t, c, "U Bake|A Baked.")
}

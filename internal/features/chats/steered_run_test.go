package chats

import (
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// busyPair is a chatPair whose chats' agents take messages into a running
// turn, "Price labels" in one of the user's.
func busyPair(t *testing.T) chatPair {
	t.Helper()
	p := newChatPair(t, Options{})
	p.a.steerable, p.ca.steer = true, true
	p.b.steerable, p.cb.steer = true, true
	p.a.gate, p.b.gate = make(chan struct{}), make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "one"}, SendIdle))
	promptOf(t, p.b, 1)
	return p
}

// tells sends "Price labels" a message from the other chat.
func (p chatPair) tells(t *testing.T, text string, notify bool) {
	t.Helper()
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(notify), text)
	testcheck.NoErr(t, err)
}

// steeredIn waits for f to have n messages steered in, and returns the last.
func steeredIn(t *testing.T, f *fakeAgent, c *chat, n int) []acp.ContentBlock {
	t.Helper()
	eventually(t, c, func() bool { _, steered := f.texts(); return len(steered) == n && !c.steering })
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.steerBlocks
}

// Another chat's message goes into the running turn between tool calls, its
// note first, as the user's own does, and one of the user's behind it too. The
// turn stays the user's: its hop and budget are what they were.
func TestAMessageFromAChatGoesIntoTheRunningTurn(t *testing.T) {
	p := busyPair(t)
	_, budget := p.svc.Chain(p.cb.id, false)
	p.tells(t, "/compact the seed list", false)
	if q := p.cb.queueCopy(); len(q) != 1 || q[0].FromChat == nil {
		t.Errorf("queue = %+v", q)
	}
	ranTool(p.cb, "t1")
	blocks := steeredIn(t, p.b, p.cb, 1)
	if len(blocks) != 2 || blocks[0].Text.Text != p.fromNoteOf() || blocks[1].Text.Text != "/compact the seed list" {
		t.Errorf("steered %+v", blocks)
	}
	if hop, b := p.svc.Chain(p.cb.id, false); hop != 0 || b != budget {
		t.Errorf("the turn's hop is %d, its budget its own %v", hop, b == budget)
	}
	p.tells(t, "The prices are in.", false)
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "mine"}, SendQueue))
	ranTool(p.cb, "t2")
	steeredIn(t, p.b, p.cb, 3)
	p.b.release()
	idle(t, p.cb)
	p.cb.mu.Lock()
	defer p.cb.mu.Unlock()
	var from []string
	for _, it := range p.cb.items {
		if it.FromChat != nil && it.Steered && it.FromChat.ID == p.ca.id {
			from = append(from, it.Text)
		}
	}
	if !slices.Equal(from, []string{"/compact the seed list", "The prices are in."}) || len(p.cb.queue) != 0 || len(p.cb.runs) != 0 {
		t.Errorf("marked %q, queue %+v, runs %v", from, p.cb.queue, p.cb.runs)
	}
}

// A chat that started others hears that each is done while its own turn still
// runs.
func TestAnEndedTurnIsToldIntoTheRunningTurn(t *testing.T) {
	p := busyPair(t)
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.ca.id, model.Message{Text: "Split the work"}, SendIdle))
	promptOf(t, p.a, 1)
	p.tells(t, "Update the seed list.", true)
	p.tells(t, "And the prices.", true)
	ranTool(p.cb, "t1")
	steeredIn(t, p.b, p.cb, 2)
	p.cb.mu.Lock()
	owes := p.cb.owesLocked(p.ca.id)
	p.cb.mu.Unlock()
	if !owes {
		t.Error("the chat doesn't know it is waited for")
	}
	p.b.release()
	eventually(t, p.ca, func() bool { return len(p.ca.queue) == 1 })
	ranTool(p.ca, "t1")
	want := `<nushi-chat-ended id="` + p.cb.id + `" title="Price labels" end="done"/>`
	if blocks := steeredIn(t, p.a, p.ca, 1); len(blocks) != 1 || blocks[0].Text.Text != want {
		t.Errorf("steered %+v", blocks)
	}
	p.a.release()
	idle(t, p.ca)
	eventually(t, p.cb, func() bool { return p.cb.telling == 0 && len(p.cb.ended) == 0 })
	p.ca.mu.Lock()
	defer p.ca.mu.Unlock()
	if labels := endedLabels(p.ca); len(labels) != 1 || len(p.ca.queue) != 0 {
		t.Errorf("two messages in one turn were told of as %+v, queue %+v", labels, p.ca.queue)
	}
}

// A message that is out as the turn ends starts the next, marked and on its
// sender's hop, when the agent didn't take it. When it did, its sender is
// told how that turn ended.
func TestAChatsMessageOutAsTheTurnEnds(t *testing.T) {
	for _, taken := range []bool{false, true} {
		p := busyPair(t)
		p.b.steerGate = make(chan struct{})
		p.b.refuseSteer = !taken
		p.tells(t, "Update the seed list.", true)
		ranTool(p.cb, "t1")
		eventually(t, p.cb, func() bool { return p.cb.steered.out != nil })
		p.b.release()
		idle(t, p.cb)
		p.cb.mu.Lock()
		if p.cb.userWaitsLocked() {
			t.Error("another chat's message counts as one of the user's")
		}
		p.cb.mu.Unlock()
		close(p.b.steerGate)
		if !taken {
			if blocks := promptOf(t, p.b, 2); len(blocks) != 2 || blocks[0].Text.Text != p.fromNoteOf() {
				t.Errorf("the next turn's prompt = %+v", blocks)
			}
			eventually(t, p.cb, func() bool { return p.cb.turnRun != nil && p.cb.chain.hop == 1 })
			p.cb.mu.Lock()
			if last := p.cb.items[len(p.cb.items)-1]; last.Steered || last.FromChat == nil {
				t.Errorf("item %+v", last)
			}
			p.cb.mu.Unlock()
			p.b.release()
		}
		eventually(t, p.ca, func() bool { return len(endedLabels(p.ca)) == 1 })
		p.a.release()
		idle(t, p.ca)
		idle(t, p.cb)
	}
}

// One that is out as the user stops the turn waits in the held queue, still
// its sender's, and one out as the chat closes is over.
func TestAChatsMessageOutAsTheTurnIsStopped(t *testing.T) {
	for _, closes := range []bool{false, true} {
		p := busyPair(t)
		p.b.steerGate = make(chan struct{})
		p.b.refuseSteer = true
		p.tells(t, "Update the seed list.", true)
		ranTool(p.cb, "t1")
		eventually(t, p.cb, func() bool { return p.cb.steered.out != nil })
		_, err := p.svc.Stop(t.Context(), p.cb.id, false)
		testcheck.NoErr(t, err)
		idle(t, p.cb)
		p.cb.mu.Lock()
		p.cb.stopping = closes
		p.cb.mu.Unlock()
		close(p.b.steerGate)
		eventually(t, p.cb, func() bool { return !p.cb.steering })
		p.cb.mu.Lock()
		kept := len(p.cb.queue) == 1 && p.cb.isRunLocked(p.cb.queue[0].ID)
		if kept == closes || len(p.cb.ended) != 0 {
			t.Errorf("closes %v: queue %+v, runs %v, ended %+v", closes, p.cb.queue, p.cb.runs, p.cb.ended)
		}
		p.cb.stopping = false
		p.cb.mu.Unlock()
	}
}

// An agent that takes a message at once gets another chat's so too. With a
// question open it doesn't: the message would end it, and it is the user's to
// answer. Words of the user's go past it, and do.
func TestAChatsMessageLeavesAQuestionOpen(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.steerable, c.steer = true, true
	a.bake(t, svc, c)
	from := func(text string) {
		t.Helper()
		_, err := svc.PromptFrom(t.Context(), c.id, model.ChatRun{From: model.FromChat{ID: "k", Title: "Garden"}, Hop: 1, Budget: &model.ChatBudget{}}, text)
		testcheck.NoErr(t, err)
	}
	from("The beds are dug.")
	eventually(t, c, func() bool { _, steered := a.texts(); return len(steered) == 1 && !c.steering })
	c.mu.Lock()
	c.questions["q"] = make(chan []model.Field, 1)
	c.mu.Unlock()
	from("The seeds are in.")
	c.mu.Lock()
	if c.steering || len(c.queue) != 1 {
		t.Errorf("steering %v, queue %+v", c.steering, c.queue)
	}
	c.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Rye"}, SendQueue))
	eventually(t, c, func() bool { _, steered := a.texts(); return len(steered) == 2 && !c.steering })
	c.mu.Lock()
	if len(c.queue) != 1 || c.queue[0].FromChat == nil {
		t.Errorf("queue %+v", c.queue)
	}
	delete(c.questions, "q")
	c.deliverLocked()
	c.mu.Unlock()
	eventually(t, c, func() bool { _, steered := a.texts(); return len(steered) == 3 && !c.steering })
	a.ends <- nil
	idle(t, c)
}

// out has a message of the other chat's out for steering, not answered yet, and
// gives its gate.
func (p chatPair) out(t *testing.T, taken bool) chan struct{} {
	t.Helper()
	p.b.steerGate, p.b.refuseSteer = make(chan struct{}), !taken
	p.tells(t, "Update the seed list.", true)
	ranTool(p.cb, "t1")
	eventually(t, p.cb, func() bool { return p.cb.steered.out != nil })
	return p.b.steerGate
}

// Send now of a chat's queued message, while another is out, sends it: the
// one out comes back behind it.
func TestSendNowWhileAChatsMessageIsOut(t *testing.T) {
	p := busyPair(t)
	gate := p.out(t, false)
	p.tells(t, "And the prices.", false)
	q := p.cb.queueCopy()
	sent := make(chan error, 1)
	go func() { sent <- p.svc.SendQueuedNow(t.Context(), p.cb.id, q[0].ID) }()
	testcheck.NoErr(t, <-sent)
	if blocks := promptOf(t, p.b, 2); len(blocks) != 2 || blocks[1].Text.Text != "And the prices." {
		t.Errorf("sent %+v", blocks)
	}
	close(gate)
	eventually(t, p.cb, func() bool { return !p.cb.steering && len(p.cb.queue) == 1 })
	p.b.release()
	if blocks := promptOf(t, p.b, 3); len(blocks) != 2 || blocks[1].Text.Text != "Update the seed list." {
		t.Errorf("then %+v", blocks)
	}
	p.b.release()
	idle(t, p.cb)
}

// After an agent stopped the turn, a message that was out and one that came
// since go on, in order.
func TestAChatsMessageOutAsAnAgentStopsTheTurn(t *testing.T) {
	p := busyPair(t)
	gate := p.out(t, false)
	testcheck.NoErr(t, p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From))
	idle(t, p.cb)
	p.tells(t, "And the prices.", false)
	close(gate)
	if blocks := promptOf(t, p.b, 2); len(blocks) != 2 || blocks[1].Text.Text != "Update the seed list." {
		t.Errorf("first %+v", blocks)
	}
	p.b.release()
	if blocks := promptOf(t, p.b, 3); len(blocks) != 2 || blocks[1].Text.Text != "And the prices." {
		t.Errorf("then %+v", blocks)
	}
	p.b.release()
	idle(t, p.cb)
}

// A sender whose message was out as another agent stopped the turn, or archived
// the chat, hears that it failed, and once, also with a second message in that
// turn.
func TestASenderHearsOfATurnAnAgentEnded(t *testing.T) {
	for _, archives := range []bool{false, true} {
		p := busyPair(t)
		p.tells(t, "Weed the beds.", true)
		ranTool(p.cb, "t0")
		steeredIn(t, p.b, p.cb, 1)
		gate := p.out(t, true)
		if archives {
			testcheck.NoErr(t, p.svc.ArchiveBy(p.cb.id, tidy(true)))
		} else {
			testcheck.NoErr(t, p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From))
			idle(t, p.cb)
		}
		close(gate)
		eventually(t, p.cb, func() bool { return !p.cb.steering && p.cb.telling == 0 && len(p.cb.ended) == 0 })
		eventually(t, p.ca, func() bool { return len(endedLabels(p.ca)) == 1 })
		p.a.release()
		idle(t, p.ca)
		p.ca.mu.Lock()
		if l := endedLabels(p.ca); len(l) != 1 || l[0].Ended != model.ChatEndedFailed || len(p.ca.queue) != 0 {
			t.Errorf("archives %v: told %+v, queue %+v", archives, l, p.ca.queue)
		}
		p.ca.mu.Unlock()
	}
}

// As that, with the message out the sender's only one.
func TestASenderHearsOfTheOneMessageThatWasOut(t *testing.T) {
	p := busyPair(t)
	gate := p.out(t, true)
	testcheck.NoErr(t, p.svc.StopBy(t.Context(), p.cb.id, tidy(false).From))
	idle(t, p.cb)
	close(gate)
	eventually(t, p.ca, func() bool { return len(endedLabels(p.ca)) == 1 })
	p.ca.mu.Lock()
	if l := endedLabels(p.ca); l[0].Ended != model.ChatEndedFailed {
		t.Errorf("told %+v", l)
	}
	p.ca.mu.Unlock()
	p.a.release()
	idle(t, p.ca)
}

// What the user's stop holds stays held through a schedule's turn, until they
// write.
func TestAHeldMessageStaysOutOfASchedulesTurn(t *testing.T) {
	p := busyPair(t)
	p.tells(t, "Update the seed list.", false)
	_, err := p.svc.Stop(t.Context(), p.cb.id, false)
	testcheck.NoErr(t, err)
	idle(t, p.cb)
	end, err := p.svc.PromptScheduled(t.Context(), p.cb.id, "Morning prep", "Look at the calendar.", due)
	testcheck.NoErr(t, err)
	promptOf(t, p.b, 2)
	ranTool(p.cb, "t1")
	p.cb.mu.Lock()
	if p.cb.steering || len(p.cb.queue) != 1 {
		t.Errorf("steering %v, queue %+v", p.cb.steering, p.cb.queue)
	}
	p.cb.mu.Unlock()
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Go on"}, SendQueue))
	ranTool(p.cb, "t2")
	steeredIn(t, p.b, p.cb, 2)
	p.b.release()
	scheduledEnd(t, end)
	idle(t, p.cb)
}

// A question that opens while another chat's message is out gets it back, so
// what the user writes instead of an answer goes at once.
func TestAQuestionCallsAChatsMessageBack(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	a.steerable, c.steer = true, true
	a.bake(t, svc, c)
	a.steerGate = make(chan struct{})
	_, err := svc.PromptFrom(t.Context(), c.id, model.ChatRun{From: model.FromChat{ID: "k", Title: "Garden"}, Hop: 1, Budget: &model.ChatBudget{}}, "The beds are dug.")
	testcheck.NoErr(t, err)
	eventually(t, c, func() bool { return c.steered.out != nil })
	c.mu.Lock()
	c.questions["q"] = make(chan []model.Field, 1)
	c.callBackLocked()
	c.mu.Unlock()
	eventually(t, c, func() bool { return !c.steering && len(c.queue) == 1 })
	close(a.steerGate)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Rye"}, SendQueue))
	eventually(t, c, func() bool {
		_, steered := a.texts()
		return slices.Equal(steered, []string{"Rye"}) && !c.steering && !c.steerFailed
	})
	c.mu.Lock()
	delete(c.questions, "q")
	c.deliverLocked()
	c.mu.Unlock()
	eventually(t, c, func() bool { _, steered := a.texts(); return len(steered) == 2 && !c.steering })
	a.ends <- nil
	idle(t, c)
}

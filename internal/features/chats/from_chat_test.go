package chats

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The chats a test of messages between chats runs: "Checkout rework" on
// agent a and "Price labels" on agent b, each with an agent of its own
// so one's gate holds only its turns.
type chatPair struct {
	svc    *Service
	a, b   *fakeAgent
	ca, cb *chat
}

// promptOf waits for f to have had n prompts, and returns the last.
func promptOf(t *testing.T, f *fakeAgent, n int) []acp.ContentBlock {
	t.Helper()
	testcheck.Wait(t, "the agent's prompt", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.prompts) >= n
	})
	return f.lastPrompt()
}

func newChatPair(t *testing.T, o Options) chatPair {
	t.Helper()
	a, b := &fakeAgent{}, &fakeAgent{}
	svc := newService(t, []Kind{
		{Harness: testHarness{Name: "a", Title: "Claude"}, Launch: a.launch},
		{Harness: testHarness{Name: "b", Title: "Codex"}, Launch: b.launch},
	}, o)
	start := func(agent, title string) *chat {
		id, err := svc.StartOn(t.Context(), agent, t.TempDir(), StartOptions{})
		testcheck.NoErr(t, err)
		c := svc.opened(id)
		c.mu.Lock()
		c.record.Title = title
		c.mu.Unlock()
		return c
	}
	return chatPair{svc: svc, a: a, b: b, ca: start("a", "Checkout rework"), cb: start("b", "Price labels")}
}

// from is a run of a message from ca, at hop 1 of a budget of its own.
func (p chatPair) from(notify bool) model.ChatRun {
	return model.ChatRun{From: model.FromChat{ID: p.ca.id, Title: "Checkout rework"}, Hop: 1, Budget: &model.ChatBudget{}, Notify: notify}
}

// fromNoteOf is the note a message from ca goes with.
func (p chatPair) fromNoteOf() string {
	return `<nushi-from-chat id="` + p.ca.id + `" title="Checkout rework"/>`
}

// endedLabels are c's ended turns' labels, as its items have them.
func endedLabels(c *chat) []model.FromChat {
	var out []model.FromChat
	for _, it := range c.items {
		if it.FromChat != nil && it.FromChat.Ended != "" {
			out = append(out, *it.FromChat)
		}
	}
	return out
}

func TestAMessageFromAChatIsATurnOfItsOwn(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	updated := p.cb.record.Updated
	sent, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "/compact the seed list")
	testcheck.NoErr(t, err)
	if !sent {
		t.Error("an idle chat queued it")
	}
	blocks := promptOf(t, p.b, 1)
	if len(blocks) != 2 || blocks[0].Text.Text != p.fromNoteOf() || blocks[1].Text.Text != "/compact the seed list" {
		t.Errorf("prompt = %+v", blocks)
	}
	p.cb.mu.Lock()
	it := p.cb.items[0]
	if it.Kind != model.UserMessage || it.FromChat == nil || it.FromChat.ID != p.ca.id || it.FromChat.Title != "Checkout rework" ||
		it.FromChat.Ended != "" || it.Text != "/compact the seed list" {
		t.Errorf("item = %+v", it)
	}
	if !p.cb.record.Updated.Equal(updated) {
		t.Error("the send alone updated the chat")
	}
	if p.cb.chain.hop != 1 {
		t.Errorf("the turn's hop is %d", p.cb.chain.hop)
	}
	p.cb.mu.Unlock()
	p.b.release()
	idle(t, p.cb)
	p.b.mu.Lock()
	defer p.b.mu.Unlock()
	if len(p.b.set) != 0 {
		t.Errorf("a mode was set: %v", p.b.set)
	}
}

func (c *chat) queueCopy() []model.Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.queue)
}

// A chat the user stopped takes no message from another chat until the user
// writes there. One whose turn failed takes it (chat_goes_on_test.go).
func TestAMessageFromAChatIsRefusedIntoAStoppedChat(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "one"}, SendIdle))
	if _, err := p.svc.Stop(t.Context(), p.cb.id, false); err != nil {
		t.Fatal(err)
	}
	idle(t, p.cb)
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Update the seed list."); !errors.Is(err, ErrChatStopped) {
		t.Fatalf("into a stopped chat: %v", err)
	}
	p.b.gate = nil
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "go on"}, SendIdle))
	idle(t, p.cb)
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Update the seed list."); err != nil {
		t.Fatalf("after the user wrote: %v", err)
	}
	idle(t, p.cb)
}

// A message that comes after the user's Stop, while the stopped turn
// winds down, is refused as one after it would be: it never waits in the
// queue the turn's end holds.
func TestAMessageFromAChatIsRefusedWhileAStopWindsDown(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	p.b.ignoreCancel = true // the turn winds down only when released
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "one"}, SendIdle))
	if _, err := p.svc.Stop(t.Context(), p.cb.id, false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list."); !errors.Is(err, ErrChatStopped) {
		t.Errorf("while the stop winds down: %v", err)
	}
	if q := p.cb.queueCopy(); len(q) != 0 {
		t.Errorf("queue = %+v", q)
	}
	p.b.release()
	idle(t, p.cb)
}

// The setting's brake is read again under the chat's lock: a message
// that got past PromptFrom's first look as the switch went off is
// refused there, not queued after the switch's drop.
func TestTheSettingIsReadUnderTheChatsLock(t *testing.T) {
	var off atomic.Bool
	p := newChatPair(t, Options{ChatMessages: func() bool { return !off.Load() }})
	off.Store(true)
	run := p.from(false)
	p.cb.mu.Lock()
	defer p.cb.mu.Unlock()
	if err := p.cb.refusesRunLocked(&promptRun{from: &run}, SendQueue); !errors.Is(err, ErrChatMessagesOff) {
		t.Errorf("a chat's message: %v", err)
	}
	if err := p.cb.refusesRunLocked(&promptRun{from: &run}, SendNow); err != nil {
		t.Errorf("the user's Send now: %v", err)
	}
	if err := p.cb.refusesRunLocked(nil, SendQueue); err != nil {
		t.Errorf("the user's own: %v", err)
	}
}

// When the user writes into a turn another chat's message started (the
// agent takes it into the running turn), the turn is the user's round:
// hop 0 on a budget of its own.
func TestTheUsersWordsInATurnStartTheCountAgain(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.steerable, p.cb.steer = true, true
	p.b.gate = make(chan struct{})
	run := p.from(false)
	run.Hop = 9
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, run, "Update the seed list.")
	testcheck.NoErr(t, err)
	promptOf(t, p.b, 1)
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Skip the tomatoes."}, SendQueue))
	ranTool(p.cb, "t1")
	testcheck.Wait(t, "the user's words steered in", func() bool {
		_, steered := p.b.texts()
		return len(steered) == 1
	})
	if hop, b := p.svc.Chain(p.cb.id, false); hop != 0 || b == run.Budget {
		t.Errorf("after the user wrote into the turn: hop %d, the sender's budget %v", hop, b == run.Budget)
	}
	p.b.release()
	idle(t, p.cb)
}

// An ended turn on its way to the chat that asked holds the restart:
// once Rest found every chat quiet, the tell would be refused and lost.
func TestATellOnItsWayHoldsTheRestart(t *testing.T) {
	p := newChatPair(t, Options{})
	p.cb.mu.Lock()
	p.cb.telling = 1
	p.cb.mu.Unlock()
	if ok, holding := p.svc.Rest(); ok || holding != p.cb.id {
		t.Fatalf("Rest = %v, %q", ok, holding)
	}
	if holds := p.svc.Holding(); len(holds) != 1 || holds[0].Why != "telling another chat" {
		t.Errorf("holds %+v", holds)
	}
	p.cb.mu.Lock()
	p.cb.telling = 0
	p.cb.mu.Unlock()
	if ok, holding := p.svc.Rest(); !ok {
		t.Errorf("Rest once told: %q", holding)
	}
	p.svc.Unrest()
}

// A failed turn another chat's message started, with the user's message
// queued behind it, is told once the user takes that message out of the
// held queue: the chat has settled then.
func TestNotifyOnceTheHeldQueueIsEmptied(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	promptOf(t, p.b, 1)
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "mine"}, SendQueue))
	p.b.mu.Lock()
	p.b.turnErr = errors.New("the model is overloaded")
	p.b.mu.Unlock()
	p.b.release()
	idle(t, p.cb)
	q := p.cb.queueCopy()
	p.cb.mu.Lock()
	ended := len(p.cb.ended)
	p.cb.mu.Unlock()
	if len(q) != 1 || ended != 1 {
		t.Fatalf("queue %+v, %d ended turns", q, ended)
	}
	_, err = p.svc.Unqueue(p.cb.id, q[0].ID)
	testcheck.NoErr(t, err)
	eventually(t, p.ca, func() bool { return len(endedLabels(p.ca)) == 1 })
	eventually(t, p.cb, func() bool { return p.cb.telling == 0 })
	idle(t, p.ca)
}

// An agent that titles a session by its first message (Codex) gets no
// title of Nushi's notes: another chat's note before the message is
// taken off, and a label of notes alone gives none.
func TestAnAgentsTitleLeavesTheNotesOut(t *testing.T) {
	p := newChatPair(t, Options{})
	title := func(v string) string {
		send(p.cb, acp.SessionUpdate{SessionUpdate: "session_info_update",
			SessionInfoUpdate: &acp.SessionInfoUpdate{Title: acp.Nullable[string]{Value: new(v), Present: true}}})
		p.cb.mu.Lock()
		defer p.cb.mu.Unlock()
		return p.cb.record.Title
	}
	if got := title(p.fromNoteOf() + " Sketch where the basil goes."); got != "Sketch where the basil goes." {
		t.Errorf("title %q", got)
	}
	if got := title(`<nushi-chat-ended id="k" title="Seeds" end="done"/>`); got != "Sketch where the basil goes." {
		t.Errorf("a label alone retitled it: %q", got)
	}
}

// Send now of another chat's queued message keeps its mark and its note:
// it goes as that chat's, not the user's.
func TestSendNowKeepsAChatsMark(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "one"}, SendIdle))
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	q := p.cb.queueCopy()
	if len(q) != 1 {
		t.Fatalf("queue = %+v", q)
	}
	done := make(chan error, 1)
	go func() { done <- p.svc.SendQueuedNow(t.Context(), p.cb.id, q[0].ID) }()
	testcheck.NoErr(t, <-done)
	if blocks := promptOf(t, p.b, 2); len(blocks) != 2 || blocks[0].Text.Text != p.fromNoteOf() || blocks[1].Text.Text != "Update the seed list." {
		t.Errorf("prompt = %+v", blocks)
	}
	p.cb.mu.Lock()
	last := p.cb.items[len(p.cb.items)-1]
	notify := p.cb.turnRun.from.Notify
	p.cb.mu.Unlock()
	if last.FromChat == nil || last.FromChat.ID != p.ca.id || !notify {
		t.Errorf("item %+v, notify %v", last, notify)
	}
	p.b.release()
	idle(t, p.cb)
}

// A replayed message keeps its chat, from its note, with blanks before
// it or after; an ended turn's label keeps how it ended, with no text.
func TestTheMarkSurvivesReplay(t *testing.T) {
	c := &chat{}
	for _, tc := range []struct {
		text, want string
		from       model.FromChat
	}{
		{"<nushi-from-chat id=\"k3Xq\" title=\"Checkout &quot;rework&quot;\"/>\n\nRun the tests.", "Run the tests.", model.FromChat{ID: "k3Xq", Title: `Checkout "rework"`}},
		{"\n\n<nushi-from-chat id=\"k3Xq\" title=\"Checkout rework\"/>\n\n\nRun the tests.", "Run the tests.", model.FromChat{ID: "k3Xq", Title: "Checkout rework"}},
		{"<nushi-branch-renamed from=\"a\" to=\"b\"/><nushi-from-chat id=\"k3Xq\" title=\"Checkout rework\"/>Run the tests.", "Run the tests.", model.FromChat{ID: "k3Xq", Title: "Checkout rework"}},
		{"<nushi-chat-ended id=\"p1\" title=\"Price labels\" end=\"failed\"/>", "", model.FromChat{ID: "p1", Title: "Price labels", Ended: "failed"}},
	} {
		it := model.Item{Kind: model.UserMessage, Text: tc.text}
		c.unnotedLocked(&it)
		if it.Text != tc.want || it.FromChat == nil || *it.FromChat != tc.from {
			t.Errorf("%q: %q, %+v", tc.text, it.Text, it.FromChat)
		}
	}
	plain := model.Item{Kind: model.UserMessage, Text: "Run the tests. <nushi-from-chat id=\"k\" title=\"t\"/>"}
	c.unnotedLocked(&plain)
	if plain.FromChat != nil {
		t.Errorf("a tag inside the text marked it: %+v", plain.FromChat)
	}
}

// A Stop never takes another chat's message back into the user's box.
func TestAStopLeavesAChatsMessage(t *testing.T) {
	items := []model.Item{{Kind: model.UserMessage, Text: "Run the tests.", FromChat: &model.FromChat{ID: "k3Xq"}}}
	if i := lastUnanswered(items); i != -1 {
		t.Errorf("lastUnanswered = %d", i)
	}
}

// A sender that asked is told once, as a turn of its own with the note
// alone, when the chat's turn is done, and when it failed.
func TestNotifyOnceWhenTheTurnEnds(t *testing.T) {
	for _, end := range []string{model.ChatEndedDone, model.ChatEndedFailed} {
		t.Run(end, func(t *testing.T) {
			p := newChatPair(t, Options{})
			if end == model.ChatEndedFailed {
				p.b.turnErr = errors.New("the model is overloaded")
			}
			run := p.from(true)
			run.Hop = 4
			_, err := p.svc.PromptFrom(t.Context(), p.cb.id, run, "Update the seed list.")
			testcheck.NoErr(t, err)
			want := `<nushi-chat-ended id="` + p.cb.id + `" title="Price labels" end="` + end + `"/>`
			blocks := promptOf(t, p.a, 1)
			idle(t, p.ca)
			if len(blocks) != 1 || blocks[0].Text.Text != want {
				t.Errorf("prompt = %+v", blocks)
			}
			p.ca.mu.Lock()
			defer p.ca.mu.Unlock()
			labels := endedLabels(p.ca)
			if len(labels) != 1 || labels[0] != (model.FromChat{ID: p.cb.id, Title: "Price labels", Ended: end}) {
				t.Errorf("labels = %+v", labels)
			}
			if p.ca.chain.hop != 3 || p.ca.chain.budget != run.Budget {
				t.Errorf("the ended turn's chain: %+v", p.ca.chain)
			}
			if it := p.ca.items[0]; it.Text != "" {
				t.Errorf("the label has text %q", it.Text)
			}
		})
	}
}

// A reopen that fails before another chat's message ran tells its sender
// it failed.
func TestNotifyAFailedReopen(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "one"}, SendIdle))
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	p.cb.mu.Lock()
	p.cb.dropRunsLocked("Couldn't reopen the chat: no network", true)
	p.cb.mu.Unlock()
	p.b.release()
	eventually(t, p.ca, func() bool { return len(endedLabels(p.ca)) == 1 })
	p.ca.mu.Lock()
	defer p.ca.mu.Unlock()
	if l := endedLabels(p.ca)[0]; l.Ended != model.ChatEndedFailed {
		t.Errorf("label = %+v", l)
	}
}

// A Stop, or the message taken out of the queue, tells the sender
// nothing: the user ended it there.
func TestNoNotifyOnStopOrUnqueue(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	_, err = p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "And the prices.")
	testcheck.NoErr(t, err)
	q := p.cb.queueCopy()
	if len(q) != 1 {
		t.Fatalf("queue = %+v", q)
	}
	if _, err := p.svc.Unqueue(p.cb.id, q[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.Stop(t.Context(), p.cb.id, false); err != nil {
		t.Fatal(err)
	}
	idle(t, p.cb)
	p.cb.mu.Lock()
	defer p.cb.mu.Unlock()
	if len(p.cb.ended) != 0 || p.cb.turnRun != nil || len(p.cb.runs) != 0 {
		t.Errorf("ended %+v, run %+v, runs %v", p.cb.ended, p.cb.turnRun, p.cb.runs)
	}
}

// The sender is told only once the chat has settled: a subagent still
// running in the background, whose end starts the agent's own turn,
// keeps it waiting.
func TestNotifyWaitsForTheBackground(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	eventually(t, p.cb, func() bool { return p.cb.turnRun != nil })
	p.cb.mu.Lock()
	p.cb.addLocked(model.Item{Kind: model.ToolCall, Title: "Sort the seeds", Subagent: &model.Subagent{State: model.RunRunning}})
	p.cb.mu.Unlock()
	p.b.release()
	idle(t, p.cb)
	p.cb.mu.Lock()
	if len(p.cb.ended) != 1 {
		t.Errorf("ended %+v", p.cb.ended)
	}
	i := slices.IndexFunc(p.cb.items, func(it model.Item) bool { return it.Subagent != nil })
	p.cb.items[i].Subagent = &model.Subagent{State: model.RunDone}
	p.cb.statusChangedLocked()
	p.cb.mu.Unlock()
	eventually(t, p.ca, func() bool { return len(endedLabels(p.ca)) == 1 })
}

// A background subagent whose end the agent never answers keeps the sender
// waiting for the answer's quiet, and no longer.
func TestNotifyOnceNoAnswerCame(t *testing.T) {
	q := &quiets{}
	p := newChatPair(t, Options{Timing: Timing{AnswerAfter: q.after}})
	p.b.gate = make(chan struct{})
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	eventually(t, p.cb, func() bool { return p.cb.turnRun != nil })
	p.cb.mu.Lock()
	p.cb.addLocked(model.Item{ID: "sort", Kind: model.ToolCall, Title: "Sort the seeds", Subagent: &model.Subagent{State: model.RunRunning}})
	p.cb.mu.Unlock()
	p.b.release()
	idle(t, p.cb)
	p.cb.mu.Lock()
	p.cb.itemLocked("sort").Subagent = &model.Subagent{State: model.RunDone}
	p.cb.taskEndedLocked("sort", model.RunDone)
	p.cb.statusChangedLocked()
	if len(p.cb.ended) != 1 {
		t.Errorf("before the quiet passed: ended %+v", p.cb.ended)
	}
	p.cb.mu.Unlock()
	if n := q.pass(); n != 1 {
		t.Fatalf("%d waits for an answer passed, want 1", n)
	}
	eventually(t, p.ca, func() bool { return len(endedLabels(p.ca)) == 1 })
}

// The setting off drops every queued message from a chat, and every
// ended turn not yet told; the user's stay. With it off, none is taken.
func TestChatMessagesOffDropsThem(t *testing.T) {
	var off atomic.Bool
	p := newChatPair(t, Options{ChatMessages: func() bool { return !off.Load() }})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "one"}, SendIdle))
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "mine"}, SendQueue))
	p.cb.mu.Lock()
	p.cb.ended = append(p.cb.ended, &endedTurn{to: p.ca.id, end: model.ChatEndedDone})
	p.cb.mu.Unlock()
	off.Store(true)
	p.svc.DropChatMessages()
	if q := p.cb.queueCopy(); len(q) != 1 || q[0].Text != "mine" {
		t.Errorf("queue = %+v", q)
	}
	p.cb.mu.Lock()
	if len(p.cb.ended) != 0 || len(p.cb.runs) != 0 {
		t.Errorf("ended %+v, runs %v", p.cb.ended, p.cb.runs)
	}
	p.cb.mu.Unlock()
	if _, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(false), "Update the seed list."); !errors.Is(err, ErrChatMessagesOff) {
		t.Errorf("with the setting off: %v", err)
	}
	p.b.release()
	eventually(t, p.cb, func() bool { return len(p.cb.queue) == 0 && !p.cb.started.IsZero() }) // the user's next
	p.b.release()
	idle(t, p.cb)
}

// A message from a chat queued behind a stopped turn holds the
// restart, as any queued message does, until it is dropped; once the
// daemon rests, none is taken.
func TestAQueuedChatMessageHoldsTheRestart(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "one"}, SendIdle))
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	if _, err := p.svc.Stop(t.Context(), p.cb.id, false); err != nil {
		t.Fatal(err)
	}
	idle(t, p.cb)
	if q := p.cb.queueCopy(); len(q) != 1 {
		t.Fatalf("a stopped chat's queue lost it: %+v", q)
	}
	if ok, holding := p.svc.Rest(); ok || holding != p.cb.id {
		t.Fatalf("Rest = %v, %q", ok, holding)
	}
	p.svc.DropChatMessages()
	if ok, holding := p.svc.Rest(); !ok {
		t.Fatalf("Rest after the drop: %q", holding)
	}
	if _, err := p.svc.PromptFrom(t.Context(), p.ca.id, p.from(false), "Update the seed list."); !errors.Is(err, ErrRestarting) {
		t.Errorf("while resting: %v", err)
	}
	p.svc.Unrest()
}

// A turn of the chat's own is hop 0 with a budget of its own; one a
// chat's message started is on that message's chain; a side chat isn't
// one a message can reach.
func TestChainsAndSideChats(t *testing.T) {
	p := newChatPair(t, Options{})
	if hop, b := p.svc.Chain(p.cb.id, false); hop != 0 || b == nil {
		t.Errorf("before any turn: %d, %v", hop, b)
	}
	run := p.from(false)
	run.Hop = 7
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, run, "Update the seed list.")
	testcheck.NoErr(t, err)
	idle(t, p.cb)
	if hop, b := p.svc.Chain(p.cb.id, false); hop != 7 || b != run.Budget {
		t.Errorf("after a chat's message: %d, %p want %p", hop, b, run.Budget)
	}
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "mine"}, SendIdle))
	idle(t, p.cb)
	if hop, b := p.svc.Chain(p.cb.id, false); hop != 0 || b == run.Budget {
		t.Errorf("after the user's: %d", hop)
	}
	side, err := p.svc.Fork(t.Context(), p.ca.id)
	testcheck.NoErr(t, err)
	if _, err := p.svc.PromptFrom(t.Context(), side, p.from(false), "Update the seed list."); !errors.Is(err, ErrNoSuchChat) {
		t.Errorf("into a side chat: %v", err)
	}
	if hop, b := p.svc.Chain(p.ca.id, true); hop != 0 || b == nil {
		t.Errorf("a side chat's: %d, %v", hop, b)
	}
}

// A chat another chat's agent started remembers it.
func TestStartFromRemembersTheChat(t *testing.T) {
	p := newChatPair(t, Options{})
	made, err := p.svc.StartFrom(t.Context(), model.ChatStart{Agent: "b", Folder: t.TempDir(), StartedBy: p.ca.id})
	testcheck.NoErr(t, err)
	c := p.svc.opened(made.ID)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.record.StartedBy != p.ca.id || c.record.Agent != "b" {
		t.Errorf("record = %+v", c.record)
	}
}

// In a new worktree it is made of the folder. Taken back as its first message
// was refused, it leaves neither chat nor worktree, but one that holds
// something by then stays.
func TestStartFromInAWorktree(t *testing.T) {
	for _, held := range []bool{false, true} {
		p := newChatPair(t, Options{})
		wts := &addingWorktrees{dir: t.TempDir()}
		p.svc.worktrees = wts
		made, err := p.svc.StartFrom(t.Context(), model.ChatStart{Agent: "b", Folder: t.TempDir(), StartedBy: p.ca.id, Worktree: true})
		testcheck.NoErr(t, err)
		rec, err := p.svc.Session(made.ID)
		testcheck.NoErr(t, err)
		if rec.Worktree == nil || rec.Folder != rec.Worktree.Path || !strings.HasPrefix(rec.Folder, wts.dir) {
			t.Fatalf("record = %+v", rec)
		}
		if held {
			p.svc.worktrees = stateWorktrees{state: model.WorktreeState{Changed: 1}}
		}
		testcheck.NoErr(t, p.svc.Unstart(t.Context(), made.ID))
		if _, err := p.svc.Session(made.ID); err == nil {
			t.Error("the chat stays")
		}
		if gone := slices.Equal(wts.removed, []string{rec.Folder}); gone == held {
			t.Errorf("held %v: removed %q", held, wts.removed)
		}
	}
}

// The note escapes what could end it, and the title is one line of 80
// characters at most.
func TestFromNoteAndTitle(t *testing.T) {
	if n := fromNote(model.FromChat{ID: "k", Title: `a "b" <c>`}); n != `<nushi-from-chat id="k" title="a &quot;b&quot; &lt;c&gt;"/>` {
		t.Errorf("note = %s", n)
	}
	if got := fromTitle("Bake\nthe   bread"); got != "Bake the bread" {
		t.Errorf("one line: %q", got)
	}
	if n := len([]rune(fromTitle(strings.Repeat("é", 100)))); n != maxFromTitle {
		t.Errorf("cut to %d", n)
	}
}

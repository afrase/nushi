package chats

import (
	"errors"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// due is a run's slot in the tests: the minute its note says.
var due = time.Date(2026, 12, 14, 8, 47, 0, 0, time.UTC)

const morningNote = `<nushi-scheduled name="Morning prep" due="2026-12-14T08:47"/>`

// scheduledEnd waits for a run's outcome and checks its channel closes after it.
func scheduledEnd(t *testing.T, end <-chan model.ScheduledEnd) model.ScheduledEnd {
	t.Helper()
	var e model.ScheduledEnd
	select {
	case got, ok := <-end:
		if !ok {
			t.Fatal("the channel closed with no outcome")
		}
		e = got
	case <-time.After(5 * time.Second):
		t.Fatal("no outcome")
	}
	if _, ok := <-end; ok {
		t.Error("a second outcome")
	}
	return e
}

// runPending says a run has no outcome yet.
func runPending(t *testing.T, end <-chan model.ScheduledEnd) {
	t.Helper()
	select {
	case e := <-end:
		t.Fatalf("an outcome already: %+v", e)
	default:
	}
}

func (f *fakeAgent) lastPrompt() []acp.ContentBlock {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.prompt)
}

func TestAScheduledPromptIsATurnOfItsOwn(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	agent.updates = []acp.SessionUpdate{chunk("a1", "Nothing new today.")}
	end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
	testcheck.NoErr(t, err)
	if e := scheduledEnd(t, end); e.End != model.TurnDone || e.Failure != "" {
		t.Errorf("outcome = %+v", e)
	}
	blocks := agent.lastPrompt()
	if len(blocks) != 2 || blocks[0].Text.Text != morningNote || blocks[1].Text.Text != "Look at the calendar." {
		t.Errorf("prompt = %+v", blocks)
	}
	idle(t, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if it := c.items[0]; it.Kind != model.UserMessage || it.Scheduled != "Morning prep" || it.Text != "Look at the calendar." {
		t.Errorf("item = %+v", it)
	}
}

// A schedule's text goes as words, never as a command Nushi runs in the
// agent's place (Prompt's /plan) nor as one the agent reads at a
// prompt's start (/compact): the note comes first.
func TestAScheduledPromptGoesAsText(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	for _, text := range []string{"/plan the week", "/compact"} {
		end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", text, due)
		testcheck.NoErr(t, err)
		scheduledEnd(t, end)
		if blocks := agent.lastPrompt(); len(blocks) != 2 || blocks[0].Text.Text != morningNote || blocks[1].Text.Text != text {
			t.Errorf("%s: prompt = %+v", text, blocks)
		}
		idle(t, c)
	}
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if len(agent.set) != 0 {
		t.Errorf("a mode was set: %v", agent.set)
	}
}

// On an agent that takes messages into a running turn, a schedule's
// message waits for the turn's end and starts the next: never steered in.
func TestAScheduledPromptIsNeverSteered(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	agent.steerable, c.steer = true, true
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
	testcheck.NoErr(t, err)
	ranTool(c, "t1") // the agent's chance to take a message
	ranTool(c, "t2")
	if _, steered := agent.texts(); len(steered) != 0 {
		t.Errorf("steered %q", steered)
	}
	runPending(t, end)
	agent.release()
	eventually(t, c, func() bool { return c.turnRun != nil })
	if blocks := agent.lastPrompt(); blocks[0].Text.Text != morningNote {
		t.Errorf("the next turn's prompt = %+v", blocks)
	}
	agent.release()
	if e := scheduledEnd(t, end); e.End != model.TurnDone {
		t.Errorf("outcome = %+v", e)
	}
	idle(t, c)
}

// A Stop holds the queue till the user's next message: a schedule's
// message goes anyway, and leaves the user's still held.
func TestAScheduledPromptIsNeverHeld(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
	end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
	testcheck.NoErr(t, err)
	if _, err := svc.Stop(t.Context(), c.id, false); err != nil {
		t.Fatal(err)
	}
	eventually(t, c, func() bool { return c.turnRun != nil })
	agent.release()
	if e := scheduledEnd(t, end); e.End != model.TurnDone {
		t.Errorf("outcome = %+v", e)
	}
	idle(t, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.held || len(c.queue) != 1 || c.queue[0].Text != "two" {
		t.Errorf("held %v, queue %+v", c.held, c.queue)
	}
	if prompts, _ := agent.texts(); slices.Contains(prompts, "two") {
		t.Errorf("the held message went: %q", prompts)
	}
}

// A run that never gets its turn says why, once: taken out of the queue
// (the user's doing, so the scheduler never tries it again), the chat
// closed, a reopen that failed.
func TestAScheduledPromptThatNeverRan(t *testing.T) {
	t.Run("unqueued", func(t *testing.T) {
		svc, agent, c := newAssistant(t, Options{})
		agent.gate = make(chan struct{})
		agent.updates = []acp.SessionUpdate{toolCall("t1", "completed")} // the running turn's, not the run's
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
		end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
		testcheck.NoErr(t, err)
		c.mu.Lock()
		id := c.queue[0].ID
		c.mu.Unlock()
		if m, err := svc.Unqueue(c.id, id); err != nil || m.Text != "Look at the calendar." {
			t.Fatalf("Unqueue = %+v, %v", m, err)
		}
		if e := scheduledEnd(t, end); e.End != model.NotEnded || e.Failure == "" || !e.Unqueued || e.Acted {
			t.Errorf("outcome = %+v, want unqueued", e)
		}
		agent.release()
		idle(t, c)
	})
	t.Run("closed", func(t *testing.T) {
		svc, agent, c := newAssistant(t, Options{})
		agent.gate = make(chan struct{})
		agent.updates = []acp.SessionUpdate{toolCall("t1", "completed")}
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
		end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
		testcheck.NoErr(t, err)
		svc.Close()
		if e := scheduledEnd(t, end); e.End != model.NotEnded || e.Failure == "" || e.Unqueued || e.Acted {
			t.Errorf("outcome = %+v", e)
		}
	})
	t.Run("reopen failed", func(t *testing.T) {
		svc, agent, c := newAssistant(t, Options{})
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
		idle(t, c)
		testcheck.NoErr(t, svc.Sleep(c.id))
		agent.loadErr = errors.New("the agent's files are unreadable")
		end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
		testcheck.NoErr(t, err)
		if e := scheduledEnd(t, end); e.End != model.NotEnded || e.Failure == "" || e.Unqueued || e.Acted {
			t.Errorf("outcome = %+v", e)
		}
	})
}

// A run's end says whether its turn made a tool call, failed or not: one
// that did may have acted, so the scheduler doesn't try it again.
func TestAScheduledRunSaysWhetherItActed(t *testing.T) {
	for name, tc := range map[string]struct {
		updates []acp.SessionUpdate
		fails   bool
		acted   bool
	}{
		"text only":           {updates: []acp.SessionUpdate{chunk("a1", "Nothing new today.")}},
		"a tool call":         {updates: []acp.SessionUpdate{toolCall("t1", "completed"), chunk("a1", "Done.")}, acted: true},
		"failed, no tool":     {fails: true},
		"failed after a tool": {updates: []acp.SessionUpdate{toolCall("t1", "completed")}, fails: true, acted: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, agent, c := newAssistant(t, Options{})
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
			idle(t, c)
			agent.mu.Lock()
			agent.updates = tc.updates
			if tc.fails {
				agent.turnErr = errors.New("overloaded")
			}
			agent.mu.Unlock()
			end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
			testcheck.NoErr(t, err)
			e := scheduledEnd(t, end)
			if e.Acted != tc.acted || (e.End == model.TurnFailed) != tc.fails {
				t.Errorf("outcome = %+v", e)
			}
			idle(t, c)
		})
	}
}

// A run that went to a chat whose agent had just stopped never ran: no
// act.
func TestAScheduledRunWithNoAgentNeverActed(t *testing.T) {
	_, _, c := newAssistant(t, Options{})
	r := &scheduledRun{name: "Morning prep", due: due, end: make(chan model.ScheduledEnd, 1)}
	c.mu.Lock()
	c.agent = nil
	c.sendScheduledLocked(model.Message{Text: "Look at the calendar."}, r)
	c.mu.Unlock()
	if e := scheduledEnd(t, r.end); e.End != model.NotEnded || e.Failure == "" || e.Acted {
		t.Errorf("outcome = %+v", e)
	}
}

func TestAScheduledPromptIsRefusedWhileResting(t *testing.T) {
	svc, _, c := newAssistant(t, Options{})
	if svc.Resting() {
		t.Fatal("resting before Rest")
	}
	if ok, _ := svc.Rest(); !ok || !svc.Resting() {
		t.Fatal("an idle chat holds the restart")
	}
	if _, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due); !errors.Is(err, ErrRestarting) {
		t.Errorf("err = %v", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.queue) != 0 || len(c.items) != 0 {
		t.Errorf("queue %+v, items %+v", c.queue, c.items)
	}
	svc.Unrest()
	if svc.Resting() {
		t.Error("resting after Unrest")
	}
}

// A replayed message keeps its schedule's name, read from its note
// before the note is taken off; a name's quotes and brackets come back
// as written.
func TestAReplayedScheduledMessage(t *testing.T) {
	cases := map[string]string{
		morningNote + "Look at the calendar.":                                            "Morning prep",
		`<nushi-edited path="notes.md"/>` + morningNote + "\nLook at the calendar.":      "Morning prep",
		note("scheduled", "name", `Tea & "cake" <3`, "due", "2026-12-14T08:47") + "Ask.": `Tea & "cake" <3`,
		"Look at the calendar.":                   "",
		`<nushi-moved folder="/work/app"/>Hello.`: "",
		"Say " + morningNote:                      "",
	}
	for text, want := range cases {
		it := model.Item{Kind: model.UserMessage, Text: text}
		(&chat{}).unnotedLocked(&it)
		if it.Scheduled != want {
			t.Errorf("%q: Scheduled %q, want %q", text, it.Scheduled, want)
		}
		if want != "" && (it.Text == text || it.Text == "") {
			t.Errorf("%q: text %q", text, it.Text)
		}
	}
}

// A Stop never takes a schedule's message back: the turn stops, the
// message stays in the transcript, and nothing goes to the user's box.
func TestAStopNeverTakesAScheduledMessageBack(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	agent.gate = make(chan struct{})
	end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
	testcheck.NoErr(t, err)
	eventually(t, c, func() bool { return c.turnRun != nil })
	m, err := svc.Stop(t.Context(), c.id, true)
	if err != nil || m != nil {
		t.Errorf("Stop = %+v, %v", m, err)
	}
	if e := scheduledEnd(t, end); e.End != model.TurnStopped {
		t.Errorf("outcome = %+v", e)
	}
	idle(t, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items[0].Scheduled != "Morning prep" {
		t.Errorf("items = %+v", c.items)
	}
}

// StopRun stops a schedule's turn only while it is that run: another
// schedule's or slot's name is refused, and so is the run once it ended
// and a turn of the user's since, which runs on.
func TestStopRunStopsOnlyItsRun(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	agent.gate = make(chan struct{})
	end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
	testcheck.NoErr(t, err)
	eventually(t, c, func() bool { return c.turnRun != nil })
	for _, other := range []struct {
		name string
		due  time.Time
	}{{"Weekly review", due}, {"Morning prep", due.Add(24 * time.Hour)}} {
		if err := svc.StopRun(t.Context(), c.id, other.name, other.due); !errors.Is(err, ErrRunEnded) {
			t.Errorf("%s at %s: %v", other.name, other.due, err)
		}
	}
	runPending(t, end)
	testcheck.NoErr(t, svc.StopRun(t.Context(), c.id, "Morning prep", due))
	if e := scheduledEnd(t, end); e.End != model.TurnStopped {
		t.Errorf("outcome = %+v", e)
	}
	idle(t, c)
	if err := svc.StopRun(t.Context(), c.id, "Morning prep", due); !errors.Is(err, ErrRunEnded) {
		t.Errorf("after its end: %v", err)
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	eventually(t, c, func() bool { return !c.started.IsZero() })
	if err := svc.StopRun(t.Context(), c.id, "Morning prep", due); !errors.Is(err, ErrRunEnded) {
		t.Errorf("during the user's turn: %v", err)
	}
	c.mu.Lock()
	stopped := c.stopped
	c.mu.Unlock()
	if stopped {
		t.Error("the user's turn was stopped")
	}
	agent.release()
	idle(t, c)
	if err := svc.StopRun(t.Context(), "no-such-chat", "Morning prep", due); err == nil {
		t.Error("a run stopped in no chat")
	}
}

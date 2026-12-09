package chats

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A Stop right after a message takes it out of the agent's history in
// place where the agent can (Claude's _session/takeBack): the session the
// same, its background work running on, the message gone from the
// transcript with no notice. Where the agent keeps it, the Stop does what
// it did before (stop_subagent_test.go, rewind_test.go): an agent without
// the extension answers "method not found", as the fake does unless told.

const (
	takeBackMethod = "_session/takeBack"
	takenBackTwo   = `{"outcome":"takenBack","text":"two"}`
)

// takesBack has the agent answer a take-back with answer.
func takesBack(agent *fakeAgent, answer string) {
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if agent.answers == nil {
		agent.answers = map[string]string{}
	}
	agent.answers[takeBackMethod] = answer
}

// takenBackInPlace checks what a Stop that took "two" back in place left:
// no "two" and nothing after it of the turn's, no notice, the session not
// forked (no Earlier), nothing sent to the agent since the message but the
// turn's cancel, and the take-back asked for the session.
func takenBackInPlace(t *testing.T, agent *fakeAgent, c *chat) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sid != "s1" || len(c.record.Earlier) != 0 || slices.ContainsFunc(c.items, func(it model.Item) bool { return it.Text == "two" }) {
		t.Errorf("session %s, earlier %v, items %+v", c.sid, c.record.Earlier, c.items)
	}
	if slices.ContainsFunc(c.items, func(it model.Item) bool { return it.Status == model.NoticeTakenBack }) {
		t.Errorf("a notice: %+v", c.items)
	}
	if w := agent.wired(); len(w) < 2 || !slices.Equal(w[len(w)-2:], []string{"prompt two", "cancel"}) {
		t.Errorf("sent to the agent: %q", w)
	}
	agent.mu.Lock()
	defer agent.mu.Unlock()
	n := len(agent.called)
	if n == 0 {
		t.Fatal("no take-back asked")
	}
	if b, _ := json.Marshal(agent.called[n-1]); string(b) != `{"sessionId":"s1"}` {
		t.Errorf("asked %s", b)
	}
}

// Background work running (a subagent, a command, a workflow): the message
// is taken back in place and the work runs on. Before, it stayed in the
// transcript and the agent's history, with a notice.
func TestStopTakesBackInPlaceWhileWorkRuns(t *testing.T) {
	t.Run("subagent", func(t *testing.T) {
		svc, agent, c := withBackgroundSubagent(t)
		takesBack(agent, takenBackTwo)
		stopTakingBack(t, svc, c)
		takenBackInPlace(t, agent, c)
		c.mu.Lock()
		defer c.mu.Unlock()
		if !subagentRuns(c)() {
			t.Error("the subagent stopped with the turn")
		}
	})
	t.Run("command", func(t *testing.T) {
		f := commandChat(t, false)
		takesBack(f.agent, takenBackTwo)
		heldPrompt(t, f.svc, f.agent, f.c)
		stopTakingBack(t, f.svc, f.c)
		takenBackInPlace(t, f.agent, f.c)
		f.c.mu.Lock()
		defer f.c.mu.Unlock()
		if !f.c.commandRunsLocked() {
			t.Error("the command stopped with the turn")
		}
	})
	t.Run("workflow", func(t *testing.T) {
		f := workflowChat(t, Timing{}, runningAs)
		f.waitStatus(t, func(st model.Status) bool { return st.Workflows == 1 })
		takesBack(f.agent, takenBackTwo)
		heldPrompt(t, f.svc, f.agent, f.c)
		stopTakingBack(t, f.svc, f.c)
		takenBackInPlace(t, f.agent, f.c)
		f.c.mu.Lock()
		defer f.c.mu.Unlock()
		if !f.c.workflowLiveLocked() {
			t.Error("the workflow stopped with the turn")
		}
	})
}

// A background subagent's steps that came after the message stay: it runs
// on in a session of its own, which the take-back doesn't cut. Before, the message stayed, with a notice that a rewind
// would cut the subagent's work.
func TestStopTakesBackInPlaceKeepingASubagentsSteps(t *testing.T) {
	svc, agent, c := withBackgroundSubagent(t)
	takesBack(agent, takenBackTwo)
	send(c, subagentStep("s1"))
	stopTakingBack(t, svc, c)
	takenBackInPlace(t, agent, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.itemLocked("s1") == nil || c.items[len(c.items)-1].ID != "s1" {
		t.Errorf("items %+v", c.items)
	}
}

// With nothing in the background the message is taken back in place too,
// not by a fork: the chat keeps its session. Before, the session was
// forked before the message.
func TestStopTakesBackInPlaceWithNothingRunning(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	takesBack(agent, takenBackTwo)
	agent.updates = []acp.SessionUpdate{chunk("m1", "ok")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	idle(t, c)
	agent.updates, agent.gate = nil, make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendIdle))
	eventually(t, c, func() bool { return !c.started.IsZero() })
	stopTakingBack(t, svc, c)
	takenBackInPlace(t, agent, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) != 2 || !c.record.HasMessages {
		t.Errorf("items %+v, record %+v", c.items, c.record)
	}
}

// The only message taken back leaves a chat without messages, as a
// rewind does.
func TestStopTakesBackTheFirstMessageInPlace(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	takesBack(agent, `{"outcome":"takenBack","text":"one"}`)
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	eventually(t, c, func() bool { return !c.started.IsZero() })
	m, err := svc.Stop(t.Context(), c.id, true)
	if err != nil || m == nil || m.Text != "one" {
		t.Fatalf("Stop = %+v, %v", m, err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) != 0 || c.sid != "s1" || c.record.HasMessages || len(c.record.Earlier) != 0 {
		t.Errorf("items %+v, record %+v", c.items, c.record)
	}
}

// Where the agent keeps the message (it went on to other work after the
// stop, say), the Stop does what it did before: with background work
// running, the message stays, with the notice.
func TestStopKeptByTheAgentFallsBack(t *testing.T) {
	svc, agent, c := withBackgroundSubagent(t)
	takesBack(agent, `{"outcome":"kept","reason":"laterWork"}`)
	stopTakingBack(t, svc, c)
	takenBackBeside(t, agent, c, subagentRuns(c))
}

// The copy of the transcript is cut as the transcript is: a reopen from it
// shows what the chat shows.
func TestStopTakesBackInPlaceInTheCopy(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	takesBack(agent, takenBackTwo)
	agent.updates = append(backgroundSubagent(), chunk("m1", "It runs in the background."), result())
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "start one"}, SendIdle))
	idle(t, c)
	agent.mu.Lock()
	agent.updates, agent.gate = nil, make(chan struct{})
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendIdle))
	eventually(t, c, func() bool { return !c.started.IsZero() })
	send(c, subagentStep("s1"))
	stopTakingBack(t, svc, c)
	c.mu.Lock()
	var shown []model.Item
	for _, it := range c.items {
		if !shownOnly(it) {
			shown = append(shown, it)
		}
	}
	c.mu.Unlock()
	if got, want := copied(t, store, c.id), describe(shown); got != want || want != "user:start one tool:a1 agent:m1 tool:s1" {
		t.Errorf("copy %s\nchat %s", got, want)
	}
}

// Asked while the chat is busy again (another message went meanwhile), or
// with the agent gone, the take-back isn't tried.
func TestStopTakeBackNotTriedOnABusyChat(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	takesBack(agent, takenBackTwo)
	c.mu.Lock()
	c.addLocked(model.Item{ID: "u1", Kind: model.UserMessage, Text: "two"})
	c.beginOpLocked(opReload)
	c.mu.Unlock()
	if taken, gone := c.takeBack(context.Background(), "u1"); taken || gone {
		t.Errorf("busy: taken %v, gone %v", taken, gone)
	}
	c.mu.Lock()
	c.endOpLocked()
	c.mu.Unlock()
	if taken, gone := c.takeBack(context.Background(), "nope"); taken || !gone {
		t.Errorf("no such message: taken %v, gone %v", taken, gone)
	}
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if len(agent.called) != 0 {
		t.Errorf("called %+v", agent.called)
	}
	_ = svc // its Close ends the chat
}

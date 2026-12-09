package chats

import (
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A Stop right after a message takes it back while a subagent of the
// agent works in the background, as with nothing running; the subagent
// goes on.

// withBackgroundSubagent is a chat whose first turn left the subagent a1
// running in the background, the chat idle, and a second message, "two",
// sent: the agent holds its turn until it's cancelled.
func withBackgroundSubagent(t *testing.T) (*Service, *fakeAgent, *chat) {
	t.Helper()
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.updates = append(backgroundSubagent(), chunk("m1", "It runs in the background."), result())
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "start one"}, SendIdle))
	idle(t, c)
	agent.mu.Lock()
	agent.updates, agent.gate = nil, make(chan struct{})
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendIdle))
	eventually(t, c, func() bool { return !c.started.IsZero() })
	return svc, agent, c
}

// lastYou is the text of the last user message in items.
func lastYou(items []model.Item) string {
	for _, it := range slices.Backward(items) {
		if it.Kind == model.UserMessage {
			return it.Text
		}
	}
	return ""
}

// takenBackBeside checks what a Stop that took "two" back left while
// background work still runs (runs says it does): the message in the
// transcript with the notice saying why after it, the session not forked,
// and nothing sent to the agent since the message but the turn's cancel.
func takenBackBeside(t *testing.T, agent *fakeAgent, c *chat, runs func() bool) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sid != "s1" || lastYou(c.items) != "two" {
		t.Errorf("rewound: session %s, items %+v", c.sid, c.items)
	}
	if last := c.items[len(c.items)-1]; last.Status != model.NoticeTakenBack || !strings.Contains(last.Text, "background") {
		t.Errorf("the notice: %+v", last)
	}
	if !runs() {
		t.Error("the background work stopped with the turn")
	}
	if w := agent.wired(); len(w) < 2 || !slices.Equal(w[len(w)-2:], []string{"prompt two", "cancel"}) {
		t.Errorf("sent to the agent: %q", w)
	}
}

// stopTakingBack stops the turn of "two" and checks it came back.
func stopTakingBack(t *testing.T, svc *Service, c *chat) {
	t.Helper()
	m, err := svc.Stop(t.Context(), c.id, true)
	if err != nil || m == nil || m.Text != "two" {
		t.Fatalf("Stop = %+v, %v", m, err)
	}
}

// subagentRuns says a1 still runs.
func subagentRuns(c *chat) func() bool {
	return func() bool { sa := c.itemLocked("a1").Subagent; return sa != nil && sa.State == model.RunRunning }
}

// heldPrompt sends "two" to an idle chat whose agent holds the turn until
// it's cancelled.
func heldPrompt(t *testing.T, svc *Service, agent *fakeAgent, c *chat) {
	t.Helper()
	agent.mu.Lock()
	agent.gate = make(chan struct{})
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendIdle))
	eventually(t, c, func() bool { return !c.started.IsZero() })
}

// Nothing after the message yet: the rewind would end the session the
// subagent runs in, so the message comes back without one. Before, Stop
// failed and the message stayed sent.
func TestStopTakesBackWhileASubagentRuns(t *testing.T) {
	svc, agent, c := withBackgroundSubagent(t)
	stopTakingBack(t, svc, c)
	takenBackBeside(t, agent, c, subagentRuns(c))
}

// A background command the same. Before, Stop failed.
func TestStopTakesBackWhileACommandRuns(t *testing.T) {
	f := commandChat(t, false)
	heldPrompt(t, f.svc, f.agent, f.c)
	stopTakingBack(t, f.svc, f.c)
	takenBackBeside(t, f.agent, f.c, f.c.commandRunsLocked)
}

// A workflow the same. Before, Stop failed.
func TestStopTakesBackWhileAWorkflowRuns(t *testing.T) {
	f := workflowChat(t, Timing{}, runningAs)
	f.waitStatus(t, func(st model.Status) bool { return st.Workflows == 1 })
	heldPrompt(t, f.svc, f.agent, f.c)
	stopTakingBack(t, f.svc, f.c)
	takenBackBeside(t, f.agent, f.c, f.c.workflowLiveLocked)
}

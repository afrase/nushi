package chats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A Stop right after a message takes it back while a subagent of the
// agent works in the background, as with nothing running; the subagent
// goes on.

// subagentStep is a step of the background subagent a1 (its Bash call).
func subagentStep(id string) acp.SessionUpdate {
	return acp.SessionUpdate{SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: acp.ToolCallID(id), Title: "make test", Status: "in_progress",
		Meta: map[string]any{"claudeCode": map[string]any{"toolName": "Bash", "parentToolUseId": "a1"}}}}
}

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

// The subagent's steps after the message aren't the agent's answer.
// Before, Stop only stopped the turn: the message stayed sent.
func TestStopTakesBackPastASubagentsSteps(t *testing.T) {
	svc, agent, c := withBackgroundSubagent(t)
	send(c, subagentStep("s1"))
	stopTakingBack(t, svc, c)
	takenBackBeside(t, agent, c, subagentRuns(c))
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

// The subagent's steps came after the message, and it ended before the
// Stop, its answering hold lapsed (the state set here: the hold's end is
// answering_test.go's). Nothing runs on, but a rewind would cut its steps
// and close the session its report went to, so the message comes back
// without one, the steps kept. Before, the chat was rewound past them.
func TestStopKeepsAnEndedSubagentsSteps(t *testing.T) {
	svc, agent, c := withBackgroundSubagent(t)
	send(c, subagentStep("s1"))
	c.mu.Lock()
	c.itemLocked("a1").Subagent.State = model.RunDone
	c.mu.Unlock()
	stopTakingBack(t, svc, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sid != "s1" || c.itemLocked("s1") == nil || lastYou(c.items) != "two" {
		t.Errorf("rewound: session %s, items %+v", c.sid, c.items)
	}
	if last := c.items[len(c.items)-1]; last.Status != model.NoticeTakenBack || !strings.Contains(last.Text, "subagent's work") {
		t.Errorf("the notice: %+v", last)
	}
	if w := agent.wired(); len(w) < 2 || !slices.Equal(w[len(w)-2:], []string{"prompt two", "cancel"}) {
		t.Errorf("sent to the agent: %q", w)
	}
}

// A background command that ended during the stopped turn leaves the
// chat answering it (the hold of answering.go): no rewind then, but
// nothing runs in the background, so the notice doesn't say a rewind
// would stop background work. Before, it did.
func TestStopWhileAnsweringAnEndedTaskNamesNoBackgroundWork(t *testing.T) {
	agent, q := &fakeAgent{pid: agentPid}, &quiets{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Timing: Timing{AnswerAfter: q.after}})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	c.mu.Lock()
	c.addLocked(model.Item{ID: waitCall, Kind: model.ToolCall, Tool: "Bash", Title: waitLoop, Status: "completed",
		BackgroundCommand: &model.BackgroundCommand{ID: waitTask, State: "running", Started: time.Now()}})
	c.mu.Unlock()
	feed(c, []acp.SessionNotification{taskUpdate(taskRunning)})
	heldPrompt(t, svc, agent, c)
	feed(c, []acp.SessionNotification{taskUpdate(taskCompleted[0]), taskUpdate(taskCompleted[1])})
	stopTakingBack(t, svc, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.answeringLocked() || c.commandRunsLocked() {
		t.Fatalf("not answering an ended command: answering %v, runs %v", c.answeringLocked(), c.commandRunsLocked())
	}
	if c.sid != "s1" || lastYou(c.items) != "two" {
		t.Errorf("rewound: session %s, items %+v", c.sid, c.items)
	}
	if last := c.items[len(c.items)-1]; last.Status != model.NoticeTakenBack || strings.Contains(last.Text, "background") {
		t.Errorf("the notice: %+v", last)
	}
}

// TestLastUnanswered reads testdata/unanswered.json, which the app's
// rewind_lock_test.dart reads too (the twin group stop-take-back).
func TestLastUnanswered(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "unanswered.json"))
	testcheck.NoErr(t, err)
	var file struct {
		Cases []struct {
			Name  string
			Items []struct {
				Kind, Parent, Scheduled string
				FromChat                string `json:"from_chat"`
				Ended                   string
				Steered                 bool
			}
			Unanswered bool
		}
	}
	testcheck.NoErr(t, json.Unmarshal(b, &file))
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	kinds := map[string]model.ItemKind{"user": model.UserMessage, "agent": model.AgentMessage, "thought": model.Thought, "tool": model.ToolCall}
	for _, tc := range file.Cases {
		var items []model.Item
		for _, it := range tc.Items {
			k, ok := kinds[it.Kind]
			if !ok {
				t.Fatalf("%s: no kind %q", tc.Name, it.Kind)
			}
			item := model.Item{Kind: k, Parent: it.Parent, Steered: it.Steered, Scheduled: it.Scheduled}
			if it.FromChat != "" {
				item.FromChat = &model.FromChat{ID: "a", Title: it.FromChat, Ended: it.Ended}
			}
			items = append(items, item)
		}
		got := lastUnanswered(items)
		if (got >= 0) != tc.Unanswered || got >= 0 && items[got].Kind != model.UserMessage {
			t.Errorf("%s: %d", tc.Name, got)
		}
	}
}

// The row of a skill that the message names is there as soon as the message is, so
// it is neither an answer to it nor an act of the agent's.
func TestWhatAMessageLoadsIsNoAnswer(t *testing.T) {
	loaded := []model.Item{{Kind: model.UserMessage}, {Kind: model.ToolCall, OfMessage: true}}
	called := append(slices.Clone(loaded), model.Item{Kind: model.ToolCall})
	if i := lastUnanswered(loaded); i != 0 {
		t.Errorf("with the skill alone: %d", i)
	}
	if i := lastUnanswered(called); i != -1 {
		t.Errorf("with a call of the agent's: %d", i)
	}
	if (&chat{items: loaded}).actedLocked() {
		t.Error("the skill is an act")
	}
	if !(&chat{items: called}).actedLocked() {
		t.Error("the call is no act")
	}
}

// A message steered into a turn (as into Ante's, whose subagents run
// within their call) whose subagent's steps come after it is answered:
// they are the turn's work, so a Stop only stops it, as when the turn's
// own steps follow. A rewind would cut the subagent's steps and the
// turn's tool calls from the transcript and the agent's history.
func TestStopStopsASteeredMessagePastASubagentsSteps(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.steerable, c.steer = true, true
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	send(c, chunk("m1", "Asking a helper."), acp.SessionUpdate{SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: "a1", Title: "Task", Status: "in_progress",
		Meta: map[string]any{"claudeCode": map[string]any{"toolName": "Agent"}}, RawInput: []byte(`{"subagent_type":"general-purpose"}`)}})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
	ranTool(c, "t1")
	eventually(t, c, func() bool { _, steered := agent.texts(); return slices.Equal(steered, []string{"two"}) })
	eventually(t, c, func() bool { return lastYou(c.items) == "two" })
	send(c, subagentStep("s2"))
	m, err := svc.Stop(t.Context(), c.id, true)
	if err != nil || m != nil {
		t.Fatalf("Stop = %+v, %v; want the turn stopped, nothing taken back", m, err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sid != "s1" || c.itemLocked("s2") == nil || lastYou(c.items) != "two" {
		t.Errorf("rewound: session %s, items %+v", c.sid, c.items)
	}
}

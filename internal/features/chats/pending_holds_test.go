package chats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// What a waiting change waits for, other than a turn of the user's: each
// end is its chance, with nothing else to come after it.

// ultracodeApplied waits until the chat's Ultracode is on and waits no
// more, its session opened again for it on a new agent (launches, from
// before).
func ultracodeApplied(t *testing.T, agent *fakeAgent, c *chat, launches int) {
	t.Helper()
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() && c.agent != nil })
	agent.mu.Lock()
	n, meta := agent.launches, agent.loadMeta
	agent.mu.Unlock()
	if !c.ultracode.Load() || n <= launches || !ultracodeOn(meta) {
		t.Errorf("ultracode %v, launches %d (was %d), load _meta %v", c.ultracode.Load(), n, launches, meta)
	}
}

// Claude's own turn (after a background task) ends with its verdict: an
// Ultracode that waited for it applies then, before any message.
func TestUltracodeWaitsForTheAgentsOwnTurn(t *testing.T) {
	svc, agent, c := newChat(t, claudeSession, &memModes{})
	turn(t, svc, c, "proof the dough")
	send(c, chunk("m2", "The dough has risen."))
	if !ownTurnOf(c) {
		t.Fatal("no own turn")
	}
	launches, _, _ := agent.count()
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, ultracodeID, "true"))
	if got := pendingOf(c, ultracodeID); got != "true" {
		t.Fatalf("during the own turn: pending %q", got)
	}
	send(c, ownResult())
	ultracodeApplied(t, agent, c, launches)
}

// A background task's end that the agent never answers lets go once the
// quiet passes (a held timer here): an Ultracode that waited applies then.
func TestUltracodeWaitsForAnUnansweredTask(t *testing.T) {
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
	launches, _, _ := agent.count()
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, ultracodeID, "true"))
	feed(c, []acp.SessionNotification{taskUpdate(taskFailed[0]), taskUpdate(taskFailed[1])})
	if got := pendingOf(c, ultracodeID); got != "true" {
		t.Fatalf("after the task's end: pending %q", got)
	}
	if n := q.pass(); n != 1 {
		t.Fatalf("%d waits for an answer passed, want 1", n)
	}
	ultracodeApplied(t, agent, c, launches)
}

// A hidden prompt on the chat's agent (Write commit message's) holds an
// Ultracode change, which applies as it ends.
func TestUltracodeWaitsForAHiddenPrompt(t *testing.T) {
	agent := &fakeAgent{updates: []acp.SessionUpdate{chunk("m1", "Add the rye loaf")}, gate: make(chan struct{})}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	agent.session.Modes = &acp.SessionModeState{CurrentModeID: "bypass", AvailableModes: []acp.SessionMode{{ID: "bypass"}, {ID: "plan"}}}
	svc := newService(t, []Kind{{Harness: readOnlyHarness{testHarness{Name: "claude"}}, Launch: agent.launch}}, Options{})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	c.record.HasMessages = true
	done := make(chan error, 1)
	go func() { _, err := svc.CommitMessage(context.Background(), c.id, staged); done <- err }()
	promptsSent(t, agent, 1)
	launches, _, _ := agent.count()
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, ultracodeID, "true"))
	if got := pendingOf(c, ultracodeID); got != "true" {
		t.Fatalf("during the hidden prompt: pending %q", got)
	}
	agent.release()
	testcheck.NoErr(t, <-done)
	ultracodeApplied(t, agent, c, launches)
}

// The assistant's turn that fails with a change waiting still goes again
// in a fresh session: the roll waits for the change to be made, and the
// fresh session has it.
func TestAFailedTurnWithAWaitingChangeIsMended(t *testing.T) {
	svc, agent, c, rolls := newMending(t)
	agent.mu.Lock()
	agent.gate, agent.turnErr, agent.midTurnRefused = make(chan struct{}), errors.New("overloaded"), true
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "plan my day"}, SendIdle))
	promptsSent(t, agent, 2)
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "model", "sonnet"))
	if got := pendingOf(c, "model"); got != "sonnet" {
		t.Fatalf("mid-turn: pending %q", got)
	}
	agent.release()
	promptsSent(t, agent, 3)
	agent.mu.Lock()
	agent.turnErr = nil
	agent.mu.Unlock()
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && !c.mending && c.started.IsZero() && len(c.pending) == 0 })
	agent.mu.Lock()
	in := slices.Clone(agent.promptIn)
	agent.mu.Unlock()
	if !slices.Equal(in, []acp.SessionID{"s1", "s1", "s2"}) {
		t.Errorf("prompts in %v", in)
	}
	if prepared, _, rolled := rolls.state(); prepared != 1 || !slices.Equal(rolled, []error{nil}) {
		t.Errorf("prepared %d, rolled %v", prepared, rolled)
	}
	c.mu.Lock()
	picked := c.currentLocked("model")
	c.mu.Unlock()
	if picked != "sonnet" {
		t.Errorf("the fresh session's model %q", picked)
	}
}

// A refusal that comes as the turn ends still makes the change wait: the
// press came while the agent worked, and the change then goes at once.
func TestARefusalAsTheTurnEndsStillWaits(t *testing.T) {
	_, agent, c := newChat(t, effortSession, &memModes{})
	refused := &acp.Error{Code: -32000, Message: "Cannot change model or effort while a prompt is running."}
	if !c.waitsOnRefusal("effort", pendingChange{value: "high"}, true, refused) {
		t.Fatal("refused, not waiting")
	}
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	if got := agent.stepsSoFar(); !slices.Equal(got, []string{`set effort="high"`}) || first(effortOf(c)) != "high" {
		t.Errorf("steps %q, effort %q", got, first(effortOf(c)))
	}
	if c.waitsOnRefusal("effort", pendingChange{value: "medium"}, false, refused) {
		t.Error("a refusal with no turn at the press waits")
	}
}

// Only a change that goes as the turn ends keeps the queue from being
// steered into it: an Ultracode held by background work goes after it
// anyway, so it doesn't.
func TestOnlyAChangeAtTheTurnsEndHoldsSteering(t *testing.T) {
	_, c, _ := answerChat(t) // its background command runs
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = map[string]pendingChange{ultracodeID: {value: "true"}}
	if c.pendingAtTurnEndLocked() {
		t.Error("an Ultracode held by background work holds steering")
	}
	c.pending["model"] = pendingChange{value: "sonnet"}
	if !c.pendingAtTurnEndLocked() {
		t.Error("a model change doesn't hold steering")
	}
	c.pending = nil
}

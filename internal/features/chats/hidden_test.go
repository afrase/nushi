package chats

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sync/atomic"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// hiddenSession is a session's options as Claude has them: a mode that
// asks nothing among them.
const hiddenSession = `{"sessionId":"s1",
"configOptions":[
{"id":"mode","name":"Mode","category":"mode","type":"select","currentValue":"default","options":[{"value":"default","name":"Manual"},{"value":"plan","name":"Plan"},{"value":"bypassPermissions","name":"Bypass permissions"}]},
{"id":"model","name":"Model","category":"model","type":"select","currentValue":"opus","options":[{"value":"opus","name":"Opus"},{"value":"sonnet","name":"Sonnet"}]}]}`

// dreamUpdates are a hidden turn's: text, a tool call, the last message.
var dreamUpdates = []acp.SessionUpdate{chunk("m1", "Reading the day."), {SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: "t1", Title: "Read notes"}},
	chunk("m2", "Dreamed: two notes kept.")}

// hiddenChat is the assistant's chat, of h's, in a folder of its own, its
// agent numbering its sessions (the chat's is s1) and deleting them.
func hiddenChat(t *testing.T, h Harness) (*Service, *fakeAgent, *chat, *memModes) {
	t.Helper()
	agent := &fakeAgent{numberSessions: true, deletes: true, updates: dreamUpdates}
	testcheck.NoErr(t, json.Unmarshal([]byte(hiddenSession), &agent.session))
	modes := &memModes{}
	svc := newService(t, []Kind{{Harness: h, Launch: agent.launch}}, Options{Remembered: modes, Sessions: &liveSessions{}})
	t.Cleanup(svc.Close)
	id, err := svc.StartOn(t.Context(), "", t.TempDir(), StartOptions{Assistant: true})
	testcheck.NoErr(t, err)
	c := svc.opened(id)
	return svc, agent, c, modes
}

// A project chat runs no hidden turn: it opens no session and sends
// nothing, the chat left as it was.
func TestRunHiddenIsRefusedOutsideTheAssistantsChat(t *testing.T) {
	svc, agent, _, _ := hiddenChat(t, claudeLike)
	c := startChat(t, svc, t.TempDir())
	_, err := svc.RunHidden(t.Context(), c.id, "Dream.", nil)
	if !errors.Is(err, ErrNotAssistant) {
		t.Errorf("RunHidden = %v", err)
	}
	if _, err := svc.RunHidden(t.Context(), "no-such-chat", "Dream.", nil); err == nil || errors.Is(err, ErrNotAssistant) {
		t.Errorf("an unknown chat: %v", err)
	}
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if agent.newSessions != 2 || len(agent.prompts) != 0 {
		t.Errorf("%d sessions made, prompts %v", agent.newSessions, agent.prompts)
	}
}

// claudeLike is Claude's harness, its no-ask mode included, deleting a
// session once.
var claudeLike = testHarness{Name: "fake", once: true}

// sets are the config changes asked of session sid, as id=value.
func (f *fakeAgent) sets(sid acp.SessionID) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for i, s := range f.set {
		if f.setIn[i] == sid {
			out = append(out, s)
		}
	}
	return out
}

// hiddenGone waits for the hidden session's delete, and the chat to forget it.
func hiddenGone(t *testing.T, agent *fakeAgent, c *chat, sid acp.SessionID) {
	t.Helper()
	eventually(t, c, func() bool { return len(c.probes) == 0 && len(c.record.Throwaway) == 0 })
	_, _, deleted := agent.count()
	if !slices.Contains(deleted, sid) {
		t.Errorf("deleted %v, not %s", deleted, sid)
	}
}

func TestRunHiddenRunsInANewSessionOfTheChatsFolder(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, claudeLike)
	var told atomic.Int32
	report, err := svc.RunHidden(t.Context(), c.id, "Dream over the day.", func() { told.Add(1) })
	testcheck.NoErr(t, err)
	if report != "Dreamed: two notes kept." {
		t.Errorf("report = %q", report)
	}
	agent.mu.Lock()
	newIn, prompts, promptIn, closed := slices.Clone(agent.newIn), slices.Clone(agent.prompts), slices.Clone(agent.promptIn), slices.Clone(agent.closedSessions)
	agent.mu.Unlock()
	c.mu.Lock()
	folder, sid, items := c.record.Folder, c.sid, len(c.items)
	c.mu.Unlock()
	if len(newIn) != 2 || newIn[1] != folder {
		t.Errorf("session/new in %v, want the chat's then one more in %s", newIn, folder)
	}
	if !slices.Equal(prompts, []string{"Dream over the day."}) || !slices.Equal(promptIn, []acp.SessionID{"s2"}) {
		t.Errorf("prompts %v in %v", prompts, promptIn)
	}
	if sid != "s1" || items != 0 || len(closed) != 0 {
		t.Errorf("the chat changed: session %s, %d items, closed %v", sid, items, closed)
	}
	if int(told.Load()) < len(dreamUpdates) {
		t.Errorf("updated told %d times, of %d updates", told.Load(), len(dreamUpdates))
	}
	hiddenGone(t, agent, c, "s2")
}

// The no-ask mode and the chat's picks go on the hidden session through
// reapply alone: the agent's remembered mode and picks, and the chat's own
// session, keep theirs.
func TestRunHiddenSetsItsModeOnItsSessionAlone(t *testing.T) {
	svc, agent, c, modes := hiddenChat(t, claudeLike)
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "model", "sonnet"))
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "mode", "plan"))
	remembered := maps.Clone(*modes)
	if _, err := svc.RunHidden(t.Context(), c.id, "Dream.", nil); err != nil {
		t.Fatal(err)
	}
	if got := agent.sets("s2"); !slices.Equal(got, []string{`model="sonnet"`, `mode="bypassPermissions"`}) {
		t.Errorf("the hidden session's sets: %v", got)
	}
	if !maps.Equal(*modes, remembered) {
		t.Errorf("remembered %v, was %v", *modes, remembered)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if current(c, "mode") != "plan" || c.record.Mode != "plan" || c.record.Picks["model"] != "sonnet" {
		t.Errorf("the chat's mode %q (stored %q), picks %v", current(c, "mode"), c.record.Mode, c.record.Picks)
	}
}

// An agent with no mode that asks nothing runs it in the chat's mode.
func TestRunHiddenTakesTheChatsModeWithNoNoAskMode(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, model.HarnessInfo{Name: "fake"})
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "mode", "plan"))
	if _, err := svc.RunHidden(t.Context(), c.id, "Dream.", nil); err != nil {
		t.Fatal(err)
	}
	if got := agent.sets("s2"); !slices.Equal(got, []string{`mode="plan"`}) {
		t.Errorf("the hidden session's sets: %v", got)
	}
}

// runHidden runs RunHidden on a goroutine, its answer on the channel once
// it ends, and waits for its prompt to reach the agent.
func runHidden(ctx context.Context, t *testing.T, svc *Service, agent *fakeAgent, c *chat) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := svc.RunHidden(ctx, c.id, "Dream.", nil)
		done <- err
	}()
	testcheck.Wait(t, "the hidden prompt", func() bool {
		agent.mu.Lock()
		defer agent.mu.Unlock()
		return slices.Contains(agent.promptIn, "s2")
	})
	return done
}

func TestRunHiddenCancelsAPermissionAndDeclinesAQuestion(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, claudeLike)
	agent.gate = make(chan struct{})
	done := runHidden(t.Context(), t, svc, agent, c)
	asked, err := c.RequestPermission(t.Context(), &acp.RequestPermissionRequest{SessionID: "s2"})
	if err != nil || !asked.Outcome.Cancelled {
		t.Errorf("a permission: %+v, %v", asked, err)
	}
	question, err := c.CreateElicitation(t.Context(), &acp.CreateElicitationRequest{Form: &acp.ElicitationFormMode{SessionID: "s2"}})
	if err != nil || !question.Decline {
		t.Errorf("a question: %+v, %v", question, err)
	}
	agent.release()
	testcheck.NoErr(t, <-done)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) != 0 || c.waitsLocked() {
		t.Errorf("a card in the chat: %+v", c.items)
	}
}

// The chat's own session takes a turn while a hidden one runs beside it.
func TestRunHiddenBesideTheChatsTurn(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, claudeLike)
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
	testcheck.Wait(t, "the chat's prompt", func() bool {
		agent.mu.Lock()
		defer agent.mu.Unlock()
		return slices.Contains(agent.promptIn, "s1")
	})
	done := runHidden(t.Context(), t, svc, agent, c)
	agent.release()
	testcheck.NoErr(t, <-done)
	idle(t, c)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sid != "s1" || len(c.items) == 0 || c.items[0].Text != "hello" || c.items[len(c.items)-1].Text != "Dreamed: two notes kept." {
		t.Errorf("the chat's turn: session %s, items %+v", c.sid, c.items)
	}
}

func TestRunHiddenEndsWithItsContext(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, claudeLike)
	agent.gate = make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	done := runHidden(ctx, t, svc, agent, c)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("RunHidden = %v", err)
	}
	if !slices.Contains(agent.wired(), "cancel") {
		t.Errorf("the turn wasn't cancelled: %v", agent.wired())
	}
	hiddenGone(t, agent, c, "s2")
}

func TestRunHiddenWakesAnAsleepChat(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, claudeLike)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, c)
	testcheck.NoErr(t, svc.Sleep(c.id))
	eventually(t, c, func() bool { return c.asleep && c.agent == nil })
	if _, err := svc.RunHidden(t.Context(), c.id, "Dream.", nil); err != nil {
		t.Fatal(err)
	}
	agent.mu.Lock()
	loads, promptIn := slices.Clone(agent.loads), slices.Clone(agent.promptIn)
	agent.mu.Unlock()
	if len(loads) != 1 || loads[0] != "s1 in "+c.record.Folder {
		t.Errorf("loads %v", loads)
	}
	if !slices.Equal(promptIn, []acp.SessionID{"s1", "s2"}) {
		t.Errorf("prompts in %v", promptIn)
	}
}

// An agent's messages with no id are told apart at a tool call: the last
// is what follows the last call.
func TestRunHiddenReportsTheLastMessageWithNoIDs(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, claudeLike)
	agent.updates = []acp.SessionUpdate{chunk("", "Looking."), {SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: "t1"}}, chunk("", "Kept "), chunk("", "one note.")}
	report, err := svc.RunHidden(t.Context(), c.id, "Dream.", nil)
	if err != nil || report != "Kept one note." {
		t.Errorf("RunHidden = %q, %v", report, err)
	}
}

func TestRunHiddenIsRefusedWhileResting(t *testing.T) {
	svc, agent, c, _ := hiddenChat(t, claudeLike)
	if ok, holding := svc.Rest(); !ok {
		t.Fatalf("not resting: %s", holding)
	}
	if _, err := svc.RunHidden(t.Context(), c.id, "Dream.", nil); !errors.Is(err, ErrRestarting) {
		t.Errorf("RunHidden = %v", err)
	}
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if agent.newSessions != 1 {
		t.Errorf("%d sessions made", agent.newSessions)
	}
}

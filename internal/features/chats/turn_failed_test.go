package chats

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

var errOverloaded = errors.New("API Error: Repeated 529 Overloaded errors")

// lastNoticeIs fails unless the transcript's last notice has status and
// starts with text.
func lastNoticeIs(t *testing.T, c *chat, status, text string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, it := range slices.Backward(c.items) {
		if it.Kind != model.Notice {
			continue
		}
		if it.Status != status || !strings.HasPrefix(it.Text, text) {
			t.Errorf("last notice %q (%s), want %q (%s)", it.Text, it.Status, text, status)
		}
		return
	}
	t.Errorf("no notice, want %q", text)
}

func (f *fakeAgent) failTurns(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turnErr = err
}

// A turn the agent answered with an error has its own status, which the
// app's Try again goes by, and is the transcript's last item.
func TestAFailedTurnHasItsOwnNotice(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.failTurns(errOverloaded)
	turn(t, svc, c, "one")
	lastNoticeIs(t, c, "turn_failed", "The turn failed: "+errOverloaded.Error())
	want := []string{"user:one", "notice:The turn failed: " + errOverloaded.Error()}
	if got := texts(c); !slices.Equal(got, want) {
		t.Errorf("transcript %q", got)
	}
}

// A failed turn says the agent's reason in its words, not the protocol's
// wrapping: an internal error's data (codex-acp-go's data.details, a spent
// limit's data.message), else the error's message.
func TestAFailedTurnSaysTheAgentsReason(t *testing.T) {
	internal := func(data string) error {
		return fmt.Errorf("session/prompt: %w", &acp.Error{Code: acp.ErrorCodeInternalError, Message: "Internal error", Data: json.RawMessage(data)})
	}
	for _, c := range []struct {
		err  error
		want string
	}{
		{internal(`{"details":"Invalid request: missing field ` + "`text`" + `"}`), "Invalid request: missing field `text`"},
		{internal(`{"message":"You've hit the bakery's usage limit.","codexErrorInfo":"usageLimitExceeded"}`), "You've hit the bakery's usage limit."},
		{internal(`"the oven is cold"`), "the oven is cold"},
		{internal(``), "the agent had an internal error and gave no reason"},
		{fmt.Errorf("session/prompt: %w", &acp.Error{Code: acp.ErrorCodeInternalError, Message: "invalid request: HTTP 412 Precondition Failed: the garden is closed"}),
			"invalid request: HTTP 412 Precondition Failed: the garden is closed"},
		{&acp.Error{Code: acp.ErrorCodeInvalidRequest, Message: "The current model does not support image input"}, "The current model does not support image input"},
		{errOverloaded, errOverloaded.Error()},
	} {
		svc, agent, ch := newChat(t, `{"sessionId":"s1"}`, &memModes{})
		agent.failTurns(c.err)
		turn(t, svc, ch, "one")
		lastNoticeIs(t, ch, "turn_failed", "The turn failed: "+c.want)
		if got := texts(ch); got[len(got)-1] != "notice:The turn failed: "+c.want {
			t.Errorf("%v: notice %q", c.err, got[len(got)-1])
		}
	}
}

// The branch named between turns comes before the notice: Try again shows
// only on the transcript's last item, and a first turn is the likely one
// to name the branch.
func TestAFailedTurnsNoticeStaysLastWhenTheBranchIsNamed(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.worktrees = stuckWorktrees{}
	c.record.Worktree = &model.Worktree{Repo: "/r", Path: "/r", Branch: "nushi/brave-otter", AutoName: true}
	c.mu.Unlock()
	agent.failTurns(errOverloaded)
	turn(t, svc, c, "fix the login")
	want := []string{"user:fix the login", "notice:Branch renamed to nushi/fix-the-login", "notice:The turn failed: " + errOverloaded.Error()}
	if got := texts(c); !slices.Equal(got, want) {
		t.Errorf("transcript %q", got)
	}
}

// Sending the failed message again takes the held queue's place in line,
// as any message does: it goes at once, and a turn that fails again holds
// the queue again; the queue goes once a turn ends well.
func TestAResendGoesBeforeTheHeldQueue(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.gate = make(chan struct{})
	agent.failTurns(errOverloaded)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "queued"}, SendQueue))
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && c.held && len(c.queue) == 1 })

	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 2 })
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && c.held && len(c.queue) == 1 })

	agent.failTurns(nil)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 3 })
	agent.release()
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 4 })
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && len(c.queue) == 0 })
	if got, _ := agent.texts(); !slices.Equal(got, []string{"one", "one", "one", "queued"}) {
		t.Errorf("prompts %q", got)
	}
}

// A command the agent runs itself, counting no tokens (the Context card's
// Compact or auto-compact pick), leaves a held queue held: the queue goes
// only after a turn of the model's, as before.
func TestACommandKeepsTheHeldQueueHeld(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.gate = make(chan struct{})
	agent.failTurns(errOverloaded)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "water the ferns"}, SendQueue))
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && c.held && len(c.queue) == 1 })

	agent.failTurns(nil)
	agent.usage = &acp.Usage{}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "/autocompact 300k"}, SendIdle))
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 2 })
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() })
	c.mu.Lock()
	held, queued := c.held, len(c.queue)
	c.mu.Unlock()
	if !held || queued != 1 {
		t.Fatalf("after a command: held %v, %d queued", held, queued)
	}

	agent.usage = &acp.Usage{InputTokens: 5, OutputTokens: 6}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "go on"}, SendIdle))
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 3 })
	agent.release()
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 4 })
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && len(c.queue) == 0 })
	if got, _ := agent.texts(); !slices.Equal(got, []string{"one", "/autocompact 300k", "go on", "water the ferns"}) {
		t.Errorf("prompts %q", got)
	}
}

// A message on an agent that counts no tokens for any turn (Pi or Ante
// on a local server that reports none) lets a held queue go once it ends
// well: only a command's zero count keeps it held.
func TestAMessageCountingNoTokensLetsTheHeldQueueGo(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.gate = make(chan struct{})
	agent.usage = &acp.Usage{}
	agent.failTurns(errOverloaded)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "water the ferns"}, SendQueue))
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && c.held && len(c.queue) == 1 })

	agent.failTurns(nil)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "try again"}, SendIdle))
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 2 })
	agent.release()
	eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == 3 })
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && len(c.queue) == 0 })
	if got, _ := agent.texts(); !slices.Equal(got, []string{"one", "try again", "water the ferns"}) {
		t.Errorf("prompts %q", got)
	}
}

// steeredOf is whether each user message in the transcript is marked as
// steered into a running turn.
func steeredOf(c *chat) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]bool{}
	for _, it := range c.items {
		if it.Kind == model.UserMessage {
			out[it.Text] = it.Steered
		}
	}
	return out
}

// ranTool has the agent run and end a tool call in the chat's turn.
func ranTool(c *chat, id string) {
	send(c, toolCall(id, "in_progress"), toolDone(id))
}

// A message steered into a turn is marked so, which the app's Continue
// goes by: a turn that got somewhere and then took a steered message
// before failing offers Continue, not that message again (the agent has
// it). Continue then goes as the next prompt, and nothing twice.
func TestAFailedTurnsSteeredMessageIsMarked(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.steerable, c.steer = true, true
	agent.gate = make(chan struct{})
	agent.failTurns(errOverloaded)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
	ranTool(c, "t1")
	eventually(t, c, func() bool { _, steered := agent.texts(); return slices.Equal(steered, []string{"two"}) })
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && len(c.queue) == 0 })
	want := []string{"user:one", ":", "user:two", "notice:The turn failed: " + errOverloaded.Error()}
	if got := texts(c); !slices.Equal(got, want) {
		t.Fatalf("transcript %q", got)
	}
	if got := steeredOf(c); !got["two"] || got["one"] {
		t.Errorf("steered %v, want only two", got)
	}

	agent.failTurns(nil)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Continue."}, SendIdle))
	agent.release()
	idle(t, c)
	if got, steered := agent.texts(); !slices.Equal(got, []string{"one", "Continue."}) || !slices.Equal(steered, []string{"two"}) {
		t.Errorf("prompts %q, steered %q", got, steered)
	}
}

// A message the agent didn't take because the turn ended meanwhile starts
// the next turn: it is that turn's prompt, not steered.
func TestAMessageThatMissedTheSteerIsNotMarked(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.steerable, c.steer = true, true
	agent.gate, agent.steerGate = make(chan struct{}), make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendQueue))
	ranTool(c, "t1")
	eventually(t, c, func() bool { return len(c.queue) == 0 && c.steering }) // "two" is being handed over
	agent.release()
	idle(t, c)
	agent.mu.Lock()
	agent.refuseSteer = true
	agent.mu.Unlock()
	close(agent.steerGate)
	eventually(t, c, func() bool { got, _ := agent.texts(); return slices.Equal(got, []string{"one", "two"}) })
	if got := steeredOf(c); got["two"] {
		t.Errorf("steered %v: the next turn's prompt is marked", got)
	}
	agent.release()
	idle(t, c)
}

// In a chat put to sleep after a failed turn (credit topped up later), a
// message goes ahead of the held queue as it would awake: Continue or Try
// again first, then the queue, each once.
func TestAMessageToASleepingChatGoesBeforeTheHeldQueue(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.gate = make(chan struct{})
	agent.failTurns(errOverloaded)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "queued"}, SendQueue))
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && c.held && len(c.queue) == 1 })
	agent.failTurns(nil)
	testcheck.NoErr(t, svc.Sleep(c.id))
	eventually(t, c, func() bool { return c.asleep })
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Continue."}, SendIdle))
	for n := 2; n <= 3; n++ {
		eventually(t, c, func() bool { got, _ := agent.texts(); return len(got) == n })
		agent.release()
	}
	eventually(t, c, func() bool { return !c.busyLocked() && len(c.queue) == 0 })
	if got, _ := agent.texts(); !slices.Equal(got, []string{"one", "Continue.", "queued"}) {
		t.Errorf("prompts %q", got)
	}
}

// Only a failed turn's notice is turn_failed: the rest stay "error", and
// offer nothing to send again (a move and a failed hand-off are tested
// with their failures, the agent's quitting in internal/e2e).
func TestOtherFailuresStayErrors(t *testing.T) {
	t.Run("no agent", func(t *testing.T) {
		_, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
		c.mu.Lock()
		agent := c.agent
		c.agent = nil
		c.startLocked(nil)
		c.agent = agent
		c.mu.Unlock()
		lastNoticeIs(t, c, "error", "The agent isn't running")
	})
	t.Run("rewind", func(t *testing.T) {
		svc, agent, c := newChat(t, claudeSession, &memModes{})
		for _, id := range []string{"m1", "m2"} {
			agent.updates = []acp.SessionUpdate{chunk(id, "ok")}
			turn(t, svc, c, "message "+id)
		}
		agent.forkErr = fmt.Errorf("session/fork: %w", &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Go back to the first message."})
		if _, err := svc.Rewind(t.Context(), c.id, c.items[2].ID); err == nil {
			t.Fatal("rewound")
		}
		lastNoticeIs(t, c, "error", "Couldn't rewind the chat: Go back to the first message.")
	})
}

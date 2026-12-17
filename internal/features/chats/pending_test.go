package chats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// effortSession is a session with a model and an effort option, as
// Freehand's bridge offers them.
const effortSession = `{"sessionId":"s1",
"configOptions":[
{"id":"model","name":"Model","category":"model","type":"select","currentValue":"rye","options":[{"value":"rye","name":"Rye"},{"value":"spelt","name":"Spelt"}]},
{"id":"effort","name":"Effort","category":"thought_level","type":"select","currentValue":"low","options":[{"value":"low","name":"Low"},{"value":"medium","name":"Medium"},{"value":"high","name":"High"}]}]}`

// busyChat is a chat on effortSession whose agent refuses option changes
// mid-turn, with a turn running ("knead the dough") that ends at release.
func busyChat(t *testing.T, modes *memModes) (*Service, *fakeAgent, *chat) {
	t.Helper()
	svc, agent, c := newChat(t, effortSession, modes)
	agent.mu.Lock()
	agent.midTurnRefused = true
	agent.gate = make(chan struct{})
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "knead the dough"}, SendIdle))
	testcheck.Wait(t, "the agent's turn", func() bool { return len(agent.stepsSoFar()) == 1 })
	return svc, agent, c
}

// pendingOf is option id's waiting value as clients see it.
func pendingOf(c *chat, id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	shown := c.configShownLocked()
	return shown[configIndex(shown, id)].Pending
}

// effortOf is the effort's value, and the chat's pick of it, read under
// the chat's lock.
func effortOf(c *chat) (value, pick string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.currentLocked("effort"), c.record.Picks["effort"]
}

// An option the agent refuses mid-turn waits, shown as its Pending, and
// is set as the turn ends, before the message queued after it: that one
// runs with it. It is then the chat's pick, as any pick.
func TestAnOptionRefusedMidTurnWaitsForTheTurn(t *testing.T) {
	modes := &memModes{}
	svc, agent, c := busyChat(t, modes)
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "high"))
	if got := pendingOf(c, "effort"); got != "high" || first(effortOf(c)) != "low" {
		t.Errorf("waiting: pending %q, current %q", got, first(effortOf(c)))
	}
	snap, err := svc.Get(c.id)
	testcheck.NoErr(t, err)
	if i := configIndex(snap.Config, "effort"); snap.Config[i].Pending != "high" {
		t.Errorf("the chat's snapshot shows %+v", snap.Config[i])
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "bake the loaf"}, SendQueue))
	agent.release()
	queuedSent(t, agent, "bake the loaf")
	if got, want := agent.stepsSoFar(), []string{"prompt knead the dough", `set effort="high"`, "prompt bake the loaf"}; !slices.Equal(got, want) {
		t.Errorf("steps %q, want %q", got, want)
	}
	if pendingOf(c, "effort") != "" || first(effortOf(c)) != "high" || second(effortOf(c)) != "high" || (*modes)["claude/effort"] != "high" {
		t.Errorf("after: pending %q, current %q, picks %v, remembered %v", pendingOf(c, "effort"), first(effortOf(c)), second(effortOf(c)), *modes)
	}
}

// Of a model and an effort that wait, the model is set first, whatever
// the order of the presses: the effort's values are the model's.
func TestWaitingChangesGoModelFirst(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "medium"))
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "model", "spelt"))
	agent.release()
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	if got, want := agent.stepsSoFar(), []string{"prompt knead the dough", `set model="spelt"`, `set effort="medium"`}; !slices.Equal(got, want) {
		t.Errorf("steps %q, want %q", got, want)
	}
}

// A press while a change waits replaces it; the option's current value
// cancels it. Neither reaches the agent then.
func TestAWaitingChangeIsReplacedOrCancelled(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	ctx := t.Context()
	testcheck.NoErr(t, svc.SetConfig(ctx, c.id, "effort", "high"))
	testcheck.NoErr(t, svc.SetConfig(ctx, c.id, "effort", "medium"))
	if got := pendingOf(c, "effort"); got != "medium" {
		t.Errorf("replaced: pending %q, want medium", got)
	}
	testcheck.NoErr(t, svc.SetConfig(ctx, c.id, "effort", "low")) // what it is on
	if got := pendingOf(c, "effort"); got != "" {
		t.Errorf("cancelled: pending %q", got)
	}
	testcheck.NoErr(t, svc.SetConfig(ctx, c.id, "model", "spelt"))
	testcheck.NoErr(t, svc.SetConfig(ctx, c.id, "model", "spelt")) // the same again: still one
	agent.release()
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	if got, want := agent.stepsSoFar(), []string{"prompt knead the dough", `set model="spelt"`}; !slices.Equal(got, want) {
		t.Errorf("steps %q, want %q", got, want)
	}
}

// Stop doesn't drop a waiting change: it is set once the stop has ended
// the turn. The queue stays held after a stopped turn, as ever.
func TestStopKeepsAWaitingChange(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "high"))
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "bake the loaf"}, SendQueue))
	_, err := svc.Stop(t.Context(), c.id, false)
	testcheck.NoErr(t, err)
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	if got := agent.stepsSoFar(); !slices.Contains(got, `set effort="high"`) || slices.Contains(got, "prompt bake the loaf") {
		t.Errorf("steps %q, want the effort set and the queue held", got)
	}
	if first(effortOf(c)) != "high" {
		t.Errorf("effort %q after the stop", first(effortOf(c)))
	}
}

// A waiting change the agent then fails says why in one notice, and the
// option shows its real value again; the queue goes on.
func TestAWaitingChangeThatFailsSaysWhy(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "high"))
	agent.mu.Lock()
	agent.refuseLater = errors.New("the oven is cold")
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "bake the loaf"}, SendQueue))
	agent.release()
	queuedSent(t, agent, "bake the loaf")
	c.mu.Lock()
	var notices []string
	for _, it := range c.items {
		if it.Kind == model.Notice && it.Status == model.NoticeError {
			notices = append(notices, it.Text)
		}
	}
	c.mu.Unlock()
	if want := []string{"Effort didn't change to High: the oven is cold"}; !slices.Equal(notices, want) {
		t.Errorf("notices %q, want %q", notices, want)
	}
	if pendingOf(c, "effort") != "" || first(effortOf(c)) != "low" {
		t.Errorf("after: pending %q, current %q", pendingOf(c, "effort"), first(effortOf(c)))
	}
}

// queuedSent waits until the agent has the queued message text, then ends its
// turn, held at the fake's gate as every turn is.
func queuedSent(t *testing.T, agent *fakeAgent, text string) {
	t.Helper()
	testcheck.Wait(t, "the queued message", func() bool { return slices.Contains(agent.stepsSoFar(), "prompt "+text) })
	agent.release()
}

// An option the agent changes mid-turn changes at once, as before.
func TestAnOptionTakenMidTurnChangesAtOnce(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	agent.mu.Lock()
	agent.midTurnRefused = false
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "high"))
	if got := agent.stepsSoFar(); !slices.Equal(got, []string{"prompt knead the dough", `set effort="high"`}) || pendingOf(c, "effort") != "" || first(effortOf(c)) != "high" {
		t.Errorf("steps %q, pending %q", got, pendingOf(c, "effort"))
	}
	agent.release()
	idle(t, c)
}

// A value the agent doesn't have is refused mid-turn too: it never waits.
func TestAnInvalidValueIsRefusedMidTurn(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	agent.mu.Lock()
	agent.midTurnRefused = false
	agent.setErr = &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "no effort \"burnt\""}
	agent.mu.Unlock()
	if err := svc.SetConfig(t.Context(), c.id, "effort", "burnt"); err == nil || pendingOf(c, "effort") != "" {
		t.Errorf("err %v, pending %q", err, pendingOf(c, "effort"))
	}
	agent.release()
	idle(t, c)
}

// A terminal command (Claude's /plan) still refuses a change the chat
// can't take: it says it changed the option.
func TestATerminalCommandsChangeDoesNotWait(t *testing.T) {
	svc, agent, c := busyChat(t, &memModes{})
	if err := svc.setConfig(t.Context(), c.id, "effort", "high", false); err == nil || pendingOf(c, "effort") != "" {
		t.Errorf("err %v, pending %q", err, pendingOf(c, "effort"))
	}
	agent.release()
	idle(t, c)
}

// A change pressed while a step runs on the session (here a move, held
// at its fork) waits for the step's end too, then goes on the session the
// step left.
func TestAChangeWaitsForAStepOnTheSession(t *testing.T) {
	svc, agent, c := newChat(t, effortSession, &memModes{})
	c.kind.Moves = true
	turn(t, svc, c, "proof the dough")
	agent.mu.Lock()
	agent.forkGate, agent.entered = make(chan struct{}), make(chan string, 1)
	agent.mu.Unlock()
	moved := make(chan error, 1)
	go func() { moved <- svc.Move(context.Background(), c.id, t.TempDir(), false) }()
	<-agent.entered
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "high"))
	if got := pendingOf(c, "effort"); got != "high" || first(effortOf(c)) != "low" {
		t.Errorf("mid-move: pending %q, effort %q", got, first(effortOf(c)))
	}
	close(agent.forkGate)
	testcheck.NoErr(t, <-moved)
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	agent.mu.Lock()
	set, in := slices.Clone(agent.set), slices.Clone(agent.setIn)
	agent.mu.Unlock()
	c.mu.Lock()
	sid := c.sid
	c.mu.Unlock()
	if first(effortOf(c)) != "high" || len(set) == 0 || set[len(set)-1] != `effort="high"` || in[len(in)-1] != acp.SessionID(sid) {
		t.Errorf("after the move: effort %q, set %q in %v, the chat's session %s", first(effortOf(c)), set, in, sid)
	}
}

// A waiting change outlives the chat's sleep (here a Sleep that stops its
// turn) and is set once it wakes; it lives in memory only, so the stored
// chat, which a restarted daemon reads, never holds it.
func TestAWaitingChangeOutlivesSleepNotARestart(t *testing.T) {
	svc, _, c := busyChat(t, &memModes{})
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "effort", "high"))
	testcheck.NoErr(t, svc.Sleep(c.id)) // stops the turn
	eventually(t, c, func() bool { return c.agent == nil && !c.busyLocked() })
	if got := pendingOf(c, "effort"); got != "high" || second(effortOf(c)) == "high" {
		t.Errorf("asleep: pending %q, picks %v", got, second(effortOf(c)))
	}
	testcheck.NoErr(t, svc.Wake(c.id))
	eventually(t, c, func() bool { return c.agent != nil && len(c.pending) == 0 && !c.busyLocked() })
	if first(effortOf(c)) != "high" || second(effortOf(c)) != "high" {
		t.Errorf("woken: effort %q, picks %v", first(effortOf(c)), second(effortOf(c)))
	}
}

// Every client sees the waiting change in the chat's events: the option
// with its Pending as it waits, and without once set.
func TestAWaitingChangeIsInTheEvents(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	publish := func(e model.Event) {
		if i := configIndex(e.Config, "effort"); i >= 0 {
			mu.Lock()
			seen = append(seen, e.Config[i].Current+"/"+e.Config[i].Pending)
			mu.Unlock()
		}
	}
	agent := &fakeAgent{midTurnRefused: true, gate: make(chan struct{})}
	testcheck.NoErr(t, json.Unmarshal([]byte(effortSession), &agent.session))
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Publish: publish})
	c := startChat(t, svc, t.TempDir())
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "knead the dough"}, SendIdle))
	testcheck.Wait(t, "the agent's turn", func() bool { return len(agent.stepsSoFar()) == 1 })
	testcheck.NoErr(t, svc.SetConfig(context.Background(), c.id, "effort", "high"))
	agent.release()
	eventually(t, c, func() bool { return len(c.pending) == 0 && !c.busyLocked() })
	mu.Lock()
	got := strings.Join(slices.Compact(seen), " ")
	mu.Unlock()
	if !strings.Contains(got, "low/high") || !strings.HasSuffix(got, "high/") {
		t.Errorf("effort in the events: %s", got)
	}
}

func first(a, _ string) string  { return a }
func second(_, b string) string { return b }

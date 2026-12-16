package assistant

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// fakeSwitcher is the chats' agent switch: it records each switch, with
// the home's AGENTS.md as it stood then, and gives the picks a test sets.
type fakeSwitcher struct {
	r *rig

	mu       sync.Mutex
	picks    map[string]string // what Picks answers
	err      error             // what SwitchAgent answers
	busy     error             // what Switchable answers
	during   func()            // run by SwitchAgent, nil for nothing
	switched []switchCall
}

// switchCall is one SwitchAgent call.
type switchCall struct {
	chat, agent string
	picks       map[string]string
	agentsMD    string
}

func (f *fakeSwitcher) SwitchAgent(_ context.Context, chatID, agent string, picks map[string]string) error {
	md, _ := f.r.s.readHome(agentsFile)
	if f.during != nil {
		f.during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.switched = append(f.switched, switchCall{chatID, agent, maps.Clone(picks), string(md)})
	return f.err
}

func (f *fakeSwitcher) Picks(string) map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.picks)
}

func (f *fakeSwitcher) Switchable(string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.busy
}

func (f *fakeSwitcher) calls() []switchCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]switchCall(nil), f.switched...)
}

// switching is a rig whose service switches agents through a fake, on.
func switching(t *testing.T) (*rig, *fakeSwitcher) {
	t.Helper()
	r := newRig(t)
	sw := &fakeSwitcher{r: r}
	r.s.switcher = sw
	r.on(t, "")
	return r, sw
}

// A switch writes chat/ first, so the AGENTS.md the new agent reads
// holds the last turn; it keeps the old agent's picks and gives the new
// one its own; the state and the event name the new agent, and a
// pending roll is done with, none marked.
func TestSetAgentSwitches(t *testing.T) {
	r, sw := switching(t)
	r.s.MarkRoll("soul")
	r.say(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Remind Mika about the invoice.", Sent: at(0, 9, 0)})
	sw.picks = map[string]string{"model": "opus"}
	a, err := r.s.SetAgent(t.Context(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	calls := sw.calls()
	if len(calls) != 1 || calls[0].chat != "chat-a1" || calls[0].agent != "codex" || calls[0].picks != nil {
		t.Fatalf("switches %+v", calls)
	}
	if !strings.Contains(calls[0].agentsMD, "## 09:00 User\nRemind Mika about the invoice.") {
		t.Errorf("the AGENTS.md the switch saw lacks the last turn:\n%s", calls[0].agentsMD)
	}
	st := r.s.current()
	if a.Agent != "codex" || st.Agent != "codex" || st.RollPending != "" || st.Picks["claude"]["model"] != "opus" {
		t.Errorf("after the switch: %+v, state %+v", a, st)
	}
	r.chats.mu.Lock()
	rolled := len(r.chats.rolled)
	r.chats.mu.Unlock()
	r.mu.Lock()
	last := r.events[len(r.events)-1]
	r.mu.Unlock()
	if rolled != 0 {
		t.Errorf("%d rolls ran", rolled)
	}
	if last.Assistant == nil || last.Assistant.Agent != "codex" {
		t.Errorf("published %+v", last)
	}

	// Back again: Codex's picks are kept, Claude's given back.
	sw.mu.Lock()
	sw.picks = map[string]string{"model": "gpt-b"}
	sw.mu.Unlock()
	if _, err := r.s.SetAgent(t.Context(), "claude"); err != nil {
		t.Fatal(err)
	}
	calls = sw.calls()
	if back := calls[len(calls)-1]; back.agent != "claude" || back.picks["model"] != "opus" {
		t.Errorf("the switch back: %+v", back)
	}
	if st := r.s.current(); st.Agent != "claude" || st.Picks["codex"]["model"] != "gpt-b" {
		t.Errorf("state after the switch back: %+v", st)
	}
}

// The same agent, an assistant that's off, a dream running and a
// refusal of the chats switch nothing; a refusal puts AGENTS.md back.
func TestSetAgentRefusals(t *testing.T) {
	r, sw := switching(t)
	if _, err := r.s.SetAgent(t.Context(), "claude"); err != nil || len(sw.calls()) != 0 {
		t.Errorf("the same agent: %v, %d switches", err, len(sw.calls()))
	}
	before := read(t, r, agentsFile)
	busy := errors.New("the assistant is busy; switch its agent once it's done")
	sw.err = busy
	r.say(model.Item{ID: "u1", Kind: model.UserMessage, Text: "Plan the offsite with Ben.", Sent: at(0, 9, 0)})
	if _, err := r.s.SetAgent(t.Context(), "codex"); !errors.Is(err, busy) {
		t.Errorf("refused with %v", err)
	}
	if got := read(t, r, agentsFile); got != before || r.s.current().Agent != "claude" {
		t.Errorf("after a refusal: agent %s, AGENTS.md put back %v", r.s.current().Agent, got == before)
	}
	sw.err = nil
	if err := r.s.update(func(st *state) { st.DreamInProgress = true }); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SetAgent(t.Context(), "codex"); !errors.Is(err, errSwitchDream) {
		t.Errorf("during a dream: %v", err)
	}
	if err := r.s.update(func(st *state) { st.DreamInProgress = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SetAgent(t.Context(), "codex"); !errors.Is(err, errSwitchOff) {
		t.Errorf("while off: %v", err)
	}
	if n := len(sw.calls()); n != 1 {
		t.Errorf("%d switches reached the chats, want the one refused", n)
	}
}

// A daemon that ended between the chat's record and assistant.json
// taking the new agent starts on the record's.
func TestStartTakesTheRecordsAgent(t *testing.T) {
	r, _ := switching(t)
	r.chats.mu.Lock()
	r.chats.kept, r.chats.keptAgent = "chat-a1", "codex"
	r.chats.mu.Unlock()
	r.open(t)
	r.s.Start(t.Context())
	if a := r.s.State(); a.Agent != "codex" || !a.On {
		t.Errorf("after the start: %+v", a)
	}
	r.open(t)
	if a := r.s.State(); a.Agent != "codex" {
		t.Errorf("the agent wasn't written: %+v", a)
	}
}

// Turning on again with another agent switches the kept chat first,
// then turns it on; the same agent switches nothing.
func TestTurnOnAgainWithAnotherAgent(t *testing.T) {
	r, sw := switching(t)
	off := func() {
		t.Helper()
		if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	off()
	a, err := r.s.Set(t.Context(), true, "claude", "")
	if err != nil || !a.On || a.Agent != "claude" || len(sw.calls()) != 0 {
		t.Fatalf("on again on the same agent: %+v, %v, %d switches", a, err, len(sw.calls()))
	}
	off()
	a, err = r.s.Set(t.Context(), true, "codex", "")
	if err != nil || !a.On || a.Agent != "codex" || a.ChatID != "chat-a1" {
		t.Fatalf("on again on another agent: %+v, %v", a, err)
	}
	if calls := sw.calls(); len(calls) != 1 || calls[0].agent != "codex" || calls[0].chat != "chat-a1" {
		t.Errorf("switches %+v", calls)
	}
	r.chats.mu.Lock()
	started := len(r.chats.started)
	r.chats.mu.Unlock()
	if started != 1 {
		t.Errorf("%d chats started, want the first alone", started)
	}
	// A switch refused leaves the assistant off, on its agent.
	off()
	sw.mu.Lock()
	sw.err = errors.New("the assistant is busy; switch its agent once it's done")
	sw.mu.Unlock()
	if a, err := r.s.Set(t.Context(), true, "claude", ""); err == nil || a.On || a.Agent != "codex" {
		t.Errorf("a refused switch at Turn on: %+v, %v", a, err)
	}
}

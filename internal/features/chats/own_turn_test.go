package chats

import (
	"encoding/json"
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// ownTurnChat is a Claude chat no client shows, whose events a follower
// keeps, after a first turn.
func ownTurnChat(t *testing.T) (*Service, *fakeAgent, *chat, *follower) {
	t.Helper()
	agent, f := &fakeAgent{}, &follower{}
	testcheck.NoErr(t, json.Unmarshal([]byte(`{"sessionId":"s1"}`), &agent.session))
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}},
		Options{Publish: f.event, Viewers: &viewers{shown: map[string]bool{}}})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	turn(t, svc, c, "build it")
	return svc, agent, c, f
}

// ends is the verdicts of the turns that ended in chat's events from the
// n-th on.
func (f *follower) ends(chat string, n int) []model.TurnEnd {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.TurnEnd
	for _, e := range f.events[n:] {
		if e.ChatID == chat && e.Status != nil && e.Status.Ended != model.NotEnded {
			out = append(out, e.Status.Ended)
		}
	}
	return out
}

func (f *follower) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.events)
}

func ownResult() acp.SessionUpdate {
	return acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: &acp.UsageUpdate{Used: 1, Size: 2, Cost: &acp.Cost{Amount: 0.1, Currency: "USD"}}}
}

// The agent's own turn (after a background task) ends with a verdict, as
// Nushi's turns do: "Claude finished" notifies and the chat is marked
// done (ADR 0141); one whose agent quits fails, one stopped is stopped.
func TestTheAgentsOwnTurnEndsWithAVerdict(t *testing.T) {
	svc, agent, c, f := ownTurnChat(t)
	c.mu.Lock()
	c.record.Done = false // the first turn's
	c.mu.Unlock()
	n := f.count()
	send(c, chunk("m2", "The build passed."), ownResult())
	if got := f.ends(c.id, n); len(got) != 1 || got[0] != model.TurnDone {
		t.Errorf("its result: verdicts %v, want one done", got)
	}
	c.mu.Lock()
	done := c.record.Done
	c.mu.Unlock()
	if !done {
		t.Error("not marked done")
	}

	n = f.count()
	send(c, chunk("m3", "Now the tests."))
	_, err := svc.Stop(t.Context(), c.id, false)
	testcheck.NoErr(t, err)
	if got := f.ends(c.id, n); len(got) != 1 || got[0] != model.TurnStopped {
		t.Errorf("stopped: verdicts %v, want one stopped", got)
	}

	n = f.count()
	send(c, chunk("m4", "And the lint."))
	agent.quit()
	eventually(t, c, func() bool { return c.agent == nil })
	if got := f.ends(c.id, n); len(got) != 1 || got[0] != model.TurnFailed {
		t.Errorf("its agent quit: verdicts %v, want one failed", got)
	}
}

// A prompt during the agent's own turn supersedes it: the chat isn't
// working on its own beside the user's turn, and the own turn's result
// neither stops the user's calls' clocks nor ends that turn.
func TestAPromptSupersedesTheAgentsOwnTurn(t *testing.T) {
	svc, agent, c, f := ownTurnChat(t)
	send(c, chunk("m2", "The build passed."))
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "and now?"}, SendIdle))
	send(c, toolCall("t2", "in_progress"))
	n := f.count()
	send(c, ownResult())
	c.mu.Lock()
	own, call := c.ownTurn, *c.itemLocked("t2")
	c.mu.Unlock()
	if own || !call.Ended.IsZero() {
		t.Errorf("own turn %v, the user's call ended at %v", own, call.Ended)
	}
	if got := f.ends(c.id, n); len(got) != 0 {
		t.Errorf("verdicts %v during the user's turn", got)
	}
	agent.release()
	idle(t, c)
}

// plainOwnTurnChat is ownTurnChat with an agent that has no Transcript: any
// usage ends its own turn, and nothing tells that one runs but its updates.
func plainOwnTurnChat(t *testing.T) (*Service, *fakeAgent, *chat, *follower) {
	t.Helper()
	agent, f := &fakeAgent{}, &follower{}
	testcheck.NoErr(t, json.Unmarshal([]byte(`{"sessionId":"s1"}`), &agent.session))
	svc := newService(t, []Kind{{Harness: model.HarnessInfo{Name: "plain"}, Launch: agent.launch}},
		Options{Publish: f.event, Viewers: &viewers{shown: map[string]bool{}}})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	turn(t, svc, c, "build it")
	return svc, agent, c, f
}

// Without a Transcript, a late update after Nushi's turn looks like an own
// turn that nothing ends: when the agent then quits, or is stopped, no turn
// is said to have failed or stopped, as none was known to run.
func TestAnOwnTurnWithoutATranscriptGetsNoVerdict(t *testing.T) {
	for _, how := range []string{"quit", "stop"} {
		t.Run(how, func(t *testing.T) {
			svc, agent, c, f := plainOwnTurnChat(t)
			n := f.count()
			send(c, toolCall("t9", "in_progress"), toolDone("t9")) // a late result
			if how == "quit" {
				agent.quit()
				eventually(t, c, func() bool { return c.agent == nil })
			} else {
				_, err := svc.Stop(t.Context(), c.id, false)
				testcheck.NoErr(t, err)
			}
			if got := f.ends(c.id, n); len(got) != 0 {
				t.Errorf("verdicts %v for a turn not known to run", got)
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.ownTurn {
				t.Error("still working on its own")
			}
		})
	}
}

// Without a Transcript, the usage that ends the agent's own turn stops its
// running calls' clocks, as a turn's end does, though it gives no verdict.
func TestAnOwnTurnsEndStopsItsCallsClocks(t *testing.T) {
	_, _, c, f := plainOwnTurnChat(t)
	send(c, toolCall("t9", "in_progress"))
	n := f.count()
	send(c, ownResult())
	c.mu.Lock()
	own, call := c.ownTurn, *c.itemLocked("t9")
	c.mu.Unlock()
	if own || call.Ended.IsZero() {
		t.Errorf("own turn %v, its call ended at %v", own, call.Ended)
	}
	if got := f.ends(c.id, n); len(got) != 0 {
		t.Errorf("verdicts %v, want none", got)
	}
}

// tellerHarness is an agent that tells its turns (TurnTeller), as Codex.
type tellerHarness struct{ model.HarnessInfo }

func (h tellerHarness) Info() model.HarnessInfo { return h.HarnessInfo }

func (tellerHarness) TurnRuns(m Meta) (runs, told bool) {
	runs, told = m["runs"].(bool)
	return runs, told
}

func tellerChat(t *testing.T) (*Service, *fakeAgent, *chat) {
	t.Helper()
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(`{"sessionId":"s1"}`), &agent.session))
	svc := newService(t, []Kind{{Harness: tellerHarness{model.HarnessInfo{Name: "teller"}}, Launch: agent.launch}}, Options{})
	t.Cleanup(svc.Close)
	return svc, agent, startChat(t, svc, t.TempDir())
}

// says is the agent's word on whether a turn of its runs.
func says(runs bool) acp.SessionUpdate {
	return acp.SessionUpdate{SessionUpdate: "session_info_update", SessionInfoUpdate: &acp.SessionInfoUpdate{Meta: map[string]any{"runs": runs}}}
}

// The word on the next turn of its own can come before the prompt's answer:
// the own turn then starts as Nushi's ends. The word on the prompt's turn,
// which the agent may say ended only after its answer, starts none.
func TestAnAgentsWordDuringAPromptCounts(t *testing.T) {
	for name, tc := range map[string]struct {
		words []acp.SessionUpdate
		own   bool
	}{
		"goes on":              {[]acp.SessionUpdate{says(true), says(false), says(true)}, true},
		"ends":                 {[]acp.SessionUpdate{says(true), says(false)}, false},
		"its end not said yet": {[]acp.SessionUpdate{says(true)}, false},
		"goes on and ends":     {[]acp.SessionUpdate{says(true), says(false), says(true), says(false)}, false},
	} {
		t.Run(name, func(t *testing.T) {
			svc, agent, c := tellerChat(t)
			agent.updates = tc.words
			turn(t, svc, c, "bake until the shelf is full")
			if got := ownTurnOf(c); got != tc.own {
				t.Errorf("own turn %v after the prompt, want %v", got, tc.own)
			}
			send(c, says(false))
			if ownTurnOf(c) {
				t.Error("told it ended: still on its own")
			}
		})
	}
}

// So can its word on a turn it takes up as its session loads: it comes
// before the load's answer. The word of the agent before is not its.
func TestAnAgentsWordDuringAReopenCounts(t *testing.T) {
	for name, tc := range map[string]struct {
		before, loading []acp.SessionUpdate
		own             bool
	}{
		"takes a turn up":         {nil, []acp.SessionUpdate{says(true)}, true},
		"and ends it":             {nil, []acp.SessionUpdate{says(true), says(false)}, false},
		"says nothing":            {nil, nil, false},
		"only the one before":     {[]acp.SessionUpdate{says(true)}, nil, false},
		"idle, the one before on": {[]acp.SessionUpdate{says(true)}, []acp.SessionUpdate{says(false)}, false},
	} {
		for how, reopen := range map[string]func(*Service, string) error{
			"wake": func(s *Service, id string) error {
				c := s.opened(id)
				c.disconnect()
				for _, u := range tc.before { // said as it stopped
					send(c, u)
				}
				return s.Reopen(id)
			},
			"reload": (*Service).Reload,
		} {
			t.Run(name+"/"+how, func(t *testing.T) {
				svc, agent, c := tellerChat(t)
				turn(t, svc, c, "bake until the shelf is full")
				for _, u := range tc.before {
					send(c, u)
				}
				for _, u := range tc.loading {
					agent.replay = append(agent.replay, acp.SessionNotification{SessionID: "s1", Update: u})
				}
				testcheck.NoErr(t, reopen(svc, c.id))
				eventually(t, c, func() bool { return c.agent != nil && !c.sessionOpLocked() })
				if got := ownTurnOf(c); got != tc.own {
					t.Errorf("own turn %v once reopened, want %v", got, tc.own)
				}
			})
		}
	}
}

// An agent that tells its turns works on its own from its word, before
// anything of the turn shows, through a usage report, to its word: Stop
// reaches it all that while. During Nushi's turn its word starts none.
func TestAnAgentsWordStartsAndEndsItsOwnTurn(t *testing.T) {
	svc, agent, c := tellerChat(t)
	agent.updates = []acp.SessionUpdate{says(true), says(false)}
	turn(t, svc, c, "bake until the shelf is full")
	if ownTurnOf(c) {
		t.Fatal("an own turn from the word on Nushi's")
	}
	send(c, says(true))
	if !ownTurnOf(c) || ownNotices(c) != 0 {
		t.Fatalf("told it runs: own turn %v, %d notices before a step shows", ownTurnOf(c), ownNotices(c))
	}
	send(c, chunk("m2", "One more loaf."), ownResult())
	if !ownTurnOf(c) || ownNotices(c) != 1 {
		t.Fatalf("after a usage report: own turn %v, %d notices", ownTurnOf(c), ownNotices(c))
	}
	send(c, says(false))
	if ownTurnOf(c) {
		t.Fatal("told it ended: still on its own")
	}
	send(c, says(true))
	_, err := svc.Stop(t.Context(), c.id, true)
	testcheck.NoErr(t, err)
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if !slices.Contains(agent.wire, "cancel") || ownTurnOf(c) {
		t.Errorf("stopped as it waits on its model: %q reached the agent, own turn %v", agent.wire, ownTurnOf(c))
	}
}

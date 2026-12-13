package chats

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// resumerChat starts a chat of h's, an agent whose moved sessions open
// with session/resume (opencode's shape: no Moves, a SessionMover), with
// the model and mode pickers of claudeSession, sonnet and plan picked,
// and two turns.
func resumerChat(t *testing.T, h *moverHarness) (*Service, *fakeAgent, *chat) {
	t.Helper()
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	var kind Kind
	kind.Harness, kind.Launch = h, agent.launch
	if h != nil {
		kind.Run = func() (model.AgentRun, error) { return model.AgentRun{CLI: "/bin/opencode"}, nil }
	} else {
		kind.Harness = testHarness{Name: "opencode"} // its Harness alone, as the e2e tests run it
	}
	svc := newService(t, []Kind{kind}, Options{Scratch: t.TempDir()})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "model", "sonnet"))
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "mode", "plan"))
	for i, text := range []string{"one", "two"} {
		agent.updates = []acp.SessionUpdate{chunk(fmt.Sprintf("m%d", i+1), "noted "+text)}
		turn(t, svc, c, text)
	}
	agent.mu.Lock()
	agent.set, agent.setIn = nil, nil
	agent.mu.Unlock()
	return svc, agent, c
}

// A session the harness moved that doesn't replay opens in the new folder
// with session/resume, not session/load (whose replay the chat would show
// again) nor the agent's session/fork, and gets the chat's picks and mode
// back; the original is kept as an earlier session, and the next prompt
// goes to the moved one.
func TestAMovedSessionThatDoesntReplayIsResumed(t *testing.T) {
	h := &moverHarness{}
	h.Name = "opencode"
	svc, agent, c := resumerChat(t, h)
	from, before := c.record.Folder, texts(c)
	to := t.TempDir()
	testcheck.NoErr(t, svc.Move(t.Context(), c.id, to, false))
	idle(t, c)
	if got := texts(c); !slices.Equal(got, before) {
		t.Errorf("after the move the transcript is\n%q\nwant\n%q", got, before)
	}
	agent.mu.Lock()
	forks, loads, resumes, set, setIn := agent.forks, slices.Clone(agent.loads), slices.Clone(agent.resumes), slices.Clone(agent.set), slices.Clone(agent.setIn)
	agent.mu.Unlock()
	if forks != 0 || len(loads) != 0 || !slices.Equal(resumes, []string{"moved-1 in " + to}) {
		t.Errorf("ACP forks %d, loads %q, resumes %q", forks, loads, resumes)
	}
	if !slices.Equal(set, []string{`model="sonnet"`, `mode="plan"`}) || slices.ContainsFunc(setIn, func(s acp.SessionID) bool { return s != "moved-1" }) {
		t.Errorf("after the move it set %q on %q", set, setIn)
	}
	h.mu.Lock()
	moves, dropped := slices.Clone(h.moves), h.dropped
	h.mu.Unlock()
	if want := "/bin/opencode s1 " + from + " " + to; !slices.Equal(moves, []string{want}) || dropped != 0 {
		t.Errorf("moves %q, dropped %d", moves, dropped)
	}
	c.mu.Lock()
	rec := c.record
	c.mu.Unlock()
	if rec.Folder != to || rec.SessionID != "moved-1" || !slices.Equal(rec.Earlier, []model.AgentSession{{ID: "s1", Folder: from, Agent: "opencode"}}) || rec.Mode != "plan" || rec.Picks["model"] != "sonnet" {
		t.Errorf("record: folder %s, session %s, earlier %+v, mode %s, picks %v", rec.Folder, rec.SessionID, rec.Earlier, rec.Mode, rec.Picks)
	}
	agent.updates = []acp.SessionUpdate{chunk("m3", "noted three")}
	turn(t, svc, c, "three")
	if in := lastPromptIn(agent); in != "moved-1" {
		t.Errorf("the turn went to %s", in)
	}
}

// An agent without Moves never has its session/fork asked for a move, into
// any folder: opencode's ACP fork forks in place, so a fork "into" a
// worktree of the same repository would succeed and run in the old
// checkout (docs/facts/opencode.md). With a SessionMover the move is the
// harness's; without one (its Harness alone) it is refused.
func TestAMoveNeverForksOverACPWithoutMoves(t *testing.T) {
	for name, h := range map[string]*moverHarness{"its mover": {HarnessInfo: model.HarnessInfo{Name: "opencode"}}, "no mover": nil} {
		t.Run(name, func(t *testing.T) {
			svc, agent, c := resumerChat(t, h)
			from := c.record.Folder
			err := svc.Move(t.Context(), c.id, t.TempDir(), false)
			idle(t, c)
			agent.mu.Lock()
			forks := agent.forks
			agent.mu.Unlock()
			if forks != 0 {
				t.Errorf("the agent's session/fork was asked %d times", forks)
			}
			c.mu.Lock()
			folder := c.record.Folder
			c.mu.Unlock()
			switch {
			case h != nil && err != nil:
				t.Errorf("moved through its mover: %v", err)
			case h == nil && (err == nil || !strings.Contains(err.Error(), "moving this agent's sessions isn't supported") || folder != from):
				t.Errorf("without a mover: %v, folder %s", err, folder)
			}
		})
	}
}

package chats

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// moverHarness is an agent whose harness moves a session itself, outside
// ACP (SessionMover), as omp's does: its ACP session/fork isn't used.
type moverHarness struct {
	model.HarnessInfo
	replays bool  // the moved session opens with session/load
	err     error // the move fails with it

	mu      sync.Mutex
	moves   []string // each move: "<run's CLI> <sid> <from> <to>"
	dropped int      // moves whose copy was dropped
}

func (h *moverHarness) MoveSession(_ context.Context, run model.AgentRun, sid, from, to string) (model.MovedSession, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.moves = append(h.moves, strings.Join([]string{run.CLI, sid, from, to}, " "))
	if h.err != nil {
		return model.MovedSession{}, h.err
	}
	return model.MovedSession{ID: "moved-1", Replays: h.replays, Drop: func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.dropped++
	}}, nil
}

// moverChat starts a chat of h's in a folder of its own, with two turns.
func moverChat(t *testing.T, h *moverHarness, run func() (model.AgentRun, error)) (*Service, *fakeAgent, *chat) {
	t.Helper()
	agent := &fakeAgent{}
	agent.session.SessionID = "s1"
	svc := newService(t, []Kind{{Harness: h, Launch: agent.launch, Run: run}}, Options{Scratch: t.TempDir()})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	for i, text := range []string{"one", "two"} {
		agent.updates = []acp.SessionUpdate{chunk(fmt.Sprintf("m%d", i+1), "noted "+text)}
		turn(t, svc, c, text)
	}
	return svc, agent, c
}

func ompRun() (model.AgentRun, error) { return model.AgentRun{CLI: "/bin/omp"}, nil }

// A chat whose harness moves sessions moves through it, not the agent's
// session/fork: the moved session is opened in the new folder with
// session/load, whose replay isn't shown again (the transcript is the
// conversation already), the original is kept as an earlier session, and
// the next prompt goes to the moved one.
func TestAHarnessMovesTheChatsSession(t *testing.T) {
	h := &moverHarness{replays: true}
	h.Name, h.Moves = "omp", true
	svc, agent, c := moverChat(t, h, ompRun)
	from, before := c.record.Folder, texts(c)
	to := t.TempDir()
	testcheck.NoErr(t, svc.Move(t.Context(), c.id, to, false))
	idle(t, c)
	if got := texts(c); !slices.Equal(got, before) {
		t.Errorf("after the move the transcript is\n%q\nwant\n%q", got, before)
	}
	h.mu.Lock()
	moves, dropped := slices.Clone(h.moves), h.dropped
	h.mu.Unlock()
	agent.mu.Lock()
	forks, loads := agent.forks, slices.Clone(agent.loads)
	agent.mu.Unlock()
	if want := "/bin/omp s1 " + from + " " + to; !slices.Equal(moves, []string{want}) || dropped != 0 || forks != 0 || !slices.Equal(loads, []string{"moved-1 in " + to}) {
		t.Errorf("moves %q, dropped %d, ACP forks %d, loads %q", moves, dropped, forks, loads)
	}
	c.mu.Lock()
	rec := c.record
	c.mu.Unlock()
	if rec.Folder != to || rec.SessionID != "moved-1" || !slices.Equal(rec.Earlier, []model.AgentSession{{ID: "s1", Folder: from, Agent: "omp"}}) {
		t.Errorf("record: folder %s, session %s, earlier %+v", rec.Folder, rec.SessionID, rec.Earlier)
	}
	agent.updates = []acp.SessionUpdate{chunk("m3", "noted three")}
	turn(t, svc, c, "three")
	if got := texts(c); !slices.Equal(got, append(before, "user:three", "agent:noted three")) {
		t.Errorf("after a turn in the new folder: %q", got)
	}
	if in := lastPromptIn(agent); in != "moved-1" {
		t.Errorf("the turn went to %s", in)
	}
}

// A move the harness can't make, or whose moved session won't open, fails
// with a notice saying why: the chat stays in its folder on its session,
// and what the harness made is dropped.
func TestAHarnessMoveThatFailsLeavesTheChat(t *testing.T) {
	cases := map[string]struct {
		h    *moverHarness
		run  func() (model.AgentRun, error)
		load error
		// the agent doesn't advertise session/resume, or its resume fails
		noResume bool
		resume   error
		says     string
		drop     int
	}{
		"the harness refuses": {h: &moverHarness{replays: true, err: errors.New("oh-my-pi names this folder /tmp/x")}, run: ompRun, says: "oh-my-pi names this folder /tmp/x"},
		"the session won't open": {h: &moverHarness{replays: true}, run: ompRun, load: errors.New("ACP session load was cancelled"),
			says: "ACP session load was cancelled", drop: 1},
		"no resume": {h: &moverHarness{}, run: ompRun, noResume: true, says: "the agent can't resume sessions", drop: 1},
		"the resume fails": {h: &moverHarness{}, run: ompRun, resume: errors.New("session ses_2 does not belong to cwd"),
			says: "session ses_2 does not belong to cwd", drop: 1},
		"no CLI": {h: &moverHarness{replays: true}, run: func() (model.AgentRun, error) { return model.AgentRun{}, errors.New("oh-my-pi isn't installed") }, says: "oh-my-pi isn't installed"},
		"no run": {h: &moverHarness{replays: true}, says: "moving this agent's sessions isn't supported here"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tc.h.HarnessInfo = model.HarnessInfo{Name: "omp", Moves: true}
			svc, agent, c := moverChat(t, tc.h, tc.run)
			from, before := c.record.Folder, texts(c)
			agent.mu.Lock()
			agent.loadErr, agent.noResume, agent.resumeErr = tc.load, tc.noResume, tc.resume
			agent.mu.Unlock()
			to := t.TempDir()
			err := svc.Move(t.Context(), c.id, to, false)
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("err %v, want %q", err, tc.says)
			}
			idle(t, c)
			c.mu.Lock()
			rec, sid := c.record, c.sid
			c.mu.Unlock()
			if rec.Folder != from || rec.SessionID != "s1" || sid != "s1" || len(rec.Earlier) != 0 {
				t.Errorf("record: folder %s, session %s (%s), earlier %+v", rec.Folder, rec.SessionID, sid, rec.Earlier)
			}
			got := texts(c)
			if want := append(slices.Clone(before), "notice:Couldn't move the chat to "+to+": "+err.Error()); !slices.Equal(got, want) {
				t.Errorf("transcript\n%q\nwant\n%q", got, want)
			}
			tc.h.mu.Lock()
			dropped := tc.h.dropped
			tc.h.mu.Unlock()
			if dropped != tc.drop {
				t.Errorf("dropped %d, want %d", dropped, tc.drop)
			}
			agent.mu.Lock()
			agent.loadErr, agent.noResume, agent.resumeErr = nil, false, nil
			agent.mu.Unlock()
			turn(t, svc, c, "three") // the old agent still runs the chat
			if in := lastPromptIn(agent); in != "s1" {
				t.Errorf("the turn went to %s", in)
			}
		})
	}
}

// lastPromptIn is the session of the agent's last prompt.
func lastPromptIn(agent *fakeAgent) acp.SessionID {
	agent.mu.Lock()
	defer agent.mu.Unlock()
	return agent.promptIn[len(agent.promptIn)-1]
}

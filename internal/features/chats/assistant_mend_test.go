package chats

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// newMending is the assistant's chat, the assistant on, on a Claude-shaped
// fake agent whose sessions are numbered and whose readiness a test sets,
// with fake rolls, after one turn.
func newMending(t *testing.T) (*Service, *fakeAgent, *chat, *fakeRolls) {
	t.Helper()
	agent := &fakeAgent{numberSessions: true}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch, Ready: agent.ready}}, Options{Sessions: &liveSessions{}})
	t.Cleanup(svc.Close)
	id, err := svc.StartOn(t.Context(), "", t.TempDir(), StartOptions{Assistant: true})
	testcheck.NoErr(t, err)
	c := svc.opened(id)
	rolls := &fakeRolls{svc: svc}
	svc.UseRolls(rolls)
	svc.ShowAssistant(true)
	agent.updates = []acp.SessionUpdate{chunk("a1", "Hello.")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, c)
	agent.updates = nil
	return svc, agent, c, rolls
}

// failReopen puts the chat to sleep and has its next reopen fail with
// err, then sends text, which waits on that reopen.
func failReopen(t *testing.T, svc *Service, agent *fakeAgent, c *chat, err error, text string) {
	t.Helper()
	testcheck.NoErr(t, svc.Sleep(c.id))
	agent.mu.Lock()
	agent.loadErr, agent.resumeErr = err, err
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: text}, SendIdle))
}

func noticeItems(c *chat) []model.Item {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(c.items), func(it model.Item) bool { return it.Kind != model.Notice })
}

// A reopen of the assistant's chat that fails, for a reason a fresh
// session can mend, rolls the chat once: the message that waited on the
// reopen is answered in the new session, and the reopen's notice goes.
func TestAFailedReopenRollsTheAssistantsChat(t *testing.T) {
	svc, agent, c, rolls := newMending(t)
	agent.updates = []acp.SessionUpdate{chunk("a2", "Here.")}
	failReopen(t, svc, agent, c, errors.New("session/load: the session's file can't be read"), "are you there")
	eventually(t, c, func() bool { return !c.mending && len(c.queue) == 0 && c.agent != nil && !c.busyLocked() })
	idle(t, c)
	prompts, _ := agent.texts()
	made, _, in := agent.sessionsMade()
	r := record(t, svc, c.id)
	if !slices.Equal(prompts, []string{"hello", "are you there"}) || made != 2 || in != "s2" || r.SessionID != "s2" {
		t.Errorf("prompts %v, made %d, the last in %s, the chat's %s", prompts, made, in, r.SessionID)
	}
	if !slices.Equal(r.Earlier, []model.AgentSession{{ID: "s1", Folder: r.Folder, Agent: "claude"}}) {
		t.Errorf("earlier %+v", r.Earlier)
	}
	if prepared, restored, rolled := rolls.state(); prepared != 1 || restored != 0 || !slices.Equal(rolled, []error{nil}) {
		t.Errorf("prepared %d, restored %d, rolled %v", prepared, restored, rolled)
	}
	if n := noticeItems(c); len(n) != 0 {
		t.Errorf("notices left: %s", describe(n))
	}
	if got := texts(c); !slices.Equal(got, []string{"user:hello", "agent:Hello.", "user:are you there", "agent:Here."}) {
		t.Errorf("transcript %q", got)
	}
}

// What a fresh session can't mend keeps its notice, and the message its
// queue: an agent not ready, or one that wants signing in.
func TestAReopenNoRollMendsKeepsItsNotice(t *testing.T) {
	for name, tc := range map[string]struct {
		err, notReady error
		status        string
	}{
		"not ready": {errors.New("load failed"), errors.New("claude isn't installed"), model.NoticeNotReady},
		"sign in":   {&acp.Error{Code: acp.ErrorCodeAuthenticationRequired, Message: "Authentication required"}, nil, model.NoticeReopenFailed},
	} {
		t.Run(name, func(t *testing.T) {
			svc, agent, c, rolls := newMending(t)
			agent.mu.Lock()
			agent.notReady = tc.notReady
			agent.mu.Unlock()
			failReopen(t, svc, agent, c, tc.err, "are you there")
			eventually(t, c, func() bool { return c.reopenFailed && !c.busyLocked() })
			c.mu.Lock()
			mending, f, queued := c.mending, c.failureLocked(), len(c.queue)
			c.mu.Unlock()
			if mending || f == nil || f.Status != tc.status || queued != 1 {
				t.Errorf("mending %v, failure %+v, %d queued", mending, f, queued)
			}
			if prepared, _, _ := rolls.state(); prepared != 0 {
				t.Errorf("prepared %d", prepared)
			}
		})
	}
}

// A roll that fails too leaves the reopen's notice and the waiting
// message as a plain failed reopen does, and nothing tries it again.
func TestAFailedMendLeavesTheNotice(t *testing.T) {
	svc, agent, c, rolls := newMending(t)
	agent.mu.Lock()
	agent.newErr = errors.New("the network is down")
	agent.mu.Unlock()
	failReopen(t, svc, agent, c, errors.New("the network is down"), "are you there")
	testcheck.Wait(t, "the roll's end", func() bool { _, _, rolled := rolls.state(); return len(rolled) == 1 })
	eventually(t, c, func() bool { return !c.mending && !c.busyLocked() })
	c.mu.Lock()
	f, queued, failed := c.failureLocked(), len(c.queue), c.reopenFailed
	c.mu.Unlock()
	if f == nil || f.Status != model.NoticeReopenFailed || queued != 1 || !failed {
		t.Errorf("failure %+v, %d queued, reopen failed %v", f, queued, failed)
	}
	if prepared, restored, rolled := rolls.state(); prepared != 1 || restored != 1 || len(rolled) != 1 || rolled[0] == nil {
		t.Errorf("prepared %d, restored %d, rolled %v", prepared, restored, rolled)
	}
	if r := record(t, svc, c.id); r.SessionID != "s1" || len(r.Earlier) != 0 {
		t.Errorf("record %s, earlier %+v", r.SessionID, r.Earlier)
	}
}

// While the assistant is off its chat's failed reopen stays as any
// chat's, and another chat's never rolls.
func TestAFailedReopenRollsOnlyTheShownAssistant(t *testing.T) {
	svc, agent, c, rolls := newMending(t)
	other := startChat(t, svc, t.TempDir())
	turn(t, svc, other, "hi")
	failReopen(t, svc, agent, other, errors.New("load failed"), "again")
	eventually(t, other, func() bool { return other.reopenFailed && !other.busyLocked() && !other.mending })

	svc.ShowAssistant(false)
	failReopen(t, svc, agent, c, errors.New("load failed"), "are you there")
	eventually(t, c, func() bool { return c.reopenFailed && !c.busyLocked() })
	c.mu.Lock()
	mending := c.mending
	c.mu.Unlock()
	if prepared, _, _ := rolls.state(); prepared != 0 || mending {
		t.Errorf("prepared %d, mending %v", prepared, mending)
	}
	if made, _, _ := agent.sessionsMade(); made != 2 { // the assistant's and the other chat's own
		t.Errorf("sessions made %d", made)
	}
}

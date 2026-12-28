package chats

import (
	"cmp"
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

// failedIn are the notices of a failed turn among items.
func failedIn(items []model.Item) []model.Item {
	return slices.DeleteFunc(slices.Clone(items), func(it model.Item) bool { return it.Status != model.NoticeTurnFailed })
}

func promptsSent(t *testing.T, agent *fakeAgent, n int) {
	t.Helper()
	testcheck.Wait(t, "the agent's prompts", func() bool { prompts, _ := agent.texts(); return len(prompts) == n })
}

// A user's prompt whose turn failed before any tool call rolls the
// assistant's chat and goes again, unchanged, to the new session, once;
// the failed turn's notice goes once it has.
func TestAFailedPromptGoesAgainInAFreshSession(t *testing.T) {
	svc, agent, c, rolls := newMending(t)
	agent.mu.Lock()
	agent.gate, agent.turnErr = make(chan struct{}), errors.New("overloaded")
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "plan my day"}, SendIdle))
	promptsSent(t, agent, 2)
	agent.release()
	promptsSent(t, agent, 3)
	agent.mu.Lock()
	agent.turnErr = nil
	agent.mu.Unlock()
	agent.release()
	eventually(t, c, func() bool { return !c.busyLocked() && !c.mending && c.started.IsZero() })
	prompts, _ := agent.texts()
	agent.mu.Lock()
	in := slices.Clone(agent.promptIn)
	agent.mu.Unlock()
	if !slices.Equal(prompts, []string{"hello", "plan my day", "plan my day"}) || !slices.Equal(in, []acp.SessionID{"s1", "s1", "s2"}) {
		t.Errorf("prompts %v in %v", prompts, in)
	}
	if got := texts(c); !slices.Equal(got, []string{"user:hello", "agent:Hello.", "user:plan my day"}) {
		t.Errorf("transcript %q", got)
	}
	if prepared, _, rolled := rolls.state(); prepared != 1 || !slices.Equal(rolled, []error{nil}) {
		t.Errorf("prepared %d, rolled %v", prepared, rolled)
	}
	if r := record(t, svc, c.id); r.SessionID != "s2" {
		t.Errorf("the chat's session %s", r.SessionID)
	}
}

// The prompt goes again once: a second failure leaves its notice, and
// rolls nothing more.
func TestAFailedPromptGoesAgainOnce(t *testing.T) {
	svc, agent, c, rolls := newMending(t)
	agent.mu.Lock()
	agent.turnErr = errors.New("overloaded")
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "plan my day"}, SendIdle))
	promptsSent(t, agent, 3)
	eventually(t, c, func() bool {
		return !c.busyLocked() && !c.mending && len(c.items) > 0 && c.items[len(c.items)-1].Status == model.NoticeTurnFailed
	})
	c.mu.Lock()
	n := failedIn(c.items)
	c.mu.Unlock()
	if len(n) != 1 {
		t.Errorf("notices %s", describe(n))
	}
	if prepared, _, rolled := rolls.state(); prepared != 1 || len(rolled) != 1 {
		t.Errorf("prepared %d, rolled %v", prepared, rolled)
	}
	if made, _, in := agent.sessionsMade(); made != 2 || in != "s2" {
		t.Errorf("made %d, the last prompt in %s", made, in)
	}
}

// What may have acted, or has its own retry, or isn't the shown
// assistant's, or fails for what a fresh session has too, keeps its failed
// turn's notice and goes nowhere again: a turn that made a tool call, a
// schedule's run, the assistant off, a refused key.
func TestAFailedPromptStaysWhenItMayHaveActed(t *testing.T) {
	for name, tc := range map[string]struct {
		updates   []acp.SessionUpdate
		scheduled bool
		hidden    bool
		err       error
	}{
		"a refused key": {err: keyRefusedError{errors.New("no such key")}},
		"a tool call":   {updates: []acp.SessionUpdate{toolCall("t1", "completed")}},
		"a schedule":    {scheduled: true},
		"hidden":        {hidden: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, agent, c, rolls := newMending(t)
			svc.ShowAssistant(!tc.hidden)
			agent.mu.Lock()
			agent.updates, agent.turnErr = tc.updates, cmp.Or(tc.err, errors.New("overloaded"))
			agent.mu.Unlock()
			if tc.scheduled {
				end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
				testcheck.NoErr(t, err)
				if e := scheduledEnd(t, end); e.End != model.TurnFailed {
					t.Errorf("end %+v", e)
				}
			} else {
				testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "plan my day"}, SendIdle))
			}
			eventually(t, c, func() bool { return !c.busyLocked() && c.started.IsZero() && len(failedIn(c.items)) == 1 })
			c.mu.Lock()
			mending := c.mending
			c.mu.Unlock()
			if prepared, _, _ := rolls.state(); prepared != 0 || mending {
				t.Errorf("prepared %d, mending %v", prepared, mending)
			}
			if prompts, _ := agent.texts(); len(prompts) != 2 {
				t.Errorf("prompts %v", prompts)
			}
		})
	}
}

// keyRefusedError says a turn failed over the agent's connection.
type keyRefusedError struct{ error }

func (keyRefusedError) MendedAt() []model.Option { return model.ToConnections() }

// An agent in the daemon's process that has no model picked takes no message
// in a fresh session either.
func TestAPromptWithoutAModelStays(t *testing.T) {
	svc, a, c, _ := insideChat(t)
	rolls := &fakeRolls{svc: svc}
	svc.UseRolls(rolls)
	svc.ShowAssistant(true)
	c.mu.Lock()
	c.record.Assistant = true
	c.config = []model.ConfigOption{{ID: "model", Category: modelCategory, Values: []model.ConfigValue{{Value: "oven/rye-1"}}}}
	c.mu.Unlock()
	a.refuse <- errors.New("no model is picked")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Bake"}, SendIdle))
	eventually(t, c, func() bool { return !c.busyLocked() && len(failedIn(c.items)) == 1 })
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mending {
		t.Error("it goes to a fresh session")
	}
}

// failDuringMend has the assistant's chat fail a reopen, the roll that
// mends it answer the message that waited and then hang in Rolled (the
// assistant slow to hear the roll's end), and "plan my day" fail
// meanwhile. Closing hold ends the roll.
func failDuringMend(t *testing.T) (svc *Service, agent *fakeAgent, c *chat, rolls *fakeRolls, hold chan struct{}) {
	t.Helper()
	svc, agent, c, rolls = newMending(t)
	hold = make(chan struct{})
	rolls.mu.Lock()
	rolls.hold = hold
	rolls.mu.Unlock()
	agent.updates = []acp.SessionUpdate{chunk("a2", "Here.")}
	failReopen(t, svc, agent, c, errors.New("session/load: the session's file can't be read"), "are you there")
	promptsSent(t, agent, 2)
	testcheck.Wait(t, "the first roll's end", func() bool { _, _, rolled := rolls.state(); return len(rolled) == 1 })
	eventually(t, c, func() bool { return c.mending && !c.busyLocked() && c.started.IsZero() })
	agent.mu.Lock()
	agent.updates, agent.turnErr = nil, errors.New("overloaded")
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "plan my day"}, SendIdle))
	eventually(t, c, func() bool { return c.mending && !c.busyLocked() && c.started.IsZero() && len(failedIn(c.items)) == 1 })
	agent.mu.Lock()
	agent.turnErr = nil
	agent.mu.Unlock()
	return svc, agent, c, rolls, hold
}

// sentIn checks the prompts the agent had and the sessions they went to.
func sentIn(t *testing.T, agent *fakeAgent, prompts []string, in []acp.SessionID) {
	t.Helper()
	got, _ := agent.texts()
	agent.mu.Lock()
	gotIn := slices.Clone(agent.promptIn)
	agent.mu.Unlock()
	if !slices.Equal(got, prompts) || !slices.Equal(gotIn, in) {
		t.Errorf("prompts %v in %v", got, gotIn)
	}
}

// A prompt that fails while the roll after an earlier failure still
// runs is mended once that roll ends: the chat rolls again and the
// prompt goes again, unchanged, to the new session, rather than its
// failure being dropped.
func TestAFailureDuringAMendIsMendedAfterIt(t *testing.T) {
	svc, agent, c, rolls, hold := failDuringMend(t)
	close(hold)
	testcheck.Wait(t, "the second roll's end", func() bool { _, _, rolled := rolls.state(); return len(rolled) == 2 })
	promptsSent(t, agent, 4)
	eventually(t, c, func() bool { return !c.busyLocked() && !c.mending && c.started.IsZero() })
	sentIn(t, agent, []string{"hello", "are you there", "plan my day", "plan my day"}, []acp.SessionID{"s1", "s2", "s2", "s3"})
	c.mu.Lock()
	n := failedIn(c.items)
	c.mu.Unlock()
	if len(n) != 0 {
		t.Errorf("failed-turn notices left: %s", describe(n))
	}
	if r := record(t, svc, c.id); r.SessionID != "s3" {
		t.Errorf("the chat's session %s", r.SessionID)
	}
}

// One a later turn followed before the roll ended keeps its notice: the
// chat moved on, so nothing rolls or goes again.
func TestAFailureDuringAMendStaysOnceTheChatMovedOn(t *testing.T) {
	svc, agent, c, rolls, hold := failDuringMend(t)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "never mind"}, SendIdle))
	promptsSent(t, agent, 4)
	eventually(t, c, func() bool { return c.mending && !c.busyLocked() && c.started.IsZero() })
	close(hold)
	eventually(t, c, func() bool { return !c.busyLocked() && !c.mending && c.started.IsZero() })
	sentIn(t, agent, []string{"hello", "are you there", "plan my day", "never mind"}, []acp.SessionID{"s1", "s2", "s2", "s2"})
	c.mu.Lock()
	n := failedIn(c.items)
	c.mu.Unlock()
	if len(n) != 1 {
		t.Errorf("failed-turn notices: %s", describe(n))
	}
	if prepared, _, rolled := rolls.state(); prepared != 1 || len(rolled) != 1 {
		t.Errorf("prepared %d, rolled %v", prepared, rolled)
	}
}

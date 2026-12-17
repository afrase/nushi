package chats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// fakeRolls is the assistant's say over its chat's rolls, as a test sets
// it. Each call first reads the chat's record, which takes the chat's
// lock: a call made under it would never return.
type fakeRolls struct {
	svc *Service

	mu       sync.Mutex
	pending  bool
	prepErr  error
	prepared int
	restored int
	rolled   []error
	asked    []bool // RollFirst's asleep, each time
	// hold, when set, keeps Rolled from returning until it is closed, as
	// a slow write of assistant.json does.
	hold chan struct{}
}

func (r *fakeRolls) probe(chatID string) { _, _ = r.svc.Session(chatID) }

func (r *fakeRolls) RollFirst(chatID string, asleep bool) bool {
	r.probe(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, asleep)
	return r.pending
}

func (r *fakeRolls) PrepareRoll(chatID string) (func(), error) {
	r.probe(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prepared++
	if r.prepErr != nil {
		return nil, r.prepErr
	}
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.restored++
	}, nil
}

func (r *fakeRolls) Rolled(chatID string, err error) {
	r.probe(chatID)
	r.mu.Lock()
	r.rolled = append(r.rolled, err)
	if err == nil {
		r.pending = false
	}
	hold := r.hold
	r.mu.Unlock()
	if hold != nil {
		<-hold
	}
}

func (r *fakeRolls) state() (prepared, restored int, rolled []error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prepared, r.restored, slices.Clone(r.rolled)
}

// newRolling is the assistant's chat on a Claude-shaped fake agent whose
// sessions are numbered, with fake rolls, after one turn.
func newRolling(t *testing.T) (*Service, *fakeAgent, *chat, *fakeRolls) {
	t.Helper()
	agent := &fakeAgent{numberSessions: true}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc, agent, c := newAssistantOn(t, Options{}, agent)
	rolls := &fakeRolls{svc: svc}
	svc.UseRolls(rolls)
	agent.updates = []acp.SessionUpdate{chunk("a1", "Hello.")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, c)
	agent.updates, rolls.asked = nil, nil
	return svc, agent, c, rolls
}

func (f *fakeAgent) sessionsMade() (made int, closed []acp.SessionID, lastPromptIn acp.SessionID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n := len(f.promptIn); n > 0 {
		lastPromptIn = f.promptIn[n-1]
	}
	return f.newSessions, slices.Clone(f.closedSessions), lastPromptIn
}

func record(t *testing.T, svc *Service, id string) model.ChatRecord {
	t.Helper()
	r, err := svc.Session(id)
	testcheck.NoErr(t, err)
	return r
}

func TestARollOpensAFreshSession(t *testing.T) {
	svc, agent, c, rolls := newRolling(t)
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "mode", "plan"))
	testcheck.NoErr(t, svc.SetConfig(t.Context(), c.id, "model", "sonnet"))
	c.mu.Lock()
	before := slices.Clone(c.items)
	c.mu.Unlock()
	testcheck.NoErr(t, svc.Roll(t.Context(), c.id))
	made, closed, _ := agent.sessionsMade()
	r := record(t, svc, c.id)
	if made != 2 || r.SessionID != "s2" || !slices.Equal(closed, []acp.SessionID{"s1"}) {
		t.Errorf("sessions made %d, closed %v, the chat's %s", made, closed, r.SessionID)
	}
	if !slices.Equal(r.Earlier, []model.AgentSession{{ID: "s1", Folder: r.Folder, Agent: "claude"}}) {
		t.Errorf("earlier = %+v", r.Earlier)
	}
	agent.mu.Lock()
	var onNew []string
	for i, sid := range agent.setIn {
		if sid == "s2" {
			onNew = append(onNew, agent.set[i])
		}
	}
	agent.mu.Unlock()
	if !slices.Contains(onNew, `mode="plan"`) || !slices.Contains(onNew, `model="sonnet"`) {
		t.Errorf("set on the fresh session: %v", onNew)
	}
	c.mu.Lock()
	after := slices.Clone(c.items)
	c.mu.Unlock()
	if !slices.EqualFunc(before, after, func(a, b model.Item) bool { return a.ID == b.ID && a.Text == b.Text }) {
		t.Errorf("items before %s, after %s", describe(before), describe(after))
	}
	if prepared, restored, rolled := rolls.state(); prepared != 1 || restored != 0 || len(rolled) != 1 || rolled[0] != nil {
		t.Errorf("prepared %d, restored %d, rolled %v", prepared, restored, rolled)
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "again"}, SendIdle))
	idle(t, c)
	if _, _, in := agent.sessionsMade(); in != "s2" {
		t.Errorf("the next prompt went to %s", in)
	}
}

// A session/new that fails keeps the chat on its session: the home's
// AGENTS.md is put back, the roll stays pending, and the prompt that
// asked for it goes to the old session.
func TestAFailedRollKeepsTheSession(t *testing.T) {
	svc, agent, c, rolls := newRolling(t)
	rolls.pending = true
	agent.newErr = errors.New("signed out")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "again"}, SendIdle))
	idle(t, c)
	r := record(t, svc, c.id)
	if _, _, in := agent.sessionsMade(); in != "s1" || r.SessionID != "s1" || len(r.Earlier) != 0 {
		t.Errorf("prompt in %s, the chat's %s, earlier %+v", in, r.SessionID, r.Earlier)
	}
	if prepared, restored, rolled := rolls.state(); prepared != 1 || restored != 1 || len(rolled) != 1 || rolled[0] == nil {
		t.Errorf("prepared %d, restored %d, rolled %v", prepared, restored, rolled)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.ContainsFunc(c.items, func(it model.Item) bool { return it.Kind == model.Notice }) {
		t.Errorf("a notice: %s", describe(c.items))
	}
}

// A pending roll goes before the user's prompt and a schedule's alike, as
// the assistant says (RollFirst); another chat never rolls.
func TestAPendingRollGoesFirst(t *testing.T) {
	svc, agent, c, rolls := newRolling(t)
	rolls.pending = true
	end, err := svc.PromptScheduled(t.Context(), c.id, "Morning prep", "Look at the calendar.", due)
	testcheck.NoErr(t, err)
	scheduledEnd(t, end)
	idle(t, c)
	if _, _, in := agent.sessionsMade(); in != "s2" {
		t.Errorf("the schedule's prompt went to %s", in)
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "again"}, SendIdle))
	idle(t, c)
	if made, _, in := agent.sessionsMade(); made != 2 || in != "s2" {
		t.Errorf("a roll no longer pending: made %d, prompt in %s", made, in)
	}
	other := startChat(t, svc, t.TempDir())
	rolls.mu.Lock()
	rolls.pending, rolls.asked = true, nil
	rolls.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), other.id, model.Message{Text: "hi"}, SendIdle))
	idle(t, other)
	rolls.mu.Lock()
	defer rolls.mu.Unlock()
	if rolls.asked != nil || len(record(t, svc, other.id).Earlier) != 0 {
		t.Errorf("another chat: asked %v", rolls.asked)
	}
}

// A roll never waits out a running turn: Roll refuses it, and a prompt
// queued with a roll pending returns at once and goes after the turn in
// the same session, the roll left for the next quiet point. Waiting held
// the send, Send now and the scheduler's tick for the whole turn.
func TestARollLeavesARunningTurnAlone(t *testing.T) {
	svc, agent, c, rolls := newRolling(t)
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	eventually(t, c, func() bool { return c.op == opTurn })
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := svc.Roll(ctx, c.id); err == nil || ctx.Err() != nil {
		t.Fatalf("a roll during the turn: %v, waited %v", err, ctx.Err())
	}
	rolls.mu.Lock()
	rolls.pending = true
	rolls.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(ctx, c.id, model.Message{Text: "two"}, SendQueue))
	agent.release()
	eventually(t, c, func() bool { return len(c.queue) == 0 && c.op == opTurn })
	agent.release()
	idle(t, c)
	if made, _, in := agent.sessionsMade(); made != 1 || in != "s1" {
		t.Errorf("made %d, the queued prompt in %s", made, in)
	}
}

// An asleep chat rolls straight to a fresh session: its old one isn't
// replayed first only to be closed. RollFirst hears it slept, and the
// old session goes to Earlier with the transcript kept.
func TestAnAsleepChatRollsWithoutALoad(t *testing.T) {
	svc, agent, c, rolls := newRolling(t)
	testcheck.NoErr(t, svc.Sleep(c.id))
	rolls.pending = true
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "again"}, SendIdle))
	idle(t, c)
	agent.mu.Lock()
	loads := slices.Clone(agent.loads)
	agent.mu.Unlock()
	made, _, in := agent.sessionsMade()
	if len(loads) != 0 || made != 2 || in != "s2" || !slices.Equal(rolls.asked, []bool{true}) {
		t.Errorf("loads %v, made %d, prompt in %s, asked %v", loads, made, in, rolls.asked)
	}
	r := record(t, svc, c.id)
	c.mu.Lock()
	items, asleep := describe(c.items), c.asleep
	c.mu.Unlock()
	if r.SessionID != "s2" || len(r.Earlier) != 1 || r.Earlier[0].ID != "s1" || asleep || !strings.HasPrefix(items, "user:hello") {
		t.Errorf("record %s earlier %+v, asleep %v, items %q", r.SessionID, r.Earlier, asleep, items)
	}
}

// A chat whose session its agent no longer has rolls at once with its
// next prompt, pending or not: nothing else mends it.
func TestAGoneSessionRollsAtOnce(t *testing.T) {
	svc, agent, c, rolls := newRolling(t)
	testcheck.NoErr(t, svc.Sleep(c.id))
	c.mu.Lock()
	c.goneLocked("")
	c.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "again"}, SendIdle))
	idle(t, c)
	made, _, in := agent.sessionsMade()
	r := record(t, svc, c.id)
	if made != 2 || in != "s2" || r.SessionID != "s2" || len(r.Earlier) != 1 {
		t.Errorf("made %d, prompt in %s, record %s earlier %+v", made, in, r.SessionID, r.Earlier)
	}
	if len(rolls.asked) != 0 {
		t.Errorf("asked %v: a gone session rolls without asking", rolls.asked)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessionGone || slices.ContainsFunc(c.items, func(it model.Item) bool { return it.Kind == model.Notice }) {
		t.Errorf("gone %v, items %s", c.sessionGone, describe(c.items))
	}
}

// A turn's end and a prompt at once, with a Rolls that takes its own lock
// as the assistant follows the chat's events: the chats never call it
// under a chat's lock, so nothing waits on the other.
func TestRollsAndTurnEndsTogether(t *testing.T) {
	rolls := &fakeRolls{}
	follow := func(model.Event) { // the assistant's Follow, under its own lock
		rolls.mu.Lock()
		defer rolls.mu.Unlock()
	}
	agent := &fakeAgent{numberSessions: true}
	svc, agent, c := newAssistantOn(t, Options{Publish: follow}, agent)
	rolls.svc = svc
	svc.UseRolls(rolls)
	agent.gate = make(chan struct{})
	for i := range 20 {
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "turn"}, SendIdle))
		rolls.mu.Lock()
		rolls.pending = i%2 == 0
		rolls.mu.Unlock()
		var wg sync.WaitGroup
		wg.Go(agent.release)
		wg.Go(func() {
			testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "next"}, SendQueue))
		})
		wg.Wait()
		eventually(t, c, func() bool { return len(c.queue) == 0 && c.op == opTurn })
		agent.release()
		idle(t, c)
	}
}

// An assistant's chat left asleep by a restart with a side chat kept
// rolls without replaying its old session, and its kept side chat comes
// back beside the new one, as its reopen would have brought it.
func TestAnAsleepChatsKeptSideComesBackAfterTheRoll(t *testing.T) {
	svc, agent, c, side := askedSide(t)
	c.mu.Lock()
	c.record.Assistant = true
	c.storeLocked()
	old := c.sid
	c.mu.Unlock()
	svc.Close()
	svc2 := restartedAt(t, agent, svc, c.id, 2*time.Hour)
	shows(t, svc2, c.id)
	if st := statusOf(t, svc2, c.id); !st.Asleep {
		t.Fatalf("after the restart, status %+v (want asleep)", st)
	}
	agent.mu.Lock()
	agent.loads, agent.numberSessions = nil, true
	agent.mu.Unlock()
	testcheck.NoErr(t, svc2.Roll(t.Context(), c.id))
	p := svc2.opened(c.id)
	idle(t, p)
	got := svc2.opened(side.id)
	if got == nil {
		t.Fatal("the kept side chat isn't back after the roll")
	}
	<-got.loaded
	agent.mu.Lock()
	loads := slices.Clone(agent.loads)
	agent.mu.Unlock()
	if len(loads) != 1 || !strings.HasPrefix(loads[0], side.sid+" in ") {
		t.Errorf("loads %v: only the side chat's, not the old session %s", loads, old)
	}
	if r := record(t, svc2, c.id); r.SessionID == old || len(r.Earlier) != 1 || r.Earlier[0].ID != old {
		t.Errorf("record %s, earlier %+v", r.SessionID, r.Earlier)
	}
	if !slices.Contains(texts(got), "user:Why four each?") {
		t.Errorf("the side chat lacks its conversation: %q", texts(got))
	}
}

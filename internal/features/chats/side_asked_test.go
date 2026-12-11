package chats

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/transcripts"
)

// A side chat asked for (ForkChat, which the app sends while it shows
// none) on a chat that keeps one is that one, back with its conversation,
// never a new, blank fork beside it: after a restart the app shows none
// until the chat's status names it, and that waits for the chat to
// reopen and the side chat to load.

// askedSide is keptSide, asked something there, each fork numbered so a
// second side chat isn't mistaken for the first.
func askedSide(t *testing.T) (*Service, *fakeAgent, *chat, *chat) {
	t.Helper()
	svc, agent, c, _, _ := newCopyingChat(t)
	agent.deletes, agent.numberForks = true, true
	turn(t, svc, c, "How are the loaves counted?")
	id, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	side := svc.opened(id)
	turn(t, svc, side, "Why four each?")
	return svc, agent, c, side
}

// restartedAt is restartedFromSaved with the chat last used ago before
// the new daemon started, its copy on: over an hour leaves it asleep
// (dormant; the side chat's turns don't count as the chat's use).
func restartedAt(t *testing.T, agent *fakeAgent, svc *Service, id string, ago time.Duration) *Service {
	t.Helper()
	var rec *model.ChatRecord
	for _, r := range records(svc) {
		if r.ID == id {
			rec = &r
		}
	}
	if rec == nil {
		t.Fatalf("chat %s isn't in the store", id)
	}
	rec.Updated = time.Now().Add(-ago)
	on := func() bool { return true }
	next := newService(t, []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}},
		Options{Sessions: &memSessions{stored: []model.ChatRecord{*rec}}, Scratch: t.TempDir(), Copies: svc.copies.(*transcripts.Store), CopiesOn: on})
	t.Cleanup(next.Close)
	return next
}

// keptAnswered checks that ForkChat answered id, the kept side chat, open
// alone beside its chat, with its conversation.
func keptAnswered(t *testing.T, svc *Service, kept *chat, id string) {
	t.Helper()
	got := svc.opened(id)
	if got == nil {
		t.Fatalf("ForkChat answered %q, which isn't open", id)
	}
	p := got.parent
	p.mu.Lock()
	sides := slices.Sorted(maps.Keys(p.sides))
	p.mu.Unlock()
	if id != kept.id || len(sides) != 1 {
		t.Errorf("ForkChat answered %q (%q), not the kept %q; the chat's side chats %v", id, texts(got), kept.id, sides)
	}
	if !slices.Contains(texts(got), "user:Why four each?") {
		t.Errorf("the side chat answered lacks its conversation: %q", texts(got))
	}
}

// Asleep after the restart (last used over an hour before it), shown: the
// status names no side chat, and ForkChat wakes the chat and answers the
// kept one once it's back.
func TestASideChatAskedForOnAnAsleepChatIsTheKeptOne(t *testing.T) {
	svc, agent, c, side := askedSide(t)
	svc.Close()
	svc2 := restartedAt(t, agent, svc, c.id, 2*time.Hour)
	shows(t, svc2, c.id)
	if st := statusOf(t, svc2, c.id); !st.Asleep || st.Side != "" {
		t.Fatalf("shown after the restart, status %+v (want asleep, no side chat named)", st)
	}
	id, err := svc2.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	keptAnswered(t, svc2, side, id)
}

// Awake after the restart, ForkChat sent while the chat still reopens:
// it answers once the kept side chat has loaded, and that one.
func TestASideChatAskedForWhileTheChatReopensIsTheKeptOne(t *testing.T) {
	svc, agent, c, side := askedSide(t)
	svc.Close()
	agent.mu.Lock()
	agent.loadGate, agent.entered = make(chan struct{}), make(chan string, 8)
	gate, entered := agent.loadGate, agent.entered
	agent.mu.Unlock()
	svc2 := restartedAt(t, agent, svc, c.id, time.Minute)
	shows(t, svc2, c.id)
	if got := <-entered; got != "load" {
		t.Fatalf("entered %q", got)
	}
	type answer struct {
		id  string
		err error
	}
	done := make(chan answer, 1)
	go func() {
		id, err := svc2.Fork(t.Context(), c.id)
		done <- answer{id, err}
	}()
	gate <- struct{}{} // the chat's own load
	if got := <-entered; got != "load" {
		t.Fatalf("entered %q", got)
	}
	select { // the side chat's load waits at the gate
	case a := <-done:
		t.Fatalf("ForkChat answered %q, %v before the kept side chat loaded", a.id, a.err)
	default:
	}
	close(gate)
	a := <-done
	testcheck.NoErr(t, a.err)
	keptAnswered(t, svc2, side, a.id)
}

// Awake and reopened, ForkChat sent while the kept side chat's load still
// runs (a long replay: the status names it only after).
func TestASideChatAskedForWhileItLoadsIsTheKeptOne(t *testing.T) {
	svc, agent, c, side := askedSide(t)
	svc.Close()
	svc2 := restartedAt(t, agent, svc, c.id, time.Minute)
	agent.mu.Lock()
	agent.loadGate, agent.entered = make(chan struct{}), make(chan string, 8)
	gate, entered := agent.loadGate, agent.entered
	agent.mu.Unlock()
	shows(t, svc2, c.id)
	<-entered
	gate <- struct{}{} // the chat's own load
	<-entered          // the side chat's waits
	c2 := svc2.opened(c.id)
	idle(t, c2)
	if st := statusOf(t, svc2, c.id); st.Side != "" {
		t.Fatalf("status names the side chat before it loaded: %+v", st)
	}
	type answer struct {
		id  string
		err error
	}
	done := make(chan answer, 1)
	go func() {
		id, err := svc2.Fork(t.Context(), c.id)
		done <- answer{id, err}
	}()
	close(gate)
	a := <-done
	testcheck.NoErr(t, a.err)
	keptAnswered(t, svc2, side, a.id)
}

// The kept side chat open already (an app that missed its name): ForkChat
// answers it rather than a second fork.
func TestASideChatAskedForWhileOneIsOpenIsThatOne(t *testing.T) {
	svc, _, c, side := askedSide(t)
	id, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	keptAnswered(t, svc, side, id)
}

// A kept side chat that can't come back as ForkChat asks for it ends as
// its × does, the chat saying so once by the time ForkChat answers, and
// the answer is a new side chat, now the one kept.
func TestASideChatAskedForThatCantComeBack(t *testing.T) {
	svc, agent, c, side := askedSide(t)
	svc.sideIdle(side.id)
	agent.mu.Lock()
	agent.loadErr = errors.New("no conversation found")
	agent.mu.Unlock()
	id, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	if id == side.id {
		t.Fatal("ForkChat answered the side chat that couldn't load")
	}
	c.mu.Lock()
	kept := c.record.Side
	c.mu.Unlock()
	if kept == nil || kept.SessionID != id {
		t.Errorf("the chat keeps %+v, not the new side chat %q", kept, id)
	}
	noticed := slices.DeleteFunc(texts(c), func(s string) bool { return !strings.HasPrefix(s, "notice") })
	if len(noticed) != 1 || !strings.Contains(noticed[0], "couldn't come back") {
		t.Errorf("the chat said %q", noticed)
	}
	archived := slices.ContainsFunc(records(svc), func(r model.ChatRecord) bool { return r.SessionID == side.id && r.Archived })
	if !archived {
		t.Error("the side chat that couldn't come back isn't archived")
	}
}

// The daemon stopping again while the kept side chat loads keeps it as it
// was kept, its picks too, not archived as one that can't come back: the
// next start brings it back with its conversation.
func TestASideChatLoadingAsTheDaemonStopsStaysKept(t *testing.T) {
	svc, agent, c, side := keptSide(t, true)
	svc.Close()
	svc2 := restartedAt(t, agent, svc, c.id, time.Minute)
	agent.mu.Lock()
	agent.loadGate, agent.entered = make(chan struct{}), make(chan string, 8)
	gate, entered := agent.loadGate, agent.entered
	agent.mu.Unlock()
	shows(t, svc2, c.id)
	<-entered
	gate <- struct{}{} // the chat's own load
	<-entered          // the side chat's waits
	svc2.Close()

	var saved *model.ChatRecord
	for _, r := range records(svc2) {
		switch {
		case r.ID == c.id:
			saved = &r
		case r.SessionID == side.id:
			t.Errorf("the side chat is a chat of its own: %+v", r)
		}
	}
	if saved == nil {
		t.Fatal("the chat isn't in the store")
	}
	if k := saved.Side; k == nil || k.SessionID != side.id || k.Empty || slices.Contains(saved.Throwaway, side.id) {
		t.Fatalf("the record doesn't keep the side chat: %+v, throwaway %v", k, saved.Throwaway)
	}
	if want := map[string]string{"model": "sonnet"}; !maps.Equal(saved.SidePicks, want) {
		t.Errorf("the side chat kept picks %v, want %v", saved.SidePicks, want)
	}
	agent.mu.Lock()
	agent.loadGate, agent.entered = nil, nil
	deleted := slices.Clone(agent.deleted)
	agent.mu.Unlock()
	if slices.Contains(deleted, acp.SessionID(side.id)) {
		t.Error("the side chat's session was deleted from the agent's history")
	}

	svc3 := restartedAt(t, agent, svc2, c.id, time.Minute)
	shows(t, svc3, c.id)
	back := shownSide(t, svc3, svc3.opened(c.id))
	if back == nil || back.id != side.id {
		t.Fatalf("the side chat isn't back: %v", back)
	}
	if got := texts(back); !slices.Equal(got, []string{"user:Why four each?"}) {
		t.Errorf("the side chat shows %q, want its own part", got)
	}
}

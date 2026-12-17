package chats

import (
	"context"
	"errors"
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/testcheck"
)

// sendRosa is the item the focus chats here work on.
const (
	sendRosa     = "todo/2026-12-15-send-rosa-sourdough-order.md"
	sendRosaText = "Send Rosa the sourdough order numbers"
)

// newFocusAssistant is the assistant's chat, with a turn, on an agent
// that numbers its sessions and deletes them, set up by setup first.
func newFocusAssistant(t *testing.T, setup func(*fakeAgent)) (*Service, *fakeAgent, *chat) {
	t.Helper()
	agent := &fakeAgent{numberSessions: true, deletes: true}
	if setup != nil {
		setup(agent)
	}
	svc, agent, c := newAssistantOn(t, Options{}, agent)
	agent.updates = []acp.SessionUpdate{chunk("m1", "morning")}
	turn(t, svc, c, "good morning")
	return svc, agent, c
}

// A focus chat is a fresh session of the chat's agent, not a fork: an
// agent that can't fork opens one all the same, and it starts with none
// of the main chat's items, named for its item.
func TestAFocusChatIsAFreshSession(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, func(a *fakeAgent) { a.noFork = true })
	id, err := svc.OpenFocus(t.Context(), c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	if agent.forks != 0 || id != "s2" {
		t.Fatalf("opened %q with %d forks, want the new session s2", id, agent.forks)
	}
	side := svc.opened(id)
	side.mu.Lock()
	r, base, items := side.record, len(side.base), len(side.items)
	side.mu.Unlock()
	if r.Todo != sendRosa || r.Title != "To do: "+sendRosaText || base != 0 || items != 0 {
		t.Errorf("record %+v, %d base items, %d own", r, base, items)
	}
	c.mu.Lock()
	st, kept := c.statusLocked(), c.record.Side
	c.mu.Unlock()
	if st.Side != id || st.SideTodo != sendRosa {
		t.Errorf("status names side %q on %q", st.Side, st.SideTodo)
	}
	if kept == nil || kept.Todo != sendRosa || kept.Title != r.Title {
		t.Errorf("kept %+v", kept)
	}
	agent.updates = []acp.SessionUpdate{chunk("f1", "on it")}
	turn(t, svc, side, "where are the numbers?")
	if got := describe(side.items); got != "user:where are the numbers? agent:f1" {
		t.Errorf("focus chat's transcript %q", got)
	}
}

// One side chat at a time: a focus chat isn't opened beside another
// side chat, and SideNow names the one open with its item.
func TestOneFocusChatAtATime(t *testing.T) {
	svc, _, c := newFocusAssistant(t, nil)
	ctx := t.Context()
	id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	if _, err := svc.OpenFocus(ctx, c.id, "todo/2026-12-15-order-seed-trays.md", "Order seed trays"); !errors.Is(err, errOtherSide) {
		t.Errorf("a second focus chat: %v, want errOtherSide", err)
	}
	got, todo, err := svc.SideNow(ctx, c.id)
	testcheck.NoErr(t, err)
	if got != id || todo != sendRosa {
		t.Errorf("SideNow = %q, %q", got, todo)
	}
	testcheck.NoErr(t, svc.CloseSide(id))
	if got, _, _ := svc.SideNow(ctx, c.id); got != "" {
		t.Errorf("SideNow after the close = %q", got)
	}
	plain, err := svc.Fork(ctx, c.id)
	testcheck.NoErr(t, err)
	if got, todo, _ := svc.SideNow(ctx, c.id); got != plain || todo != "" {
		t.Errorf("a plain side chat named %q, %q", got, todo)
	}
	if _, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText); !errors.Is(err, errOtherSide) {
		t.Errorf("a focus chat beside a side chat: %v", err)
	}
}

// Only the assistant's chat has focus chats.
func TestOnlyTheAssistantHasFocusChats(t *testing.T) {
	svc, _, c := newChat(t, claudeSession, &memModes{})
	if _, err := svc.OpenFocus(context.Background(), c.id, sendRosa, sendRosaText); !errors.Is(err, ErrNotAssistant) {
		t.Errorf("OpenFocus in a project chat: %v", err)
	}
}

// Its × archives a focus chat with its item and title kept; ArchivedFocus
// finds it by its note, and Undo brings it back as the item's focus chat.
func TestAnArchivedFocusChatKeepsItsItem(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	ctx := t.Context()
	id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	agent.updates = []acp.SessionUpdate{chunk("f1", "found them")}
	turn(t, svc, svc.opened(id), "find the numbers")
	archived, err := svc.ArchiveSide(ctx, id)
	testcheck.NoErr(t, err)
	a, err := svc.stored(archived)
	testcheck.NoErr(t, err)
	a.mu.Lock()
	r := a.record
	a.mu.Unlock()
	if r.Todo != sendRosa || r.Title != "To do: "+sendRosaText || r.SideOf == nil || r.SideOf.Base != 0 {
		t.Errorf("archived %+v", r)
	}
	if got := svc.ArchivedFocus(c.id); got[sendRosa] != archived || len(got) != 1 {
		t.Errorf("ArchivedFocus = %v", got)
	}
	back, err := svc.RestoreSide(ctx, archived)
	testcheck.NoErr(t, err)
	side := svc.opened(back)
	side.mu.Lock()
	r, items := side.record, describe(side.items)
	side.mu.Unlock()
	if r.Todo != sendRosa || r.Title != "To do: "+sendRosaText || items != "user:find the numbers agent:f1" {
		t.Errorf("brought back %+v with %q", r, items)
	}
	if got := svc.ArchivedFocus(c.id); len(got) != 0 {
		t.Errorf("ArchivedFocus after Undo = %v", got)
	}
}

// A focus chat kept across a daemon restart comes back as its item's.
func TestAKeptFocusChatComesBackAsItsItems(t *testing.T) {
	agent := &fakeAgent{numberSessions: true}
	sessions := &liveSessions{}
	svc, agent, c := newAssistantOn(t, Options{Sessions: sessions}, agent)
	turn(t, svc, c, "good morning")
	id, err := svc.OpenFocus(t.Context(), c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	svc.Close()
	again := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Sessions: sessions})
	t.Cleanup(again.Close)
	got, todo, err := again.SideNow(t.Context(), c.id)
	testcheck.NoErr(t, err)
	if got != id || todo != sendRosa {
		t.Fatalf("after a restart, side %q on %q", got, todo)
	}
	side := again.opened(got)
	side.mu.Lock()
	defer side.mu.Unlock()
	if side.record.Title != "To do: "+sendRosaText {
		t.Errorf("title %q", side.record.Title)
	}
}

// Before the assistant's chat sleeps for Turn off, its focus chat is
// archived as its x would, not thrown away with the sleep: open, or kept
// and closed for want of a window. Nothing then holds up a switch.
func TestAFocusChatIsArchivedBeforeTheChatSleeps(t *testing.T) {
	for _, idled := range []bool{false, true} {
		svc, agent, c := newFocusAssistant(t, nil)
		ctx := t.Context()
		id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
		testcheck.NoErr(t, err)
		agent.updates = []acp.SessionUpdate{chunk("f1", "found them")}
		turn(t, svc, svc.opened(id), "find the numbers")
		if idled {
			svc.sideIdle(id)
		}
		testcheck.NoErr(t, svc.ArchiveSides(ctx, c.id))
		testcheck.NoErr(t, svc.Sleep(c.id))
		if got := svc.ArchivedFocus(c.id); got[sendRosa] == "" {
			t.Errorf("idled %v: ArchivedFocus = %v", idled, got)
		}
		agent.mu.Lock()
		deleted := slices.Clone(agent.deleted)
		agent.mu.Unlock()
		if slices.Contains(deleted, acp.SessionID(id)) {
			t.Errorf("idled %v: the focus chat's session %s was deleted", idled, id)
		}
		if err := svc.Switchable(c.id); err != nil {
			t.Errorf("idled %v: Switchable = %v", idled, err)
		}
	}
}

package chats

import (
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A focus chat working on its item stays open past the side chats' grace
// with no app following, and is closed, kept, as its turn ends.
func TestAWorkingFocusChatOutlivesTheGrace(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	ctx := t.Context()
	id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	agent.updates, agent.gate = []acp.SessionUpdate{chunk("f1", "working")}, make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(ctx, id, model.Message{Text: "send her the numbers"}, SendIdle))
	svc.closeSides()
	if svc.opened(id) == nil {
		t.Fatal("closed mid-turn")
	}
	agent.release()
	eventually(t, c, func() bool { return c.sides[id] == nil })
	if svc.opened(id) != nil {
		t.Error("still open after its turn")
	}
	c.mu.Lock()
	kept := c.record.Side
	c.mu.Unlock()
	if kept == nil || kept.SessionID != id || kept.Todo != sendRosa {
		t.Errorf("not kept: %+v", kept)
	}
}

// An app that follows again before the turn ends keeps it open.
func TestAFocusChatStaysOpenWhenAnAppComesBack(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	ctx := t.Context()
	id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	agent.updates, agent.gate = []acp.SessionUpdate{chunk("f1", "working")}, make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(ctx, id, model.Message{Text: "send her the numbers"}, SendIdle))
	svc.closeSides()
	svc.Following(1)
	t.Cleanup(func() { svc.Following(-1) })
	agent.release()
	side := svc.opened(id)
	idle(t, side)
	settled := make(chan struct{})
	go func() { svc.work.Wait(); close(settled) }() // what the turn's end set off
	select {
	case <-settled:
	case <-time.After(5 * time.Second):
		t.Fatal("the turn's end didn't settle")
	}
	if svc.opened(id) == nil {
		t.Error("closed though an app follows")
	}
}

// A plain side chat mid-turn is closed at the grace, as before.
func TestAPlainSideChatMidTurnClosesAtTheGrace(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	ctx := t.Context()
	id, err := svc.Fork(ctx, c.id)
	testcheck.NoErr(t, err)
	agent.updates, agent.gate = []acp.SessionUpdate{chunk("f1", "working")}, make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(ctx, id, model.Message{Text: "aside?"}, SendIdle))
	svc.closeSides()
	agent.release()
	if svc.opened(id) != nil {
		t.Error("a plain side chat stayed open mid-turn")
	}
}

// Its × closes a focus chat whose agent can't reopen sessions: there is
// nothing to keep it by, and its item's note holds what it did.
func TestAFocusChatThatCantBeKeptCloses(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, func(a *fakeAgent) { a.noLoad = true })
	ctx := t.Context()
	id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	agent.updates = []acp.SessionUpdate{chunk("f1", "done")}
	turn(t, svc, svc.opened(id), "send them")
	archived, err := svc.ArchiveSide(ctx, id)
	testcheck.NoErr(t, err)
	if archived != "" || svc.opened(id) != nil {
		t.Errorf("archived %q, open %v", archived, svc.opened(id) != nil)
	}
	if got := svc.ArchivedFocus(c.id); len(got) != 0 {
		t.Errorf("ArchivedFocus = %v", got)
	}
}

// A roll of the main chat leaves its focus chat open and answering: its
// session is its own, not the main chat's.
func TestARollLeavesTheFocusChat(t *testing.T) {
	svc, agent, c := newFocusAssistant(t, nil)
	ctx := t.Context()
	id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, svc.Roll(ctx, c.id))
	side := svc.opened(id)
	if side == nil {
		t.Fatal("the roll closed the focus chat")
	}
	agent.updates = []acp.SessionUpdate{chunk("f1", "still here")}
	turn(t, svc, side, "are you there?")
	if got := describe(side.items); got != "user:are you there? agent:f1" {
		t.Errorf("after the roll, %q", got)
	}
}

// Its chat's status names no side chat once a focus chat is closed or
// archived, so the assistant stops following it (a result written to its
// note later is no focus chat's).
func TestTheChatsStatusDropsAClosedFocusChat(t *testing.T) {
	for _, archive := range []bool{false, true} {
		var mu sync.Mutex
		side := map[string]string{}
		publish := func(e model.Event) {
			if e.Status != nil {
				mu.Lock()
				side[e.ChatID] = e.Status.Side
				mu.Unlock()
			}
		}
		svc, agent, c := newAssistantOn(t, Options{Publish: publish}, &fakeAgent{numberSessions: true, deletes: true})
		ctx := t.Context()
		id, err := svc.OpenFocus(ctx, c.id, sendRosa, sendRosaText)
		testcheck.NoErr(t, err)
		agent.updates = []acp.SessionUpdate{chunk("f1", "done")}
		turn(t, svc, svc.opened(id), "send them")
		named := func() string {
			mu.Lock()
			defer mu.Unlock()
			return side[c.id]
		}
		if got := named(); got != id {
			t.Fatalf("archive %v: open, the status names %q, want %q", archive, got, id)
		}
		if archive {
			_, err = svc.ArchiveSide(ctx, id)
		} else {
			err = svc.CloseSide(id)
		}
		testcheck.NoErr(t, err)
		if got := named(); got != "" {
			t.Errorf("archive %v: closed, the status still names %q", archive, got)
		}
	}
}

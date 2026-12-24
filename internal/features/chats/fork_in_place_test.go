package chats

import (
	"context"
	"errors"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A fork shows what its session has: not the notices of the chat's state, a
// message that was never taken, or a turn that runs.
func TestForkInPlace(t *testing.T) {
	svc, a, c := goesBackChat(t)
	id := a.bake(t, svc, c)
	a.tell(insideReply("r2", "Baked."))
	a.tell(model.CallChanged{Item: model.Item{ID: "c3", Kind: model.ToolCall, Text: "Cooling", Status: "completed", Rewindable: true}})
	a.ends <- nil
	idle(t, c)
	a.refuse <- errors.New("not now")
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "More"}, SendIdle))
	idle(t, c)
	first := a.fakeAgent
	a.history = model.HistoryTold{Before: 3, Items: []model.Item{{ID: id, Kind: model.UserMessage, Text: "Bake"}, {ID: "r2", Kind: model.AgentMessage, Text: "Baked."},
		{ID: "c3", Kind: model.ToolCall, Text: "Cooling", Status: "completed"}}}
	side, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	if got := lines(svc.opened(side).items); got != "" {
		t.Errorf("the side chat shows %q", got)
	}
	fork, err := svc.ForkAsChat(t.Context(), c.id, "c3")
	testcheck.NoErr(t, err)
	if got := model.ForkAfter(a.forkMeta); got != "c3" || first == a.fakeAgent {
		t.Errorf("it was forked at %q", got)
	}
	wantShown(t, svc.opened(fork), "U Bake|A Baked.|C Cooling")
	fork, err = svc.ForkAsChat(t.Context(), c.id, "")
	testcheck.NoErr(t, err)
	wantShown(t, svc.opened(fork), "U Bake|A Baked.|C Cooling")
}

// A side chat that comes back shows only its own part of its history, also
// after its session became a new one's.
func TestASideChatsOwnPart(t *testing.T) {
	_, _, c := goesBackChat(t)
	told := model.HistoryTold{Before: 2, Items: []model.Item{{ID: "m1"}, {ID: "r2"}, {ID: "m2"}, {ID: "r4"}}}
	if got := c.sidePartLocked(told); got != 2 {
		t.Errorf("its part begins at %d", got)
	}
	told.Before, c.ownFrom = 4, "m2"
	if got := c.sidePartLocked(told); got != 2 {
		t.Errorf("brought back, its part begins at %d", got)
	}
}

// The agent is asked for a commit message beside the chat.
func TestCommitMessageAsked(t *testing.T) {
	svc, a, c := goesBackChat(t)
	diff := func(context.Context, string) (string, error) { return "+flour", nil }
	if _, err := svc.CommitMessage(t.Context(), c.id, diff); err == nil {
		t.Error("a chat with nothing in it was asked")
	}
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	if got, err := svc.CommitMessage(t.Context(), c.id, diff); err != nil || got != "Add flour" || !c.statusLocked().CanWriteCommit {
		t.Errorf("got %q, %v", got, err)
	}
	if n, _, _ := a.count(); n > 0 {
		t.Errorf("%d sessions were forked", n)
	}
}

// The model hears of a new folder from its agent.
func TestMoveInPlace(t *testing.T) {
	svc, a, c := goesBackChat(t)
	a.bake(t, svc, c)
	a.ends <- nil
	idle(t, c)
	testcheck.NoErr(t, svc.Move(t.Context(), c.id, t.TempDir(), false))
	if c.record.Moved || c.sid == "s1" || shownLines(c) != "U Bake" {
		t.Errorf("moved %v, on %s, shows %q", c.record.Moved, c.sid, shownLines(c))
	}
}

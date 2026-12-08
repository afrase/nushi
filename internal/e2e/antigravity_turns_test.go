package e2e

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// stopAgy stops chat id's turn once match has come, and waits for the
// turn's end: stopped, and the chat idle, its queue free.
func stopAgy(t *testing.T, a *app, id, what string, match func(*nushiv1.Item) bool) {
	t.Helper()
	a.waitFor(what, func(e *nushiv1.EventsResponse) bool { return e.ChatId == id && match(e.GetItem().GetItem()) })
	must(a.c.CancelTurn(context.Background(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: id})))
	if ended := a.waitFor("the stop", turnEnded(id)).GetStatus().GetEnded(); ended != nushiv1.TurnEnd_TURN_END_STOPPED {
		t.Errorf("%s: ended %v", what, ended)
	}
	until(t, "the chat to be idle", func() bool { return !a.get(id).Status.Busy })
}

// A stop while agy runs a command: agy ends the call failed, then answers
// the prompt cancelled with its usage (that order seen four times out of
// four on 1.5.25); a stop mid-stream: the answer has no usage. Either way
// the chat is idle after, and the next message goes.
func TestAntigravityStops(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "antigravity", Folder: t.TempDir()})

	a.send(id, "sleep")
	stopAgy(t, a, id, "the command", func(it *nushiv1.Item) bool {
		return it.GetKind() == nushiv1.ItemKind_ITEM_KIND_TOOL_CALL && it.GetStatus() == "in_progress"
	})
	for _, it := range a.get(id).Items {
		if it.Kind == nushiv1.ItemKind_ITEM_KIND_TOOL_CALL &&
			(it.Status != "failed" || it.Text != "Command was terminated by signal or canceled.\n\nNo output from the command.") {
			t.Errorf("the stopped command: %q %s", it.Text, it.Status)
		}
	}
	a.say(id, "one")
	if got := lastItem(a.get(id)); got.Text != "You said: one" {
		t.Errorf("after the command's stop: %q", got.Text)
	}

	a.send(id, "slow")
	stopAgy(t, a, id, "the stream", func(it *nushiv1.Item) bool {
		return it.GetKind() == nushiv1.ItemKind_ITEM_KIND_AGENT_MESSAGE && it.GetText() == "Starting"
	})
	a.say(id, "two")
	if got := lastItem(a.get(id)); got.Text != "You said: two" {
		t.Errorf("after the stream's stop: %q", got.Text)
	}
}

// A daemon command (IsDaemon) ends agy's turn at once and its call is
// left in_progress for ever, the command running on: the chat shows it
// running, and idle. After a restart the reopened chat shows it failed,
// as a call a reopen finds unfinished, though the command may still run
// (it outlives agy): what agy's own replay of it says wasn't seen.
func TestAntigravityDaemonCommand(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "antigravity", Folder: t.TempDir()})
	a.say(id, "daemon")
	want := "USER_MESSAGE:daemon:\nTOOL_CALL::in_progress\nAGENT_MESSAGE:Serving.:"
	if snap := a.get(id); transcript(snap.Items) != want || snap.Status.Busy {
		t.Errorf("after the turn (busy %v):\n%s\nwant:\n%s", snap.Status.Busy, transcript(snap.Items), want)
	}
	a = d.reopen(t)
	until(t, "the chat to settle", func() bool { return !a.get(id).Status.Busy })
	want = "USER_MESSAGE:daemon:\nTOOL_CALL::failed\nAGENT_MESSAGE:Serving.:"
	if got := transcript(a.get(id).Items); got != want {
		t.Errorf("after a reopen:\n%s\nwant:\n%s", got, want)
	}
}

// The Sessions list of a kind any of whose processes lists every session
// (agy, whose session/list ignores cwd) asks a chat's running agy rather
// than start one: a new agy picks up the conversations others left
// unfinished, another chat's running turn included (agy's issue 1872).
// With none running, it starts one, as for other agents.
func TestAntigravityListsThroughARunningChat(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "antigravity", Folder: t.TempDir()})
	a.say(id, "hello")
	list := func() *nushiv1.ListAgentSessionsResponse {
		return must(a.c.ListAgentSessions(t.Context(), connect.NewRequest(&nushiv1.ListAgentSessionsRequest{Agent: "antigravity"})))
	}
	started := d.sent.started()
	if got := list(); !got.CanList || d.sent.started() != started {
		t.Errorf("with a chat running: %v, %d agents started", got, d.sent.started()-started)
	}
	must(a.c.SleepChat(t.Context(), connect.NewRequest(&nushiv1.SleepChatRequest{ChatId: id})))
	if got := list(); !got.CanList || d.sent.started() != started+1 {
		t.Errorf("with none running: %v, %d agents started", got, d.sent.started()-started)
	}
}

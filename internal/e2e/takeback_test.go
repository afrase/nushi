package e2e

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// A Stop that takes back a message sent while Claude's Monitor watched in
// the background takes it out of the agent's history in place: the
// message comes back, leaves the chat and the agent's session, which keeps
// its id, with no notice; the watch runs on, and Claude's answer to its end
// lands on the chat; a restarted daemon shows the chat without it.
func TestStopTakesBackInPlaceWhileAWatchRuns(t *testing.T) {
	history := &acptest.History{}
	d := startDaemon(t, t.TempDir(), history)
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "claude-fake", Folder: t.TempDir()})
	a.say(id, "monitor the build")
	sid := a.get(id).Chat.SessionId

	a.send(id, "wait for it")
	a.waitFor("the message", func(e *nushiv1.EventsResponse) bool {
		return e.ChatId == id && e.GetItem().GetItem().GetText() == "wait for it"
	})
	stopped := must(a.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: id, TakeBack: true})))
	if stopped.GetMessage().GetText() != "wait for it" {
		t.Fatalf("taken back: %+v", stopped.GetMessage())
	}
	got := a.get(id)
	if items := transcript(got.Items); strings.Contains(items, "wait for it") || strings.Contains(items, "NOTICE") {
		t.Errorf("the chat after the take-back:\n%s", items)
	}
	if got.Chat.SessionId != sid {
		t.Errorf("session %s, was %s", got.Chat.SessionId, sid)
	}
	if kept := history.Kept(sid); strings.Contains(kept, "wait for it") || !strings.Contains(kept, "Watching the build.") {
		t.Errorf("the agent's history:\n%s", kept)
	}

	for _, what := range []string{"watch to end", "answer to give"} {
		if !history.EndBackground(sid) {
			t.Fatal("the fake agent had no " + what)
		}
	}
	a.waitFor("Claude's answer to the watch's end", func(e *nushiv1.EventsResponse) bool {
		return e.ChatId == id && e.GetItem().GetItem().GetText() == "The build is done."
	})

	b := d.reopen(t)
	if items := transcript(b.settled(id).Items); strings.Contains(items, "wait for it") || !strings.Contains(items, "Watching the build.") {
		t.Errorf("the chat after a restart:\n%s", items)
	}
}

// A Stop that came before Claude's Go agent wrote the message to claude
// takes it back too: claude never had it, so the agent gives it back with
// nothing cut. The message comes back and leaves the chat, the session
// keeps its id (no fork), with no notice, and the message before it stays.
func TestStopTakesBackAMessageClaudeNeverGot(t *testing.T) {
	history := &acptest.History{}
	d := startDaemon(t, t.TempDir(), history)
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "claude-fake", Folder: t.TempDir()})
	a.say(id, "hello")
	sid := a.get(id).Chat.SessionId

	a.send(id, "an unsent thought")
	a.waitFor("the message", func(e *nushiv1.EventsResponse) bool {
		return e.ChatId == id && e.GetItem().GetItem().GetText() == "an unsent thought"
	})
	stopped := must(a.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: id, TakeBack: true})))
	if stopped.GetMessage().GetText() != "an unsent thought" {
		t.Fatalf("taken back: %+v", stopped.GetMessage())
	}
	got := a.get(id)
	if items := transcript(got.Items); strings.Contains(items, "unsent") || strings.Contains(items, "NOTICE") || !strings.Contains(items, "You said: hello") {
		t.Errorf("the chat after the take-back:\n%s", items)
	}
	if got.Chat.SessionId != sid {
		t.Errorf("session %s, was %s", got.Chat.SessionId, sid)
	}
	if kept := history.Kept(sid); strings.Contains(kept, "unsent") || !strings.Contains(kept, "hello") {
		t.Errorf("the agent's history:\n%s", kept)
	}
}

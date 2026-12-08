package e2e

import (
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

func TestAChatOutlivesItsAgent(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	quit := func(e *nushiv1.EventsResponse) bool {
		it := e.GetItem().GetItem()
		return it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE && strings.Contains(it.GetText(), "agent quit")
	}
	replied := func(text string) {
		t.Helper()
		a.waitFor("the reply to "+text, func(e *nushiv1.EventsResponse) bool {
			return e.GetItem().GetAppend() && e.GetItem().GetItem().GetText() == text
		})
		a.waitFor("the end of the turn", turnEnded(id))
	}

	// Mid-turn, while a permission prompt waits.
	a.send(id, "ask permission")
	a.waitFor("the permission prompt", pendingPermission)
	d.kill()
	a.waitFor("the notice", quit)
	// Not turnEnded: the turn's end can come before the notice, and then the
	// status that follows the notice is the idle one.
	a.waitFor("the chat to go idle", idle)
	a.send(id, "hello") // reopens the session, then goes
	replied("hello")

	// Between turns.
	d.kill()
	a.waitFor("the notice", quit)
	a.send(id, "again")
	replied("again")

	got := transcript(a.get(id).Items)
	want := `USER_MESSAGE:ask permission:
TOOL_CALL::failed
PERMISSION::cancelled
NOTICE:The agent quit unexpectedly. Your next message reopens the chat.:error
USER_MESSAGE:hello:
AGENT_MESSAGE:You said: hello:
NOTICE:The agent quit unexpectedly. Your next message reopens the chat.:error
USER_MESSAGE:again:
AGENT_MESSAGE:You said: again:`
	if got != want {
		t.Errorf("transcript:\n%s\nwant:\n%s", got, want)
	}
}

// An Ante chat whose host dies under Ante's bridge, mid-turn and between
// turns: the bridge ends, the chat says its agent quit, and the next
// message reopens the session (session/load, on a new bridge and host)
// and gets its answer. Before, the bridge lived on with no session, and
// every later message failed as "no open session" until a restart.
func TestAnAnteChatOutlivesItsHost(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := a.start(&nushiv1.StartChatRequest{Agent: "ante", Folder: t.TempDir()})
	quit := func(e *nushiv1.EventsResponse) bool {
		it := e.GetItem().GetItem()
		return e.ChatId == id && it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE && strings.Contains(it.GetText(), "agent quit")
	}

	// Mid-turn, while a permission prompt waits.
	a.send(id, "please write")
	a.waitFor("the permission prompt", pendingPermission)
	d.dieHosts()
	a.waitFor("the notice", quit)
	a.waitFor("the chat to go idle", idle)
	a.say(id, "hello") // reopens the session, then goes

	// Between turns.
	d.dieHosts()
	a.waitFor("the notice", quit)
	a.say(id, "again")

	got := transcript(a.get(id).Items)
	for _, want := range []string{"AGENT_MESSAGE:You said: hello", "AGENT_MESSAGE:You said: again"} {
		if !strings.Contains(got, want) {
			t.Errorf("transcript lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "NOTICE:The agent quit unexpectedly"); n != 2 {
		t.Errorf("%d quit notices, want 2:\n%s", n, got)
	}
}

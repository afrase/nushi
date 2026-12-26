//go:build unix

package e2e

import (
	"fmt"
	"strings"
	"testing"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// noticed says one of the chat's notices reads text.
func (a *app) noticed(id, text string) bool {
	for _, it := range a.get(id).Items {
		if it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE && it.GetText() == text {
			return true
		}
	}
	return false
}

// A tidy-up through the tools server: chats_archive archives the quiet
// chats it names and leaves the one that works, each app hears of it, and
// the chats can be read and brought back, asleep, with no session loaded.
func TestAChatTidiesUp(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	from := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(from, "Shop tidy")
	labels, session := asleepChat(t, a, t.TempDir())
	busy := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(busy, "Count the loaves")
	a.send(busy, "wait")
	a.waitFor("the turn", func(e *nushiv1.EventsResponse) bool { return e.ChatId == busy && e.GetStatus().GetBusy() })
	key := keyOf(d, from)
	if listed := string(listTools(t, d, key)["chats_archive"]); !strings.Contains(listed, `"annotations":{"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`) {
		t.Errorf("listed as %s", listed)
	}

	text, failed := callTool(t, d, key, "chats_archive", map[string]any{"ids": []string{labels, busy, "nobody"}})
	if want := fmt.Sprintf(`{"changed":[{"id":%q,"title":"one","unread":true}],"left":[{"id":%q,"title":"Count the loaves","why":"it is working"},{"id":"nobody","why":"no chat has this id: chats_list lists them"}]}`, labels, busy); failed || text != want {
		t.Fatalf("chats_archive: %q, failed %v; want %s", text, failed, want)
	}
	a.waitFor("the archived chat", func(e *nushiv1.EventsResponse) bool { return e.ChatId == labels && e.GetChat().GetArchived() })
	if !a.noticed(labels, "Archived by “Shop tidy”.") || a.get(busy).Chat.Archived {
		t.Errorf("it shows %v; the busy one is archived: %v", transcript(a.get(labels).Items), a.get(busy).Chat.Archived)
	}
	if text, failed = callTool(t, d, key, "chat_send", map[string]any{"id": labels, "text": "Hello"}); !failed || !strings.Contains(text, "Bring it back first with chats_archive, archived false.") {
		t.Errorf("a message to it: %q, failed %v", text, failed)
	}

	loads := len(d.sent.loaded())
	text, failed = callTool(t, d, key, "chats_archive", map[string]any{"ids": []string{labels}, "archived": false})
	if want := fmt.Sprintf(`{"changed":[{"id":%q,"title":"one"}]}`, labels); failed || text != want {
		t.Fatalf("brought back: %q, failed %v", text, failed)
	}
	if got := a.get(labels); got.Chat.Archived || !got.Status.Asleep || len(d.sent.loaded()) != loads {
		t.Errorf("back it is archived %v, asleep %v, %d sessions loaded", got.Chat.Archived, got.Status.Asleep, len(d.sent.loaded())-loads)
	}
	a.say(labels, "two")
	if n := len(d.history.Prompts(session)); n != 2 {
		t.Errorf("its session has %d prompts", n)
	}

	text, failed = callTool(t, d, key, "chats_archive", map[string]any{"ids": []string{busy}, "stop": true})
	if failed || !a.get(busy).Chat.Archived {
		t.Errorf("with stop: %q, failed %v", text, failed)
	}
}

// A chat whose agent archives it in its turn, which goes on to its last word:
// the chat is archived once that is said, and says so.
func TestAChatArchivesItselfAtTheEnd(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Hello.")}, fake.Reply{toNushi("chats_archive", `{}`)}, fake.Reply{fake.Text("All tidy, goodbye.")})
	b.say(b.id, "Hello")
	b.send(b.id, "Tidy up, then archive this chat")
	until(t, "the line", func() bool { return b.noticed(b.id, "Archived by its agent as the turn ended.") })
	got := b.get(b.id)
	if text := transcript(got.Items); !got.Chat.Archived || !strings.Contains(text, "All tidy, goodbye.") {
		t.Errorf("archived %v, it shows\n%s", got.Chat.Archived, text)
	}
	if row := b.find(b.id, "chats_archive"); row.Status != "completed" || !strings.Contains(row.Text, `"later":true`) {
		t.Errorf("its row is %v", row)
	}
}

//go:build unix

package e2e

import (
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/tools"
)

// Through the tools server a chat stops another's turn and puts it on another
// model and effort, in one call: the chat's next turn runs on them, and each
// app sees its pin and color. A model it isn't offered is refused with those
// it is.
func TestAChatChangesAnother(t *testing.T) {
	hold := make(chan struct{})
	defer close(hold)
	b := newBakery(t, fake.Reply{fake.Text("Kneaded."), fake.Silence(hold)}, fake.Reply{fake.Text("Baked.")})
	b.server.SetModels(fake.Model{ID: "rye-1", Name: "Rye", Adaptive: true, Efforts: []string{"low", "high"}}, fake.Model{ID: "oat-1", Name: "Oat", Adaptive: true, Efforts: []string{"low", "high"}})
	must(b.c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"})))
	from := b.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	b.say(from, "Shop tidy")
	b.send(b.id, "Knead it")
	b.sees("Kneaded.")

	key := b.d.tools.Key(tools.Grant{Chat: from, Agent: "fake"})
	change := func(args map[string]any) (string, bool) {
		args["ids"] = []string{b.id}
		return callTool(t, b.d, key, "chats_update", args)
	}
	text, failed := change(map[string]any{"stop": true, "pinned": true, "color": "amber", "model": "Oat", "effort": "high"})
	if want := fmt.Sprintf(`{"changed":[{"id":%q,"title":"Knead it","was":{"pinned":false,"color":"none","model":"oven/rye-1","effort":"default"}}]}`, b.id); failed || text != want {
		t.Fatalf("chats_update: %s, failed %v; want %s", text, failed, want)
	}
	if got := b.get(b.id); got.Status.Busy || got.Chat.Pin == 0 || got.Chat.Color != "amber" || !b.noticed(b.id, "Stopped by “Shop tidy”.") {
		t.Errorf("then the chat is %v, %v:\n%s", got.Chat, got.Status, transcript(got.Items))
	}
	b.say(b.id, "Bake it")
	if sent := b.model(); !strings.Contains(sent, `"model":"oat-1"`) || !strings.Contains(sent, `"effort":"high"`) {
		t.Errorf("the model got %s", sent)
	}
	if text, failed := callTool(t, b.d, key, "agents_list", map[string]any{"agent": "deshi"}); failed || text != `{"agent":"Deshi","models":[{"id":"oven/rye-1","name":"Rye"},{"id":"oven/oat-1","name":"Oat"}]}` {
		t.Errorf("agents_list: %s, failed %v", text, failed)
	}
	if text, failed = change(map[string]any{"model": "bran"}); !failed || !strings.HasPrefix(text, "Nothing was changed. “Knead it”: Deshi doesn't offer that model. It offers: oven/") {
		t.Errorf("a model it isn't offered: %s, failed %v", text, failed)
	}
}

// A chat puts itself on another model, which Deshi takes only between turns: the
// change waits for the turn's end, and the next turn runs on it.
func TestAChatChangesItsOwnModel(t *testing.T) {
	b := newBakery(t, fake.Reply{toNushi("chats_update", `{"model":"Oat","effort":"high"}`)}, fake.Reply{fake.Text("Done.")}, fake.Reply{fake.Text("Baked.")})
	b.server.SetModels(fake.Model{ID: "rye-1", Name: "Rye", Adaptive: true, Efforts: []string{"low", "high"}}, fake.Model{ID: "oat-1", Name: "Oat", Adaptive: true, Efforts: []string{"low", "high"}})
	must(b.c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"})))
	b.say(b.id, "Put yourself on Oat at high effort")
	if row := b.find(b.id, "chats_update"); row.Status != "completed" || !strings.Contains(row.Text, `"later":true`) {
		t.Errorf("its row is %v", row)
	}
	b.say(b.id, "Bake it")
	if sent := b.model(); !strings.Contains(sent, `"model":"oat-1"`) || !strings.Contains(sent, `"effort":"high"`) {
		t.Errorf("the model got %s", sent)
	}
}

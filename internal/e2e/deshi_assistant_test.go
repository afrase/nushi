//go:build unix

package e2e

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/tools"
)

// A refused key says nothing against the assistant's session: the chat keeps
// it, with all that was said, and the message isn't sent again by itself.
func TestTheAssistantKeepsDeshisSessionWithARefusedKey(t *testing.T) {
	refusal := fake.HTTPError{Status: 401, Body: `{"type":"error","error":{"type":"authentication_error","message":"no such key"}}`}
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")}, refusal, refusal, // twice: the key goes as a bearer token too
		fake.Reply{fake.Text("Baked.")})
	as := turnOnIn(t, b.d, "deshi")
	as.a.say(as.chat, "Knead it")
	session := as.session()
	as.a.say(as.chat, "Bake it")
	if last := b.find(as.chat, "The turn failed"); !strings.Contains(last.Text, "refused the key") {
		t.Errorf("the failure is %v", last)
	}
	as.a.say(as.chat, "Try now")
	if sent := b.model(); !strings.Contains(sent, "Knead it") || strings.Count(sent, "Bake it") != 1 {
		t.Errorf("the model got %s", sent)
	}
	if got := as.session(); got != session || len(as.earlier()) != 0 {
		t.Errorf("the session is %s, was %s, earlier %v", got, session, as.earlier())
	}
}

// Where nobody is there to pick a model, no chat of deshi's starts without
// one: not another chat's, which hears what there is, nor the assistant's.
func TestNobodyStartsDeshiWithoutAModel(t *testing.T) {
	deshiHome(t, fake.Reply{fake.Text("Baked.")}, fake.Reply{fake.Text("Two loaves.")})
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	key := d.tools.Key(tools.Grant{Chat: a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()}), Agent: "fake"})
	ask := map[string]any{"text": "Bake", "title": "Rye", "agent": "Deshi"}
	const want = "No chat was started: no model is picked for Deshi. Name one as model. It offers: oven/rye-1 (Rye)."
	if text, failed := callTool(t, d, key, "chat_new", ask); !failed || text != want {
		t.Errorf("chat_new: %q, failed %v", text, failed)
	}
	turnOn := connect.NewRequest(&nushiv1.SetAssistantRequest{On: true, Agent: "deshi"})
	if r, err := a.c.SetAssistant(t.Context(), turnOn); err == nil || !strings.Contains(err.Error(), "no model is picked") {
		t.Errorf("the assistant: %v, %v", r, err)
	}
	if l := must(a.c.ListChats(t.Context(), connect.NewRequest(&nushiv1.ListChatsRequest{}))).Chats; len(l) != 1 {
		t.Errorf("the chats are %v", l)
	}

	ask["model"] = "oven/rye-1"
	if text, failed := callTool(t, d, key, "chat_new", ask); failed || !strings.Contains(text, `"model":"oven/rye-1"`) {
		t.Errorf("chat_new on a model: %q, failed %v", text, failed)
	}
	deshiChat(a, t.TempDir()) // someone picks one, which is remembered
	as := turnOnIn(t, d, "deshi")
	as.a.say(as.chat, "How many?")
	as.answered("loaves")
}

//go:build unix

package e2e

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// Deshi as someone meets it, from no connection at all to none again: one is
// added and its model picked, a chat runs a command, is made shorter, goes
// back and forward, is forked and goes on after a restart. Without its
// connection it says so, and the same one brings it back.
func TestDeshiFromNoConnectionToNone(t *testing.T) {
	server := fake.New(
		fake.Reply{fake.Text("I look."), fake.Command{Command: "echo rye"}},
		fake.Reply{fake.Text("There is rye.")},
		fake.Reply{fake.Text("There is rye in the bakery.")}, // the summary
		fake.Reply{fake.Text("Two loaves.")},
		fake.Reply{fake.Text("The fork bakes.")},
		fake.Reply{fake.Text("Three loaves.")},
		fake.Reply{fake.Text("Baked again.")})
	server.SetModels(fake.Model{ID: "rye-1", Name: "Rye", Window: 200_000, Output: 8000})
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	t.Cleanup(func() {
		for _, v := range server.Violations() {
			t.Errorf("the model server found: %s", v)
		}
	})
	t.Setenv("DESHI_HOME", filepath.Join(t.TempDir(), "deshi"))
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	b := &bakery{app: open(t, d), d: d, server: server, folder: t.TempDir()}
	ctx := t.Context()
	const add = "Settings › Model providers"

	if _, err := b.c.StartChat(ctx, connect.NewRequest(&nushiv1.StartChatRequest{Agent: "deshi", Folder: b.folder})); err == nil || !strings.Contains(err.Error(), add) {
		t.Errorf("without a connection: %v", err)
	}
	b.connect(web.URL)
	b.id = deshiChat(b.app, b.folder)
	b.say(b.id, "Which flour is here?")
	b.compact("/compact", 5)
	short := transcript(b.get(b.id).Items)
	if !strings.Contains(short, "rye\n```:completed\nAGENT_MESSAGE:There is rye.:\nNOTICE:There is rye in the bakery.") {
		t.Errorf("shorter, it shows\n%s", short)
	}

	b.say(b.id, "How much?")
	if m := b.rewind("How much?"); m.GetText() != "How much?" {
		t.Errorf("it gave back %v", m)
	}
	b.shows(b.id, short, rewoundLine)
	b.rewind("Rewound")
	undone := short + "\nUSER_MESSAGE:How much?:\nAGENT_MESSAGE:Two loaves.:\nNOTICE:Rewind undone:rewound"
	b.shows(b.id, undone)

	fork := must(b.c.ForkAsChat(ctx, connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: b.id}))).ChatId
	b.say(fork, "Bake it")
	b.shows(fork, undone, "USER_MESSAGE:Bake it:", "AGENT_MESSAGE:The fork bakes.:")
	b.reopen(b.id)
	b.say(b.id, "And tomorrow?")
	if sent := b.model(); !strings.Contains(sent, "rye in the bakery") || !strings.Contains(sent, "Two loaves.") || strings.Contains(sent, "Bake it") {
		t.Errorf("the model got %s", sent)
	}
	tomorrow := undone + "\nUSER_MESSAGE:And tomorrow?:\nAGENT_MESSAGE:Three loaves.:"
	b.shows(b.id, tomorrow)

	must(b.c.DeleteConnection(ctx, connect.NewRequest(&nushiv1.DeleteConnectionRequest{Name: "oven"})))
	leads := func(why, status string) {
		t.Helper()
		b.sees(why)
		if it := b.find(b.id, why); it.Status != status || len(it.Options) != 1 || it.Options[0].Id != "connections" || !strings.Contains(it.Text, `the connection "oven" is gone`) {
			t.Errorf("without its connection: %v", it)
		}
	}
	b.send(b.id, "/compact")
	leads("Couldn't compact", "error")
	b.send(b.id, "Bake again")
	leads("The turn failed", "turn_failed")
	b.app = b.d.reopen(t)
	b.sees(add)
	if it := b.find(b.id, add); it.Status != "not_ready" {
		t.Errorf("with none at all: %v", it)
	}

	// The app lists the agents after a change, and shows the chat again.
	b.connect(web.URL)
	must(b.c.ListAgents(ctx, connect.NewRequest(&nushiv1.ListAgentsRequest{Remembered: true})))
	must(b.c.ReopenChat(ctx, connect.NewRequest(&nushiv1.ReopenChatRequest{ChatId: b.id})))
	until(t, "the chat to be back", func() bool { return len(b.get(b.id).Config) > 0 })
	must(b.c.ContinueTurn(ctx, connect.NewRequest(&nushiv1.ContinueTurnRequest{ChatId: b.id})))
	b.sees("Baked again.")
	got := transcript(b.get(b.id).Items)
	if !strings.HasPrefix(got, tomorrow) || !strings.HasSuffix(got, "USER_MESSAGE:Bake again:\nAGENT_MESSAGE:Baked again.:") || strings.Contains(got, add) {
		t.Errorf("back, it shows\n%s", got)
	}
}

// connect adds the connection oven to the server at address, and tests it.
func (b *bakery) connect(address string) {
	b.t.Helper()
	must(b.c.SaveConnection(b.t.Context(), connect.NewRequest(&nushiv1.SaveConnectionRequest{Add: true,
		Connection: &nushiv1.Connection{Name: "oven", Api: "messages", BaseUrl: address, KeyEnv: "BAKERY_KEY"}})))
	if r := must(b.c.TestConnection(b.t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"}))); r.Models != 1 || r.Problem != "" {
		b.t.Errorf("the test says %v", r)
	}
}

// A summary that failed over the key leads both ways, to the connections and
// to doing without the model, also after a restart and an undone rewind.
func TestDeshiCompactsWithARefusedKey(t *testing.T) {
	refusal := fake.HTTPError{Status: 401, Body: `{"type":"error","error":{"type":"authentication_error","message":"no such key"}}`}
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")}, refusal, refusal) // twice: the key goes in the other header too
	b.say(b.id, "Knead it")
	b.compact("/compact", 3)
	leads := func() {
		t.Helper()
		if it := b.find(b.id, "The turn failed"); !it.TooLong || len(it.Options) != 1 || it.Options[0].Id != "connections" {
			t.Errorf("the failure is %v", it)
		}
	}
	leads()
	b.shows(b.id, transcript(b.get(b.id).Items))
	leads()
	b.rewind("Knead it")
	b.rewind("Rewound")
	leads()
	must(b.c.CompactWithoutModel(t.Context(), connect.NewRequest(&nushiv1.CompactWithoutModelRequest{ChatId: b.id})))
	b.until(5)
	if it := b.find(b.id, "Compacted"); !strings.HasPrefix(it.Title, "Compacted here without the model, ") {
		t.Errorf("the line is %v", it)
	}
}

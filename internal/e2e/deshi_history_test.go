//go:build unix

package e2e

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

const rewoundLine = "NOTICE:Rewound. Files are not changed back:rewound"

// bakery is a daemon with one chat of deshi's, checked again after a restart.
type bakery struct {
	*app

	d      *daemon
	server *fake.Server
	id     string
	folder string
}

func newBakery(t *testing.T, script ...fake.Step) *bakery {
	t.Helper()
	server := deshiHome(t, script...)
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	b := &bakery{app: open(t, d), d: d, server: server, folder: t.TempDir()}
	b.id = deshiChat(b.app, b.folder)
	return b
}

// shows says what chat id shows, now and after the daemon starts again.
func (b *bakery) shows(id string, want ...string) {
	b.t.Helper()
	text := strings.Join(want, "\n")
	settled := func() bool { return !b.get(id).Status.Busy }
	until(b.t, "the chat to settle", settled)
	if got := transcript(b.get(id).Items); got != text {
		b.t.Errorf("it shows\n%s\nwant\n%s", got, text)
	}
	was := b.items(id)
	b.reopen(id)
	if got := b.items(id); got != was {
		b.t.Errorf("after a restart it shows\n%s\nwas\n%s", got, was)
	}
}

// items is every field of the chat's items.
func (b *bakery) items(id string) string {
	b.t.Helper()
	var out []string
	for _, it := range b.get(id).Items {
		j, err := protojson.Marshal(it)
		testcheck.NoErr(b.t, err)
		out = append(out, strings.ReplaceAll(string(j), " ", ""))
	}
	return strings.Join(out, "\n")
}

// compact sends text, which is no message of the chat's, and waits until it
// has n items.
func (b *bakery) compact(text string, n int) {
	b.t.Helper()
	b.send(b.id, text)
	b.until(n)
}

func (b *bakery) until(n int) {
	b.t.Helper()
	until(b.t, "the chat to be shorter", func() bool {
		c := b.get(b.id)
		return len(c.Items) == n && !c.Status.Busy && c.Items[n-1].Status != "compacting"
	})
}

// find is the last item whose text or title has text.
func (b *bakery) find(id, text string) *nushiv1.Item {
	b.t.Helper()
	for _, it := range slices.Backward(b.get(id).Items) {
		if strings.Contains(it.Text+it.Title, text) {
			return it
		}
	}
	b.t.Fatalf("no item has %q", text)
	return nil
}

func (b *bakery) rewind(text string) *nushiv1.QueuedMessage {
	b.t.Helper()
	it := b.find(b.id, text)
	if !it.Rewindable {
		b.t.Fatalf("it can't go back to %v", it)
	}
	return must(b.c.RewindChat(b.t.Context(), connect.NewRequest(&nushiv1.RewindChatRequest{ChatId: b.id, ItemId: it.Id}))).Message
}

// model is what the model was last sent.
func (b *bakery) model() string {
	all := modelRequests(b.server)
	return string(all[len(all)-1].Body)
}

// A chat goes back to a step and to before a message, and forward again by
// the line that says so; the model has what is shown.
func TestDeshiRewinds(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Text("I knead."), fake.Command{Command: "echo dough"}},
		fake.Reply{fake.Text("Kneaded.")},
		fake.Reply{fake.Text("Shaped.")},
		fake.Reply{fake.Text("Baked instead.")})
	b.say(b.id, "Knead it")
	b.say(b.id, "Shape it")
	kneaded := []string{"USER_MESSAGE:Knead it:", "AGENT_MESSAGE:I knead.:", "TOOL_CALL:```\ndough\n```:completed"}
	if m := b.rewind("Shape it"); m.GetText() != "Shape it" {
		t.Errorf("it gave back %v", m)
	}
	first := append(slices.Clone(kneaded), "AGENT_MESSAGE:Kneaded.:", rewoundLine)
	b.shows(b.id, first...)
	if m := b.rewind("Rewound"); m != nil {
		t.Errorf("undoing it gave back %v", m)
	}
	b.shows(b.id, append(slices.Clone(first[:4]), "USER_MESSAGE:Shape it:", "AGENT_MESSAGE:Shaped.:", "NOTICE:Rewind undone:rewound")...)
	if m := b.rewind("dough"); m != nil {
		t.Errorf("a step gave back %v", m)
	}
	b.shows(b.id, append(slices.Clone(kneaded), rewoundLine)...)
	b.say(b.id, "Bake it")
	if sent := b.model(); strings.Contains(sent, "Shape it") || strings.Contains(sent, "Kneaded.") || !strings.Contains(sent, "I knead.") {
		t.Errorf("the model got %s", sent)
	}
	b.shows(b.id, append(slices.Clone(kneaded), rewoundLine, "USER_MESSAGE:Bake it:", "AGENT_MESSAGE:Baked instead.:")...)
}

// A Stop before a reply gives the message back and takes it from the chat.
func TestDeshiTakesAMessageBack(t *testing.T) {
	hold := make(chan struct{})
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")}, fake.Reply{fake.Silence(hold), fake.Text("never")})
	b.say(b.id, "Knead it")
	b.send(b.id, "Burn it")
	until(t, "the request", func() bool { return len(modelRequests(b.server)) == 2 })
	r := must(b.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: b.id, TakeBack: true})))
	close(hold)
	if r.Message.GetText() != "Burn it" {
		t.Errorf("it gave back %v", r.Message)
	}
	b.shows(b.id, "USER_MESSAGE:Knead it:", "AGENT_MESSAGE:Kneaded.:", rewoundLine)
}

// /compact sums the chat up. What is too long for that goes without the
// model.
func TestDeshiCompacts(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Text("Kneaded.")},
		fake.Reply{fake.Text("The dough is kneaded.")},
		fake.HTTPError{Status: 400, Body: `{"type":"error","error":{"type":"invalid_request_error","message":"too much dough"}}`},
		fake.Reply{fake.Text("Baked.")})
	b.say(b.id, "Knead it")
	if !slices.ContainsFunc(b.get(b.id).Commands, func(c *nushiv1.Command) bool { return c.Name == "compact" }) {
		t.Errorf("its commands are %v", b.get(b.id).Commands)
	}
	b.compact("/compact keep the flour", 3)
	if !strings.Contains(b.model(), "keep the flour") {
		t.Errorf("the model got %s", b.model())
	}
	line := b.find(b.id, "The dough is kneaded.")
	if !strings.HasPrefix(line.Title, "Compacted here, ") {
		t.Errorf("the line is %v", line)
	}
	summed := []string{"USER_MESSAGE:Knead it:", "AGENT_MESSAGE:Kneaded.:", "NOTICE:" + line.Text + ":summary"}
	b.shows(b.id, summed...)
	if u := b.get(b.id).Usage; u.GetContextUsed() == 0 {
		t.Errorf("the usage is %v", u)
	}
	b.compact("/compact", 4)
	failed := b.find(b.id, "The turn failed")
	if !failed.TooLong {
		t.Errorf("the failure is %v", failed)
	}
	b.shows(b.id, append(slices.Clone(summed), "NOTICE:"+failed.Text+":turn_failed")...)
	must(b.c.CompactWithoutModel(t.Context(), connect.NewRequest(&nushiv1.CompactWithoutModelRequest{ChatId: b.id})))
	b.until(5)
	if it := b.find(b.id, "Compacted"); !strings.HasPrefix(it.Title, "Compacted here without the model, ") {
		t.Errorf("the line is %v", it)
	}
	b.say(b.id, "Bake it")
	if sent := b.model(); !strings.Contains(sent, "Bake it") {
		t.Errorf("the model got %s", sent)
	}
	items := b.get(b.id).Items
	b.shows(b.id, transcript(items))
}

// Fork chat, Fork from here, a side chat and a move each have the chat up to
// there, and go on by themselves.
func TestDeshiForks(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Text("I knead."), fake.Command{Command: "echo dough"}},
		fake.Reply{fake.Text("Kneaded.")},
		fake.Reply{fake.Text("The fork bakes.")},
		fake.Reply{fake.Text("An aside.")},
		fake.Reply{fake.Text("In the new shop.")})
	ctx := t.Context()
	b.say(b.id, "Knead it")
	step := []string{"USER_MESSAGE:Knead it:", "AGENT_MESSAGE:I knead.:", "TOOL_CALL:```\ndough\n```:completed"}
	all := append(slices.Clone(step), "AGENT_MESSAGE:Kneaded.:")

	fork := must(b.c.ForkAsChat(ctx, connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: b.id}))).ChatId
	b.shows(fork, all...)
	b.say(fork, "Bake it")
	b.shows(fork, append(slices.Clone(all), "USER_MESSAGE:Bake it:", "AGENT_MESSAGE:The fork bakes.:")...)

	at := b.find(b.id, "dough")
	if !at.Forkable {
		t.Errorf("it can't be forked at %v", at)
	}
	b.shows(must(b.c.ForkAsChat(ctx, connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: b.id, ItemId: at.Id}))).ChatId, step...)

	side := must(b.c.ForkChat(ctx, connect.NewRequest(&nushiv1.ForkChatRequest{ChatId: b.id}))).ChatId
	b.say(side, "By the way")
	aside := []string{"USER_MESSAGE:By the way:", "AGENT_MESSAGE:An aside.:"}
	if got := transcript(b.get(side).Items); got != strings.Join(aside, "\n") {
		t.Errorf("the side chat shows\n%s", got)
	}
	b.app = b.d.reopen(t)
	must(b.c.GetChat(ctx, connect.NewRequest(&nushiv1.GetChatRequest{ChatId: b.id})))
	until(t, "the side chat to be back", func() bool { return b.get(b.id).Status.SideChat == side })
	if got := transcript(b.get(side).Items); got != strings.Join(aside, "\n") {
		t.Errorf("back, the side chat shows\n%s", got)
	}
	// An archive keeps it too, over a restart.
	must(b.c.ArchiveChat(ctx, connect.NewRequest(&nushiv1.ArchiveChatRequest{ChatId: b.id, Archived: true})))
	b.app = b.d.reopen(t)
	must(b.c.ArchiveChat(ctx, connect.NewRequest(&nushiv1.ArchiveChatRequest{ChatId: b.id})))
	until(t, "the side chat to be back from the archive", func() bool { return b.get(b.id).Status.SideChat == side })
	if got := transcript(b.get(side).Items); got != strings.Join(aside, "\n") {
		t.Errorf("back from the archive, the side chat shows\n%s", got)
	}
	kept := must(b.c.KeepSideChat(ctx, connect.NewRequest(&nushiv1.KeepSideChatRequest{ChatId: side}))).ChatId
	b.shows(kept, append(slices.Clone(all), aside...)...)

	folder := t.TempDir()
	must(b.c.MoveChat(ctx, connect.NewRequest(&nushiv1.MoveChatRequest{ChatId: b.id, Folder: folder})))
	b.shows(b.id, all...)
	b.say(b.id, "Where are you?")
	if sent := b.model(); !strings.Contains(sent, folder) || strings.Contains(sent, "nushi-moved") {
		t.Errorf("the model got %s", sent)
	}
	b.shows(b.id, append(slices.Clone(all), "USER_MESSAGE:Where are you?:", "AGENT_MESSAGE:In the new shop.:")...)
}

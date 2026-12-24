//go:build unix

package deshi

import (
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// fork makes a chat of chat sid and gives it as its history tells it.
func (g *garden) fork(a *Agent, sid acp.SessionID, at string) (acp.SessionID, model.HistoryTold) {
	g.t.Helper()
	made, err := a.ForkSession(g.t.Context(), &acp.ForkSessionRequest{SessionID: sid, Cwd: g.t.TempDir(), Meta: model.ForkAfterMeta(at)})
	testcheck.NoErr(g.t, err)
	g.follow(made.SessionID) // the other may be at work
	_, err = a.LoadSession(g.t.Context(), &acp.LoadSessionRequest{SessionID: made.SessionID})
	testcheck.NoErr(g.t, err)
	told, _ := g.all()[0].(model.HistoryTold)
	return made.SessionID, told
}

// A fork has the chat's items under the same ids, up to where it was made,
// also from another Agent, while a turn runs, and of a chat that isn't open.
func TestFork(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Text("I dig."), fake.Command{Command: "echo soil"}},
		fake.Reply{fake.Text("Dug.")},
		fake.Reply{fake.Text("In the fork.")},
		fake.Reply{fake.Text("I wait."), fake.Command{Command: "sleep 60"}})
	sid := g.chat()
	if _, err := g.ask(sid, "m-1", "Dig"); err != nil {
		t.Fatal(err)
	}
	_, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(t, err)
	was, soil := g.items(), g.find("echo soil")

	first := g.Agent
	g.open() // the new chat's own
	id, told := g.fork(g.Agent, sid, "")
	if testcheck.JSON(t, told.Items) != testcheck.JSON(t, was) || told.Before != len(was) {
		t.Errorf("the fork has %s, %d of the chat's", testcheck.JSON(t, told.Items), told.Before)
	}
	if _, err := g.ask(id, "m-2", "And now?"); err != nil {
		t.Fatal(err)
	}
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: id})
	testcheck.NoErr(t, err)
	g.want("U Dig|A I dig.|C echo soil|A Dug.|U And now?|A In the fork.")

	_, told = g.fork(first, sid, soil)
	g.want("U Dig|A I dig.|C echo soil")
	if told.Before != 3 {
		t.Errorf("%d are of the chat's", told.Before)
	}

	g.clear()
	wait, err := first.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-3", "Wait")})
	testcheck.NoErr(t, err)
	g.until("the command", func(e model.AgentEvent) bool { return call(e).Title == "sleep 60" })
	running := g.find("sleep 60")
	g.fork(g.Agent, sid, "")
	g.want("U Dig|A I dig.|C echo soil|A Dug.")
	if _, err := first.ForkSession(t.Context(), &acp.ForkSessionRequest{SessionID: sid, Cwd: g.folder, Meta: model.ForkAfterMeta(running)}); err == nil {
		t.Error("a chat was forked in the middle of a step")
	}
	testcheck.NoErr(t, first.Cancel(t.Context(), &acp.CancelNotification{SessionID: sid}))
	_, err = wait(t.Context())
	testcheck.NoErr(t, err)

	testcheck.NoErr(t, first.Stop(30*time.Second))
	g.fork(g.Agent, sid, "")
	g.want("U Dig|A I dig.|C echo soil|A Dug.|U Wait|A I wait.|C sleep 60|N ")
}

// A question's answer leaves nothing in the chat.
func TestAsk(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Tulips.")}, fake.Reply{fake.Text("Plant tulips")})
	sid := g.chat()
	if _, err := g.ask(sid, "m-1", "What do I plant?"); err != nil {
		t.Fatal(err)
	}
	g.clear()
	text, err := g.Ask(t.Context(), sid, "Write a commit message")
	if err != nil || text != "Plant tulips" {
		t.Errorf("got %q, %v", text, err)
	}
	if e := g.all(); len(e) > 0 {
		t.Errorf("the chat was told %+v", e)
	}
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(t, err)
	g.want("U What do I plant?|A Tulips.")
}

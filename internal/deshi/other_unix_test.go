//go:build unix

package deshi

import (
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// theirs opens a chat in another program.
func (g *garden) theirs(sid acp.SessionID) (*harness.Harness, *harness.Session) {
	g.t.Helper()
	other, err := harness.New(harness.Config{Home: Home(), Env: func(string) []string { return environ() }, Program: "The deshi CLI"})
	testcheck.NoErr(g.t, err)
	chat, err := other.Open(g.t.Context(), string(sid))
	testcheck.NoErr(g.t, err)
	return other, chat
}

// reload opens the chat again, as after a restart.
func (g *garden) reload(sid acp.SessionID) {
	g.t.Helper()
	g.clear()
	g.open()
	_, err := g.LoadSession(g.t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(g.t, err)
}

func (g *garden) texts() []string {
	var out []string
	for _, it := range g.items() {
		out = append(out, it.Text)
	}
	return out
}

// A turn of another program's that was running when the chat was opened is
// shown whole once it is over, with what was sent into it, before what Nushi
// sends next.
func TestOpenedDuringAnotherProgramsTurn(t *testing.T) {
	hold := make(chan struct{})
	g := newGarden(t, fake.Reply{fake.Text("One")}, fake.Reply{fake.Text("Two"), fake.Silence(hold)}, fake.Reply{fake.Text("Two and a half")},
		fake.Reply{fake.Text("Three")})
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "Count")
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, g.Stop(stopLimit))
	other, chat := g.theirs(sid)
	testcheck.NoErr(t, chat.Send(t.Context(), harness.Prompt{Text: "Go on"}))
	g.reload(sid)
	time.AfterFunc(100*time.Millisecond, func() { close(hold) }) // the message waits for the reply's end
	if taken, err := chat.Steer(t.Context(), harness.Prompt{Text: "By halves"}); err != nil {
		t.Fatal(err)
	} else if !taken { // a slow computer: it is shown the same
		testcheck.NoErr(t, chat.Send(t.Context(), harness.Prompt{Text: "By halves"}))
	}
	testcheck.Wait(t, "the chat to be free", func() bool { return g.Free(t.Context(), sid) == nil })
	testcheck.NoErr(t, other.Close(t.Context()))
	_, err = g.ask(sid, "m-2", "And then?")
	testcheck.NoErr(t, err)
	// Nushi's own message is left to the chat, unless the history had it.
	got := slices.DeleteFunc(g.texts(), func(s string) bool { return s == "And then?" })
	if want := []string{"Count", "One", "Go on", "Two", "By halves", "Two and a half", "Three"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A command that another program left running isn't shown as running, since
// Nushi can't stop it and doesn't hear of its end until it next has the
// chat. Then the row says how it ended.
func TestAnotherProgramsBackgroundCommand(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("One")}, fake.Reply{fake.Command{Command: "sleep 50", Wait: 1}}, fake.Reply{fake.Text("It sleeps.")})
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "Count")
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, g.Stop(stopLimit))
	other, chat := g.theirs(sid)
	defer other.Close(t.Context()) //nolint:errcheck // for a test that fails
	testcheck.NoErr(t, chat.Send(t.Context(), harness.Prompt{Text: "Sleep"}))
	testcheck.Wait(t, "the end of their turn", func() bool { return chat.SetOptions(t.Context(), chat.Options()) == nil })
	g.reload(sid)
	state := func() model.RunState {
		for _, it := range g.items() {
			if it.BackgroundCommand != nil {
				return it.BackgroundCommand.State
			}
		}
		return ""
	}
	if got := state(); got != model.RunStarted {
		t.Errorf("it is %q", got)
	}
	if len(g.CommandProcesses()) != 0 {
		t.Error("counted another program's command from the history")
	}
	testcheck.NoErr(t, other.Close(t.Context()))
	testcheck.Wait(t, "the chat to be free", func() bool { return g.Free(t.Context(), sid) == nil })
	g.until("its end", func(e model.AgentEvent) bool {
		bg := call(e).BackgroundCommand
		return bg != nil && bg.State == model.RunStopped
	})
}

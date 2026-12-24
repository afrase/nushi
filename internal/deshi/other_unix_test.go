//go:build unix

package deshi

import (
	"testing"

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
	testcheck.NoErr(t, other.Close(t.Context()))
	testcheck.Wait(t, "the chat to be free", func() bool { return g.Free(t.Context(), sid) == nil })
	g.until("its end", func(e model.AgentEvent) bool {
		bg := call(e).BackgroundCommand
		return bg != nil && bg.State == model.RunStopped
	})
}

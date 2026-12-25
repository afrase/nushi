//go:build unix

package e2e

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// The app chooses the API of a provider, or Automatic. With that, a chat goes
// on over the one it had, and when the server lacks it over the next, with a line
// that says so. When the API that was chosen isn't there, the failed turn leads to
// the providers. Each is the same after a restart.
func TestDeshiFindsTheAPI(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")}, fake.Reply{fake.Text("Shaped.")})
	b.server.SetModels(fake.Model{ID: "rye-1", Silent: true})
	b.server.SetAPIs("chat/completions")
	oven := func() *nushiv1.Connection {
		return must(b.c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{}))).Connections[0]
	}
	choose := func(api string) {
		t.Helper()
		c := oven()
		c.Api = api
		_, err := b.c.SaveConnection(t.Context(), connect.NewRequest(&nushiv1.SaveConnectionRequest{Connection: c, ChoosesApis: true}))
		testcheck.NoErr(t, err)
		if r := must(b.c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"}))); r.Problem != "" {
			t.Fatal(r.Problem)
		}
	}
	choose("")
	if c := oven(); c.Api != "" || len(c.Listed) != 1 || c.Listed[0].Id != "rye-1" {
		t.Errorf("the automatic provider is %v", c)
	}
	b.say(b.id, "Knead it")
	shown := []string{"USER_MESSAGE:Knead it:", "NOTICE:Retried 2 times:retried", "AGENT_MESSAGE:Kneaded.:",
		"NOTICE:The server doesn't take rye-1 over Messages. The model is asked over Chat Completions from now on.:agent_notice"}
	b.shows(b.id, shown...)

	b.say(b.id, "Shape it")
	shown = append(shown, "USER_MESSAGE:Shape it:", "AGENT_MESSAGE:Shaped.:")
	b.shows(b.id, shown...)

	choose("responses")
	if c := oven(); c.Api != "responses" {
		t.Errorf("the chosen API is %q", c.Api)
	}
	b.send(b.id, "Bake it")
	b.sees("You chose Responses for it. Choose another API or Automatic under Model providers.")
	until(t, "the end of the turn", func() bool { return !b.get(b.id).Status.Busy })
	was := b.items(b.id)
	if items := b.get(b.id).Items; !strings.Contains(was, `"id":"connections"`) || len(items) != 9 || items[8].Status != "turn_failed" {
		t.Errorf("it shows %s", was)
	}
	if b.reopen(b.id); b.items(b.id) != was {
		t.Errorf("after a restart it shows\n%s\nwas\n%s", b.items(b.id), was)
	}
}

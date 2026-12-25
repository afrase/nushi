//go:build unix

package e2e

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// effort is the chat's effort, with one that waits, and those it is offered;
// "" when it has no such option.
func (b *bakery) effort() string {
	b.t.Helper()
	options := b.get(b.id).Config
	i := slices.IndexFunc(options, func(o *nushiv1.ConfigOption) bool { return o.Id == "effort" })
	if i < 0 {
		return ""
	}
	out := []string{options[i].Current + ">" + options[i].Pending + ":"}
	for _, v := range options[i].Values {
		out = append(out, v.Value)
	}
	return strings.Join(out, " ")
}

func (b *bakery) wantEffort(want string) {
	b.t.Helper()
	if got := b.effort(); got != want {
		b.t.Errorf("the effort is %q, want %q", got, want)
	}
}

// Of a model that the server's list only names the efforts are offered that the
// user says it takes, and a pick reaches the model. One that it refuses goes back to the server's
// default, with a line that says so and stays after a restart. What is picked
// meanwhile counts afterwards. A model that the list gives no efforts has no
// such option.
func TestDeshiEffortsTheServerDoesNotList(t *testing.T) {
	hold := make(chan struct{})
	b := newBakery(t,
		fake.Reply{fake.Text("Kneaded.")},
		fake.Reply{fake.Text("Shaped.")},
		fake.Reply{fake.Text("Baked."), fake.Silence(hold)},
		fake.Reply{fake.Text("Sold.")})
	b.server.SetModels(fake.Model{ID: "oat-1", Adaptive: true, Efforts: []string{"low", "high"}, Silent: true}, fake.Model{ID: "bran-1"})
	saysOfOven(t, func(c *deshi.Connection) {
		c.Models = map[string]deshi.Said{"oat-1": {Efforts: []string{"low", "medium", "high", "xhigh", "max"}}}
	})
	if r := must(b.c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"}))); r.Models != 2 || r.Problem != "" {
		t.Fatalf("the test says %v", r)
	}
	sent := func(effort string) {
		t.Helper()
		if body := b.model(); strings.Contains(body, `"effort"`) != (effort != "") || !strings.Contains(body, effort) {
			t.Errorf("the model got %s, want the effort %q", body, effort)
		}
	}
	b.pick(b.id, "model", "oven/oat-1")
	b.wantEffort("default>: default low medium high xhigh max")
	b.pick(b.id, "effort", "high")
	b.say(b.id, "Knead it")
	sent(`"effort":"high"`)

	b.pick(b.id, "effort", "xhigh")
	b.say(b.id, "Shape it")
	sent("")
	if n := len(modelRequests(b.server)); n != 3 { // the refused one too
		t.Errorf("%d requests", n)
	}
	b.wantEffort("default>: default low medium high max")
	shown := []string{"USER_MESSAGE:Knead it:", "AGENT_MESSAGE:Kneaded.:", "USER_MESSAGE:Shape it:", "NOTICE:Retried:retried", "AGENT_MESSAGE:Shaped.:",
		"NOTICE:This model doesn't take the effort Xhigh. It goes on with the server's default.:agent_notice"}
	b.shows(b.id, shown...)
	b.wantEffort("default>: default low medium high max") // a new daemon knows of the refusal too

	b.pick(b.id, "effort", "max")
	b.send(b.id, "Bake it")
	b.sees("Baked.")
	must(b.c.SetConfigOption(t.Context(), connect.NewRequest(&nushiv1.SetConfigOptionRequest{ChatId: b.id, ConfigId: "effort", Value: "low"})))
	b.wantEffort("max>low: default low medium high max")
	close(hold)
	until(t, "the effort that was picked meanwhile", func() bool { return b.effort() == "low>: default low medium high" })
	b.say(b.id, "Sell it")
	sent(`"effort":"low"`)
	b.shows(b.id, append(shown, "USER_MESSAGE:Bake it:", "NOTICE:Retried:retried", "AGENT_MESSAGE:Baked.:",
		"NOTICE:This model doesn't take the effort Max. It goes on with the server's default.:agent_notice", "USER_MESSAGE:Sell it:", "AGENT_MESSAGE:Sold.:")...)

	b.pick(b.id, "model", "oven/bran-1")
	b.wantEffort("")
}

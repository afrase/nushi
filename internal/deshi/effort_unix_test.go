//go:build unix

package deshi

import (
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// quiet has the server list four models: rose-1 with two efforts, fern-1
// with none, and moss-1 and ivy-1 of which it gives only the id. The user says of moss-1
// which efforts it takes, and is right about two of them.
func (g *garden) quiet() {
	g.t.Helper()
	g.server.SetModels(fake.Model{ID: "rose-1", Adaptive: true, Efforts: []string{"low", "high"}}, fake.Model{ID: "fern-1"},
		fake.Model{ID: "moss-1", Adaptive: true, Efforts: []string{"low", "high"}, Silent: true}, fake.Model{ID: "ivy-1", Silent: true})
	g.change(func(c *harness.Connection) {
		c.Models = map[string]harness.Said{"moss-1": {Efforts: []string{"low", "high", "xhigh", "max"}}}
	})
	r, err := g.host.TestConnection(g.t.Context(), "shed")
	testcheck.NoErr(g.t, err)
	if r.Models != 4 || r.Problem != "" {
		g.t.Fatalf("the test says %+v", r)
	}
}

// change changes the shed's entry in the library's own file.
func (g *garden) change(do func(*harness.Connection)) {
	g.t.Helper()
	lib, err := g.host.harness()
	testcheck.NoErr(g.t, err)
	all, err := lib.Connections()
	testcheck.NoErr(g.t, err)
	do(&all[0])
	testcheck.NoErr(g.t, lib.SaveConnection(all[0]))
}

// efforts is the effort that is picked and those that are offered; "" when
// there is no such option.
func efforts(options []acp.SessionConfigOption) string {
	i := slices.IndexFunc(options, func(o acp.SessionConfigOption) bool { return o.ID == effortOption })
	if i < 0 {
		return ""
	}
	out := []string{string(options[i].Select.CurrentValue) + ":"}
	for _, v := range options[i].Select.Options.Ungrouped {
		out = append(out, v.Name)
	}
	return strings.Join(out, " ")
}

const allEfforts = " Server’s default Low High Xhigh Max"

// A model is offered with the efforts that its server or the user names. One of
// which nobody names any has no such option, as one that takes none. A pick stays
// with the next model that is offered with it.
func TestEffortsThatAreKnown(t *testing.T) {
	g := newGarden(t)
	sid := g.chat()
	g.quiet()
	for _, step := range []struct{ option, value, want string }{
		{modelOption, "shed/moss-1", "default:" + allEfforts},
		{modelOption, "shed/rose-1", "default: Server’s default Low High"},
		{effortOption, "high", "high: Server’s default Low High"},
		{modelOption, "shed/moss-1", "high:" + allEfforts},
		{effortOption, "max", "max:" + allEfforts},
		{modelOption, "shed/rose-1", "default: Server’s default Low High"},
		{effortOption, "low", "low: Server’s default Low High"},
		{modelOption, "shed/fern-1", ""},
		{modelOption, "shed/rose-1", "default: Server’s default Low High"},
		{effortOption, "low", "low: Server’s default Low High"},
		{modelOption, "shed/ivy-1", ""},
		{modelOption, "shed/rose-1", "default: Server’s default Low High"},
	} {
		if got := efforts(g.pick(sid, step.option, step.value)); got != step.want {
			t.Errorf("on %s the effort is %q, want %q", step.value, got, step.want)
		}
	}
}

// Only efforts that nobody has confirmed have a note, and it goes the way of the
// options over ACP too.
func TestTheNoteOnEfforts(t *testing.T) {
	for _, from := range []harness.Source{harness.FromNobody, harness.FromUser, harness.FromServer, harness.FromRefusal, harness.FromCatalog} {
		if n := noteOn(from); n != (model.OptionNote{}) {
			t.Errorf("efforts from %q have the note %v", from, n)
		}
	}
	want := noteOn(harness.FromOthers)
	got := asACP([]model.ConfigOption{{ID: effortOption, Type: "select", Note: want}})
	if n := model.NoteOfOption(got[0].Meta); n != want || n.Text != "Not confirmed for this model." || n.More == "" {
		t.Errorf("the note is %v", n)
	}
}

// An effort that one chat finds refused goes from the choice in the others
// that are open.
func TestARefusedEffortGoesFromEveryChat(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Moss.")})
	g.quiet()
	asks, other := g.chat(), g.chat()
	g.pick(asks, modelOption, "shed/moss-1")
	g.pick(asks, effortOption, "xhigh")
	g.pick(other, modelOption, "shed/moss-1")
	g.follow(other)
	if _, err := g.ask(asks, "m-1", "What grows here?"); err != nil {
		t.Fatal(err)
	}
	g.until("the other chat's efforts", func(e model.AgentEvent) bool {
		o, ok := e.(model.OptionsListed)
		return ok && efforts(asACP(o.Options)) == "default: Server’s default Low High Max"
	})
}

// Thinking that goes since the connection breaks with it was refused in no
// words, so the line gives none.
func TestThinkingThatBreaksTheConnection(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Thinking("Look at the beds."), fake.Text("Moss.")},
		fake.Reply{fake.Break{}}, fake.Reply{fake.Break{}}, fake.Reply{fake.Break{}}, fake.Reply{fake.Text("Two.")})
	g.quiet()
	sid := g.chat()
	g.pick(sid, modelOption, "shed/moss-1")
	for _, id := range []string{"m-1", "m-2"} {
		if _, err := g.ask(sid, id, "What grows here?"); err != nil {
			t.Fatal(err)
		}
	}
	g.want("Look at the beds.|A Moss.|A Two.|N " + withoutThinking)
}

// The server turns down Max and Xhigh. The chat reports only the original
// choice and the level it kept. The notice survives a reload and a fork.
func TestARefusedEffort(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Moss.")}, fake.Reply{fake.Text("Stones.")})
	g.quiet()
	sid := g.chat()
	g.pick(sid, modelOption, "shed/moss-1")
	g.pick(sid, effortOption, "max")
	g.clear()
	if _, err := g.ask(sid, "m-1", "What grows here?"); err != nil {
		t.Fatal(err)
	}
	const lower = "N The server rejected Max effort. This chat now uses High."
	g.want("A Moss.|" + lower)
	const left = "high: Server’s default Low High"
	g.until("the lower effort", func(e model.AgentEvent) bool {
		o, ok := e.(model.OptionsListed)
		return ok && efforts(asACP(o.Options)) == left
	})

	id := g.find("rejected Max")
	const shown = "U What grows here?|A Moss.|" + lower
	load := func() []acp.SessionConfigOption {
		t.Helper()
		g.clear()
		r, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
		testcheck.NoErr(t, err)
		return r.ConfigOptions
	}
	testcheck.NoErr(t, g.Stop(30*time.Second))
	g.open()
	if got := efforts(load()); got != left {
		t.Errorf("opened again its effort is %q", got)
	}
	g.want(shown)
	if got := g.find("rejected Max"); got != id {
		t.Errorf("the line is %s, was %s", got, id)
	}
	g.fork(g.Agent, sid, "")
	g.want(shown)

	g.clear()
	g.back(sid, "m-1")
	const line = "N Rewound. Files are not changed back"
	g.want(line)
	if _, err := g.ask(sid, "m-2", "And beside it?"); err != nil {
		t.Fatal(err)
	}
	g.want(line + "|A Stones.")
	load()
	g.want(line + "|U And beside it?|A Stones.")

	g.quiet()
	if got := efforts(load()); got != "high:"+allEfforts {
		t.Errorf("after a test its effort is %q", got)
	}
}

// When no lower level remains, the notice names the default instead.
func TestRefusedLowestEffort(t *testing.T) {
	g := newGarden(t, fake.HTTPError{Status: 400, Body: "invalid effort: low"}, fake.Reply{fake.Text("Moss.")})
	sid := g.chat()
	g.pick(sid, modelOption, "shed/rose-1")
	g.pick(sid, effortOption, "low")
	g.clear()
	_, err := g.ask(sid, "m-1", "What grows here?")
	testcheck.NoErr(t, err)
	g.want("A Moss.|N The server rejected Low effort. This chat now uses the server's default.")
}

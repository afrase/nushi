//go:build unix

package deshi

import (
	"net/http"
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

// asked are the ends of the paths that the model was asked at so far, the same one
// once in a row.
func (g *garden) asked() string {
	var out []string
	for _, r := range g.server.Requests() {
		if !strings.Contains(r.Path, "model") {
			out = append(out, strings.TrimPrefix(r.Path, "/v1/"))
		}
	}
	return strings.Join(slices.Compact(out), " ")
}

// A chat works over each API alike, chosen for the provider or for the model, which
// comes first: a command, its result, thinking and an effort, live and read again.
func TestAChatOverEachAPI(t *testing.T) {
	for api, path := range map[string]string{"responses": "responses", "messages": "messages", "chat": "chat/completions"} {
		t.Run(api, func(t *testing.T) {
			g := newGarden(t,
				fake.Reply{fake.Thinking("Look at the beds."), fake.Text("I look."), fake.Command{Command: "echo tulips"}},
				fake.Reply{fake.Text("There are tulips.")})
			c := model.Connection{Name: "shed", API: api, BaseURL: g.address(), KeyEnv: "GARDEN_KEY"}
			if api == "chat" {
				c.API, c.Typed = "messages", []model.TypedModel{{ID: "rose-1", API: api}}
			}
			saved, err := g.host.SaveConnection(c, nil, false)
			testcheck.NoErr(t, err)
			if saved.API != c.API || !slices.Equal(saved.Typed, c.Typed) {
				t.Errorf("it is kept as %+v", saved)
			}
			sid := g.chat()
			g.pick(sid, effortOption, "high")
			if r, err := g.ask(sid, "m-1", "What grows here?"); err != nil || r.Usage.OutputTokens == 0 {
				t.Fatalf("the turn ended %+v, %v", r, err)
			}
			if got := g.asked(); got != path {
				t.Errorf("the model was asked at %s", got)
			}
			if got := kinds(g.items()); got != "thought agent call agent" || !strings.Contains(g.items()[2].Text, "tulips") {
				t.Errorf("it shows %s: %+v", got, g.items())
			}
			was := g.shown()
			g.clear()
			_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
			testcheck.NoErr(t, err)
			g.want("U What grows here?|" + was)
		})
	}
}

// automatic has the shed's server take its models over those APIs alone, without a
// word of it in its list, and nobody choose one.
func (g *garden) automatic(apis ...string) {
	g.t.Helper()
	g.change(func(c *harness.Connection) { c.API = "" })
	g.server.SetAPIs(apis...)
}

const movedLine = "N The server doesn't take rose-1 over Responses. The model is asked over Chat Completions from now on."

// A server that hasn't the first APIs gets the same message over the next one, and
// a line below the reply says so: live and read again, and in a chat that
// had picked the model before too, but not in one that picks it after.
func TestAMoveToAnotherAPI(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Moss.")}, fake.Reply{fake.Text("Stones.")}, fake.Reply{fake.Text("Ferns.")}, fake.Reply{fake.Text("Ivy.")})
	g.automatic("chat/completions")
	g.server.SetModels(fake.Model{ID: "rose-1", Silent: true})
	_, err := g.host.TestConnection(t.Context(), "shed")
	testcheck.NoErr(t, err)
	sid, other := g.chat(), g.chat()
	g.clear()
	if _, err := g.ask(sid, "m-1", "What grows here?"); err != nil {
		t.Fatal(err)
	}
	g.want("A Moss.|" + movedLine)
	if got := g.asked(); got != "responses messages chat/completions" {
		t.Errorf("the model was asked at %s", got)
	}
	if _, err := g.ask(sid, "m-2", "And beside it?"); err != nil {
		t.Fatal(err)
	}
	g.follow(other)
	if _, err := g.ask(other, "m-3", "What climbs?"); err != nil {
		t.Fatal(err)
	}
	g.want("A Ferns.|" + movedLine)
	testcheck.NoErr(t, g.Stop(30*time.Second))
	g.open()
	g.clear()
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(t, err)
	g.want("U What grows here?|A Moss.|" + movedLine + "|U And beside it?|A Stones.")

	next := g.chat()
	g.follow(next)
	if _, err := g.ask(next, "m-4", "What else?"); err != nil {
		t.Fatal(err)
	}
	g.want("A Ivy.")
	if got := g.asked(); got != "responses messages chat/completions" {
		t.Errorf("then it was asked at %s", got)
	}
}

// A fork says of a move what the chat did that it came from, once: at its end the
// line is there already, and from before the move it comes with the first reply.
func TestAForkAfterAMoveToAnotherAPI(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Moss.")}, fake.Reply{fake.Text("Stones.")}, fake.Reply{fake.Text("Ferns.")}, fake.Reply{fake.Text("Ivy.")},
		fake.Reply{fake.Text("Sage.")}, fake.Reply{fake.Text("Mint.")})
	g.server.SetModels(fake.Model{ID: "rose-1", Silent: true})
	_, err := g.host.TestConnection(t.Context(), "shed")
	testcheck.NoErr(t, err)
	g.automatic("responses")
	sid := g.chat()
	g.clear()
	ask := func(sid acp.SessionID, id, text string) {
		t.Helper()
		if _, err := g.ask(sid, id, text); err != nil {
			t.Fatal(err)
		}
	}
	ask(sid, "m-1", "What grows here?")
	first := g.find("Moss.")
	g.automatic("chat/completions")
	ask(sid, "m-2", "And beside it?")
	const all = "U What grows here?|A Moss.|U And beside it?|A Stones.|" + movedLine
	fork, _ := g.fork(g.Agent, sid, "")
	g.want(all)
	g.clear()
	ask(fork, "m-3", "What climbs?")
	g.want("A Ferns.")
	fork, _ = g.fork(g.Agent, fork, "")
	g.want(all + "|U What climbs?|A Ferns.")
	g.clear()
	ask(fork, "m-4", "What else?")
	g.want("A Ivy.")

	early, _ := g.fork(g.Agent, sid, first)
	g.want("U What grows here?|A Moss.")
	g.clear()
	ask(early, "m-5", "And in the shade?")
	g.want("A Sage.|" + movedLine)
	early, _ = g.fork(g.Agent, early, "")
	g.clear()
	ask(early, "m-6", "And in the sun?")
	g.want("A Mint.")
}

// When no API takes the model, or the one that was chosen doesn't, the turn fails
// with the server's words, says that an API can be chosen, and leads to where. It
// isn't said that the chat may be too long.
func TestNoAPITakesTheModel(t *testing.T) {
	const why = "acp: the server found something wrong in the request: The model rose-1 is not supported. "
	for name, c := range map[string]struct{ api, want string }{
		"any":    {"", why + "Tried Responses, Messages and Chat Completions. If you know which API the server has for this model, choose it under Model providers."},
		"chosen": {"chat", why + "You chose Chat Completions for it. Choose another API or Automatic under Model providers."},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGarden(t)
			g.change(func(o *harness.Connection) { o.API = harness.API(c.api) })
			g.server.SetModels(fake.Model{ID: "rose-1", APIs: []string{}, Silent: true, Elsewhere: fake.HTTPError{Status: http.StatusBadRequest,
				Body: `{"error":{"message":"The model rose-1 is not supported.","type":"invalid_request_error"}}`}})
			_, err := g.host.TestConnection(t.Context(), "shed")
			testcheck.NoErr(t, err)
			sid := g.chat()
			_, err = g.ask(sid, "m-1", "Water")
			if err == nil || strings.TrimSuffix(err.Error(), " (-32603)") != c.want {
				t.Errorf("it failed with %v", err)
			}
			g.clear()
			_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
			testcheck.NoErr(t, err)
			last := g.items()[1]
			if len(last.Options) != 1 || last.Options[0].ID != "connections" || last.TooLong || !strings.HasSuffix(last.Text, "under Model providers.") {
				t.Errorf("the notice is %+v", last)
			}
		})
	}
}

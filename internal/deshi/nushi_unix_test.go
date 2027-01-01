//go:build unix

package deshi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// shed is Nushi's tools: a key's grant has the tool rake, which says whose key
// it was called with.
type shed struct{}

func (shed) Granted(key string) ([]tools.Tool, tools.Grant, error) {
	if key == "" {
		return nil, tools.Grant{}, tools.ErrKey
	}
	return []tools.Tool{{Name: "rake", Description: "Rakes.", InputSchema: tools.Schema("")}}, tools.Grant{Hidden: key == "hidden"}, nil
}

func (shed) Call(_ context.Context, key, tool string, arguments json.RawMessage) (string, error) {
	if string(arguments) != "{}" {
		return "", errors.New("rake takes nothing")
	}
	return key + " called " + tool, nil
}

func (shed) IssueKey(string) string { return "" }

func (shed) Seen(key string) bool { return key != "hidden" }

// entry names Nushi's tools as a chat does. Nothing may ever run what it says.
func entry(key string) []acp.MCPServer {
	return []acp.MCPServer{{Stdio: &acp.MCPServerStdio{Name: "nushi", Command: "/bakery/none", Env: []acp.EnvVariable{{Name: mcpserver.KeyEnv, Value: key}}}}}
}

func rake(arguments string) fake.Reply {
	return asks(`{"server":"nushi","tool":"rake","arguments":` + arguments + `}`)
}

// tooled is a garden with Nushi's tools, and a chat that has the key own.
func tooled(t *testing.T, script ...fake.Step) (*garden, acp.SessionID) {
	t.Helper()
	g := newGarden(t, script...)
	g.host.UseNushi(shed{}, Wishes{})
	s, err := g.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: g.folder, MCPServers: entry("own")})
	testcheck.NoErr(t, err)
	g.pick(s.SessionID, modelOption, "shed/rose-1")
	return g, s.SessionID
}

// sent is what the model was last asked with.
func (g *garden) sent() string {
	all := g.server.Requests()
	return string(all[len(all)-1].Body)
}

// Each session calls Nushi's tools with its own key: a new one, a fork, and
// one opened again. A tool's error is the tool's own.
func TestEachSessionHasItsOwnKey(t *testing.T) {
	done := fake.Reply{fake.Text("Raked.")}
	g, sid := tooled(t, rake(`{}`), done, rake(`{"deep":true}`), done, rake(`{}`), done, rake(`{}`), done)
	last := func(sid acp.SessionID, id string) string {
		t.Helper()
		g.follow(sid)
		_, err := g.ask(sid, id, "Rake")
		testcheck.NoErr(t, err)
		items := g.items()
		if len(items) < 2 {
			t.Fatalf("it shows %+v", items)
		}
		return items[len(items)-2].Status + " " + items[len(items)-2].Text
	}
	if got := last(sid, "m-1"); got != "completed own called rake" {
		t.Errorf("got %q", got)
	}
	if got := last(sid, "m-2"); !strings.HasPrefix(got, "failed ") || !strings.Contains(got, "rake takes nothing") {
		t.Errorf("wrong arguments: %q", got)
	}
	f, err := g.ForkSession(t.Context(), &acp.ForkSessionRequest{SessionID: sid, Cwd: g.folder, MCPServers: entry("side")})
	testcheck.NoErr(t, err)
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: f.SessionID}) // a fork's chat asks for its history so
	testcheck.NoErr(t, err)
	if got := last(f.SessionID, "m-3"); got != "completed side called rake" {
		t.Errorf("the fork: %q", got)
	}
	testcheck.NoErr(t, g.Stop(30*time.Second))
	g.open()
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid, MCPServers: entry("later")})
	testcheck.NoErr(t, err)
	if got := last(sid, "m-4"); got != "completed later called rake" {
		t.Errorf("opened again: %q", got)
	}
}

// slowShed is a shed that says when it is asked for its tools and doesn't answer.
type slowShed struct {
	shed

	asked chan struct{}
	over  <-chan struct{}
}

func (s slowShed) Granted(string) ([]tools.Tool, tools.Grant, error) {
	s.asked <- struct{}{}
	<-s.over
	return nil, tools.Grant{}, tools.ErrKey
}

// A message that is called off while the library still looks at what goes with it,
// tools or skills, never got into the chat.
func TestAMessageCalledOff(t *testing.T) {
	g := newGarden(t)
	slow := slowShed{asked: make(chan struct{}, 9), over: t.Context().Done()}
	g.host.UseNushi(slow, Wishes{})
	s, err := g.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: g.folder, MCPServers: entry("own")})
	testcheck.NoErr(t, err)
	g.pick(s.SessionID, modelOption, "shed/rose-1")
	ctx, callOff := context.WithCancel(t.Context())
	went := make(chan error, 1)
	go func() {
		_, err := g.StartPrompt(ctx, &acp.PromptRequest{SessionID: s.SessionID, Prompt: words("m-1", "Rake")})
		went <- err
	}()
	<-slow.asked
	callOff()
	if err := <-went; !errors.Is(err, errStopped) {
		t.Errorf("it says %v", err)
	}
}

// Where nobody looks there is no ask, and calling it all the same asks nobody.
func TestNoAskWhereNobodyLooks(t *testing.T) {
	lookup := asks(`{"server":"nushi"}`)
	g, sid := tooled(t, lookup, fake.Reply{fake.Text("Hello.")},
		lookup, asks(`{"server":"nushi","tool":"ask","arguments":{"questions":"Rye?"}}`), fake.Reply{fake.Text("Nobody.")})
	g.answer = func(context.Context, *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
		t.Error("it asked")
		return &acp.CreateElicitationResponse{Decline: true}, nil
	}
	_, err := g.ask(sid, "m-1", "Hello")
	testcheck.NoErr(t, err)
	if !strings.Contains(g.sent(), "- ask: Asks the user one to four questions") {
		t.Errorf("the model isn't told of ask: %s", g.sent())
	}
	s, err := g.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: g.folder, MCPServers: entry("hidden")})
	testcheck.NoErr(t, err)
	g.pick(s.SessionID, modelOption, "shed/rose-1")
	_, err = g.ask(s.SessionID, "m-2", "Dream")
	testcheck.NoErr(t, err)
	if all := g.sent(); !strings.Contains(all, `has no tool \\\"ask\\\"`) && !strings.Contains(all, `has no tool \"ask\"`) || strings.Contains(all, "- ask:") {
		t.Errorf("the model got %s", all)
	}
}

// A card has all that the questions say, each with a box for the user's own
// words, and the answers are what the model reads.
func TestQuestionsAndTheirAnswers(t *testing.T) {
	type content = map[string]acp.ElicitationContentValue
	text := func(s string) acp.ElicitationContentValue { return acp.ElicitationContentValue{String: &s} }
	several := func(s ...string) acp.ElicitationContentValue { return acp.ElicitationContentValue{StringArray: s} }
	const flour = `{"question":"Which flour?","options":[{"label":"Rye","description":"Recommended: it is here","preview":"**dark**"},"Spelt"]}`
	const flourForm = "question_0 one [Rye (Recommended: it is here) {**dark**}, Spelt], question_0_custom Other"
	for name, c := range map[string]struct {
		ask     string // the questions
		form    string
		content content
		want    string
	}{
		"a pick":         {flour, flourForm, content{"question_0": text("Rye")}, "Which flour? The user picked: Rye"},
		"a pick, noted":  {"[" + flour + "]", flourForm, content{"question_0": text("Rye"), "question_0_custom": text("finely milled ")}, "Which flour? The user picked: Rye. Their note: finely milled"},
		"own words":      {flour, flourForm, content{"question_0_custom": text(" Oats ")}, "Which flour? The user answered: Oats"},
		"nothing":        {flour, flourForm, content{}, "Which flour? The user left this unanswered."},
		"only the words": {`"Which flour?"`, "question_0", content{"question_0": text("Oats")}, "Which flour? The user answered: Oats"},
		"two questions": {`[{"question":"Which flour?","title":"Flour","several":true,"options":["Rye","Spelt","Oats"]},"How long?"]`,
			"question_0 Flour: Which flour? many [Rye, Spelt, Oats], question_0_custom Other, question_1 Question 2: How long?",
			content{"question_0": several("Rye", "Spelt"), "question_0_custom": text("a little malt"), "question_1": text("an hour")},
			"Which flour? The user picked: Rye; Spelt. And in their own words: a little malt\nHow long? The user answered: an hour"},
	} {
		t.Run(name, func(t *testing.T) {
			g, sid := tooled(t, asks(`{"server":"nushi","tool":"ask","arguments":{"questions":`+c.ask+`}}`), fake.Reply{fake.Text("Thanks.")})
			g.answer = func(_ context.Context, r *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
				if got := formWords(r); got != c.form || r.Form.SessionID != sid {
					t.Errorf("in %q it asked %s", r.Form.SessionID, got)
				}
				if want := "Which flour?"; !strings.Contains(c.ask, "How long?") && r.Message != want {
					t.Errorf("the card says %q", r.Message)
				}
				if !slices.ContainsFunc(g.items(), func(it model.Item) bool {
					return it.MCPTool == "ask" && it.Status == "in_progress" && it.ID == string(r.Form.ToolCallID)
				}) {
					t.Errorf("the card is for %q, and the rows are %+v", r.Form.ToolCallID, g.items())
				}
				return &acp.CreateElicitationResponse{Accept: &acp.ElicitationAcceptAction{Content: c.content}}, nil
			}
			_, err := g.ask(sid, "m-1", "Bake")
			testcheck.NoErr(t, err)
			if row := g.items()[0]; row.Text != c.want || row.Status != "completed" {
				t.Errorf("the row is %+v", row)
			}
		})
	}
}

// formWords is a card's fields in one line.
func formWords(r *acp.CreateElicitationRequest) string {
	var out []string
	for _, p := range r.Form.RequestedSchema.Properties {
		var title, about, kind string
		var options []acp.EnumOption
		if a := p.Schema.Array; a != nil {
			title, about, kind, options = a.Title, a.Description, " many", a.Items.Titled.AnyOf
		} else {
			title, about, kind, options = p.Schema.String.Title, p.Schema.String.Description, " one", p.Schema.String.OneOf
		}
		f := p.Name
		if title != "" {
			f += " " + title
		}
		if about != "" {
			f += ": " + about
		}
		var each []string
		for _, o := range options {
			e := o.Title
			if o.Description != "" {
				e += " (" + o.Description + ")"
			}
			if preview := model.OptionPreview(o.Meta); preview != "" {
				e += " {" + preview + "}"
			}
			each = append(each, e)
		}
		if each != nil {
			f += kind + " [" + strings.Join(each, ", ") + "]"
		}
		out = append(out, f)
	}
	return strings.Join(out, ", ")
}

// A question that can't be shown as it was meant never reaches the user: the
// model hears what to mend.
func TestAWrongQuestion(t *testing.T) {
	for _, c := range []struct{ ask, want string }{
		{`[]`, "there are 0 questions: ask one to 4 at once"},
		{`null`, "there are 0 questions: ask one to 4 at once"},
		{`["a","b","c","d","e"]`, "there are 5 questions: ask one to 4 at once"},
		{`["Which flour?"," "]`, "question 2 has no text"},
		{`{"question":"Which flour?","options":["Rye",{"label":"Rye"}]}`, `two options of "Which flour?" are named "Rye"`},
		{`{"question":"Which flour?","options":["Rye",{"description":"dark"}]}`, `an option of "Which flour?" has no label`},
		{`{"question":"Which flour?","multiSelect":true}`, `unknown field "multiSelect"`},
		{`{"question":"Which flour?","options":[3]}`, "the questions can't be read"},
	} {
		if _, err := questions(json.RawMessage(`{"questions":` + c.ask + `}`)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.ask, err)
		}
	}
	g, sid := tooled(t, asks(`{"server":"nushi","tool":"ask","arguments":{"questions":" "}}`), fake.Reply{fake.Text("Never mind.")})
	g.answer = func(context.Context, *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
		t.Error("the user was asked")
		return &acp.CreateElicitationResponse{Decline: true}, nil
	}
	_, err := g.ask(sid, "m-1", "Bake")
	testcheck.NoErr(t, err)
	if row := g.items()[0]; row.Status != "failed" || !strings.Contains(row.Text, "question 1 has no text") {
		t.Errorf("the row is %+v", row)
	}
}

// Nushi identifies the host before the library’s instructions. Only the
// library asks the agent to verify its work.
func TestTheDefaultPrompt(t *testing.T) {
	var h Host
	got, nushis := h.Prompts()
	ours, ok := strings.CutPrefix(got, "You are running inside Nushi.\n\n"+harness.DefaultPrompt()+"\n\n")
	if !ok || !strings.Contains(ours, "Before your first tool call of each turn") ||
		!strings.Contains(ours, "When you switch tasks") || !strings.Contains(ours, "only for large changes") ||
		!strings.Contains(ours, "Skip live plans for questions, investigations and small changes") ||
		!strings.Contains(ours, "Prefer the Nushi MCP server") {
		t.Errorf("the default prompt is %q", got)
	}
	whole := got + "\n\n" + nushis
	if n := strings.Count(strings.ToLower(whole), "verify your work"); n != 1 {
		t.Errorf("it asks %d times to verify the work: %q", n, whole)
	}
}

// A new chat's system prompt has Nushi's part and then the user's, as the
// setting was when it was made.
func TestTheSystemPrompt(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Yes.")}, fake.Reply{fake.Text("Yes.")}, fake.Reply{fake.Text("Yes.")})
	own := " Water at dusk in {{.Folder}}.\nNever at noon.\n"
	_, nushis := g.host.Prompts()
	g.host.UseNushi(shed{}, Wishes{Instructions: func() string { return own }})
	system := func(sid acp.SessionID, id string) string {
		t.Helper()
		_, err := g.ask(sid, id, "Ready?")
		testcheck.NoErr(t, err)
		var sent struct{ System string }
		testcheck.NoErr(t, json.Unmarshal([]byte(g.sent()), &sent))
		return sent.System
	}
	first := g.chat()
	if got := system(first, "m-1"); !strings.HasSuffix(got, "\n"+nushis+"\n\nUser instructions:\nWater at dusk in "+g.folder+".\nNever at noon.") || !strings.HasPrefix(got, defaultPrompt()) {
		t.Errorf("the system prompt is %q", got)
	}
	own = `{{if ne .Program "Nushi"}}Water.{{end}}`
	if got := system(first, "m-2"); !strings.HasSuffix(got, "Never at noon.") {
		t.Errorf("the chat's changed to %q", got)
	}
	if got := system(g.chat(), "m-3"); !strings.HasSuffix(got, "\n"+nushis) {
		t.Errorf("without instructions it is %q", got)
	}
}

// A replacement overrides the whole editable prompt, not the project's
// AGENTS.md, the literal host instructions, the user's instructions or grants.
// Reset restores the default only for subsequent chats.
func TestAReplacedPrompt(t *testing.T) {
	yes := fake.Reply{fake.Text("Yes.")}
	g, first := tooled(t, yes, rake(`{}`), yes, yes, yes)
	testcheck.Write(t, filepath.Join(g.folder, "AGENTS.md"), "Never step on the moss.")
	own := "\nYou garden in {folder}. {Mulch} stays.\n"
	g.host.UseNushi(shed{}, Wishes{Prompt: func() string { return own }, Instructions: func() string { return "Water at dusk." }})
	system := func(sid acp.SessionID, id string) string {
		t.Helper()
		_, err := g.ask(sid, id, "Ready?")
		testcheck.NoErr(t, err)
		var sent struct{ System string }
		testcheck.NoErr(t, json.Unmarshal([]byte(g.sent()), &sent))
		return sent.System
	}
	const hint = "Prefer the Nushi MCP server for user interaction."
	if got := system(first, "m-1"); !strings.HasPrefix(got, defaultPrompt()) || !strings.Contains(got, hint) {
		t.Errorf("the chat from before has %q", got)
	}
	s, err := g.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: g.folder, MCPServers: entry("own")})
	testcheck.NoErr(t, err)
	g.pick(s.SessionID, modelOption, "shed/rose-1")
	g.follow(s.SessionID)
	_, nushis := g.host.Prompts()
	want := "You garden in " + g.folder + ". {Mulch} stays.\n\n" + nushis + "\n\nUser instructions:\nWater at dusk."
	if got := system(s.SessionID, "m-2"); got != want {
		t.Errorf("the system prompt is %q, not %q", got, want)
	}
	if sent := g.sent(); !strings.Contains(sent, "Never step on the moss.") || strings.Contains(sent, hint) || strings.Contains(sent, "Rakes.") {
		t.Errorf("expected AGENTS.md but no default hint or tool descriptions: %s", sent)
	}
	if row := g.items()[0]; row.Status != "completed" || row.MCPTool != "rake" {
		t.Errorf("the tool's row is %+v", row)
	}
	own = " \n"
	if got := system(s.SessionID, "m-3"); got != want {
		t.Errorf("the chat's changed to %q", got)
	}
	if got := system(g.chat(), "m-4"); !strings.HasPrefix(got, defaultPrompt()) || !strings.Contains(got, hint) {
		t.Errorf("without one it is %q", got)
	}
}

// A provider that was there before gets the efforts of the public list as a chat
// opens, and loses them as the setting is turned off.
func TestAPublicList(t *testing.T) {
	g := newGarden(t)
	var asked atomic.Int32
	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = io.WriteString(w, `{
			"mill": {"models": {"ivy-1": {"reasoning": true, "reasoning_options": [{"type": "effort", "values": ["low", "max"]}]}}},
			"meadow": {"models": {"mill/ivy-1": {"canonical_model_id": "mill/ivy-1"}}}
		}`)
	}))
	t.Cleanup(list.Close)
	g.server.SetModels(fake.Model{ID: "rose-1"}, fake.Model{ID: "ivy-1", Silent: true}, fake.Model{ID: "oak-1", Silent: true})
	_, err := g.lib.Refresh(t.Context(), "shed")
	testcheck.NoErr(t, err)
	var off atomic.Bool
	g.host.UseNushi(nil, Wishes{ModelsDev: func() bool { return !off.Load() }, Catalog: list.URL})
	g.open()
	sid := g.chat()
	g.follow(sid)
	g.pick(sid, modelOption, "shed/ivy-1")
	says := func(want string, note bool) {
		t.Helper()
		g.until(want, func(e model.AgentEvent) bool {
			o, ok := e.(model.OptionsListed)
			if !ok || efforts(asACP(o.Options)) != want {
				return false
			}
			i := slices.IndexFunc(o.Options, func(o model.ConfigOption) bool { return o.ID == effortOption })
			return i < 0 && !note || i >= 0 && note == (o.Options[i].Note.Text != "")
		})
	}
	g.host.LookUp()
	says("default: Server’s default Low Max", false)
	g.pick(sid, modelOption, "shed/oak-1")
	g.host.LookUp()
	says("default: Server’s default Low Max", true)
	off.Store(true)
	g.host.LookUp()
	says("", false)
	if n := asked.Load(); n != 1 {
		t.Errorf("the list was fetched %d times", n)
	}
}

// Whether models.dev is asked is the setting's word each time.
func TestModelsDev(t *testing.T) {
	var h Host
	if h.modelsDev() {
		t.Error("it is asked with nobody's word")
	}
	on := true
	h.UseNushi(nil, Wishes{ModelsDev: func() bool { return on }})
	if !h.modelsDev() {
		t.Error("it isn't asked")
	}
	if on = false; h.modelsDev() {
		t.Error("it is asked with the setting off")
	}
}

// A message ends the question at once, and so does a Stop.
func TestAQuestionIsTakenBack(t *testing.T) {
	g, sid := tooled(t, asks(`{"server":"nushi","tool":"ask","arguments":{"questions":"Rye?"}}`), fake.Reply{fake.Text("Rye it is.")},
		asks(`{"server":"nushi","tool":"ask","arguments":{"questions":"Salt?"}}`))
	asked := make(chan context.Context, 1)
	g.answer = func(ctx context.Context, _ *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
		asked <- ctx
		<-ctx.Done()
		return &acp.CreateElicitationResponse{Cancel: true}, nil
	}
	wait, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-1", "Bake")})
	testcheck.NoErr(t, err)
	ctx := <-asked
	taken, err := g.Steer(t.Context(), sid, words("m-2", "Use rye"))
	if !taken || err != nil {
		t.Fatalf("steered: %v, %v", taken, err)
	}
	<-ctx.Done()
	_, err = wait(t.Context())
	testcheck.NoErr(t, err)
	if row := g.items()[0]; row.Status != "completed" || !strings.Contains(row.Text, "taken back") {
		t.Errorf("the row is %+v", row)
	}
	if !strings.Contains(g.sent(), "Use rye") {
		t.Errorf("the model got %s", g.sent())
	}

	g.clear()
	wait, err = g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-3", "And salt")})
	testcheck.NoErr(t, err)
	ctx = <-asked
	testcheck.NoErr(t, g.Cancel(t.Context(), &acp.CancelNotification{SessionID: sid}))
	<-ctx.Done()
	if r, err := wait(t.Context()); err != nil || r.StopReason != acp.StopReasonCancelled {
		t.Errorf("the turn ended %+v, %v", r, err)
	}
}

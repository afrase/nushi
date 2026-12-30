//go:build unix

package deshi

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestMain(m *testing.M) {
	fake.KeysInMemory(m) // never those of whoever runs the tests
	testcheck.RunInTempHome(m)
}

// madeUp is a key as a vendor might write one, joined here.
const madeUp = "sk-" + "rye-0123456789abcdef"

// garden is a Host on a fake model server, with what its one Agent tells.
type garden struct {
	*Agent

	t      *testing.T
	host   *Host
	server *fake.Server
	folder string
	log    *bytes.Buffer
	answer Ask // the user

	mu   sync.Mutex
	told []model.AgentEvent
	only acp.SessionID // the chat whose events are kept, "" for all
}

func newGarden(t *testing.T, script ...fake.Step) *garden {
	t.Helper()
	home := filepath.Join(t.TempDir(), "deshi")
	t.Setenv("DESHI_HOME", home)
	server := fake.New(script...)
	server.SetModels(fake.Model{ID: "rose-1", Name: "Rose", Window: 200_000, Output: 8000, Adaptive: true, Efforts: []string{"low", "high"}},
		fake.Model{ID: "fern-1", Window: 100_000, Output: 8000})
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	env := func(string) []string { return environ() }
	lib, err := harness.New(harness.Config{Home: home, Env: env, Program: "tests", Log: slog.New(slog.DiscardHandler)})
	testcheck.NoErr(t, err)
	// A variable has the key, so the system's key store is never asked.
	testcheck.NoErr(t, lib.SaveConnection(harness.Connection{Name: "shed", API: harness.APIMessages, BaseURL: web.URL, KeyEnv: "GARDEN_KEY"}))
	_, err = lib.Refresh(t.Context(), "shed")
	testcheck.NoErr(t, err)
	g := &garden{t: t, host: &Host{}, server: server, folder: t.TempDir(), log: &bytes.Buffer{}}
	t.Cleanup(func() {
		for _, v := range server.Violations() {
			t.Errorf("the server found: %s", v)
		}
	})
	g.open()
	return g
}

func environ() []string { return append(os.Environ(), "GARDEN_KEY="+madeUp) }

// open starts another Agent, as a chat that is reopened does.
func (g *garden) open() {
	g.t.Helper()
	a, err := g.host.Open(environ, func(id string, e model.AgentEvent) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.only == "" || g.only == acp.SessionID(id) {
			g.told = append(g.told, e)
		}
	}, func(ctx context.Context, r *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
		return g.answer(ctx, r)
	}, slog.New(slog.NewTextHandler(&lockedBuffer{b: g.log}, nil)))
	testcheck.NoErr(g.t, err)
	g.Agent = a
	g.t.Cleanup(func() {
		if err := a.Stop(30 * time.Second); err != nil {
			g.t.Error(err)
		}
	})
}

type lockedBuffer struct {
	mu sync.Mutex
	b  *bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// chat makes a chat on the first model.
func (g *garden) chat() acp.SessionID {
	g.t.Helper()
	s, err := g.NewSession(g.t.Context(), &acp.NewSessionRequest{Cwd: g.folder})
	testcheck.NoErr(g.t, err)
	g.pick(s.SessionID, modelOption, "shed/rose-1")
	return s.SessionID
}

func (g *garden) pick(sid acp.SessionID, option, value string) []acp.SessionConfigOption {
	g.t.Helper()
	r, err := g.SetSessionConfigOption(g.t.Context(), &acp.SetSessionConfigOptionRequest{SessionID: sid, ConfigID: acp.SessionConfigID(option),
		ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: acp.SessionConfigValueID(value)}})
	testcheck.NoErr(g.t, err)
	return r.ConfigOptions
}

func words(id, text string) []acp.ContentBlock {
	return []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: text, Meta: model.MessageIDMeta(id)}}}
}

// ask sends a message and waits for its turn.
func (g *garden) ask(sid acp.SessionID, id, text string) (*acp.PromptResponse, error) {
	g.t.Helper()
	wait, err := g.StartPrompt(g.t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words(id, text)})
	testcheck.NoErr(g.t, err)
	ctx, cancel := context.WithTimeout(g.t.Context(), 30*time.Second)
	defer cancel()
	return wait(ctx)
}

func (g *garden) all() []model.AgentEvent {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.told)
}

// last is the last told event of its kind. The commands come when they are read, so
// an event's place among the others says little.
func last[T model.AgentEvent](g *garden) (e T, ok bool) {
	for _, told := range g.all() {
		if t, is := told.(T); is {
			e, ok = t, true
		}
	}
	return e, ok
}

func (g *garden) clear() { g.follow("") }

// follow forgets what was told, and leaves out what other chats than sid
// tell from now on. "" is every chat.
func (g *garden) follow(sid acp.SessionID) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.told, g.only = nil, sid
}

// until waits for an event that is so.
func (g *garden) until(what string, is func(model.AgentEvent) bool) {
	g.t.Helper()
	testcheck.Wait(g.t, what, func() bool { return slices.ContainsFunc(g.all(), is) })
}

func call(e model.AgentEvent) model.Item {
	c, _ := e.(model.CallChanged)
	return c.Item
}

// items is what the told events make of a transcript, as a chat applies
// them.
func (g *garden) items() []model.Item {
	var items []model.Item
	at := func(id string) int { return slices.IndexFunc(items, func(i model.Item) bool { return i.ID == id }) }
	for _, e := range g.all() {
		switch e := e.(type) { //nolint:gochecksumtype // the others change no item
		case model.MessagePiece:
			if i := at(e.ID); i >= 0 {
				items[i].Text += e.Text
			} else {
				items = append(items, model.Item{ID: e.ID, Kind: e.Kind, Text: e.Text, Sent: e.Sent, Rewindable: e.Rewindable})
			}
		case model.NoticeTold:
			if i := at(e.Item.ID); i >= 0 {
				items[i] = e.Item
			} else {
				items = append(items, e.Item)
			}
		case model.CallChanged:
			if i := at(e.Item.ID); i >= 0 {
				items[i] = e.Item
			} else {
				items = append(items, e.Item)
			}
		case model.RequestLost:
			items = slices.DeleteFunc(items, func(i model.Item) bool { return slices.Contains(e.Drop, i.ID) })
		case model.HistoryTold:
			items = slices.Clone(e.Items)
		}
	}
	return items
}

func kinds(items []model.Item) string {
	names := map[model.ItemKind]string{model.UserMessage: "user", model.AgentMessage: "agent", model.Thought: "thought", model.ToolCall: "call", model.Notice: "notice"}
	var out []string
	for _, i := range items {
		out = append(out, names[i.Kind])
	}
	return strings.Join(out, " ")
}

// A turn shows live what the chat opened again tells as its history, but
// for the user's message, which the chat shows itself.
func TestATurnLiveAndRead(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Thinking("Look at the beds first."), fake.Text("I look."), fake.Command{Command: "echo tulips\nexit 3"}},
		fake.Reply{fake.Text("There are tulips.")})
	sid := g.chat()
	r, err := g.ask(sid, "m-1", "What grows here?")
	testcheck.NoErr(t, err)
	if r.StopReason != acp.StopReasonEndTurn || r.Usage == nil || r.Usage.OutputTokens == 0 {
		t.Errorf("the turn ended %+v", r)
	}
	live := g.items()
	if got := kinds(live); got != "thought agent call agent" {
		t.Fatalf("got %s", got)
	}
	c := live[2]
	if c.Status != "failed" || !strings.Contains(c.Text, "Exit code 3") || !strings.Contains(c.Text, "tulips") || c.Title != "echo tulips …" || c.ToolKind != "execute" {
		t.Errorf("the command is %+v", c)
	}
	g.until("the meter", func(e model.AgentEvent) bool {
		u, ok := e.(model.UsageTold)
		return ok && u.Used > 0 && u.Size == 200_000
	})

	testcheck.NoErr(t, g.Stop(30*time.Second))
	g.clear()
	g.open()
	if _, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	read := g.items()
	if len(read) != 5 || read[0].Kind != model.UserMessage || read[0].ID != "m-1" || read[0].Text != "What grows here?" {
		t.Fatalf("got %+v", read)
	}
	for i, it := range read[1:] {
		if was := live[i]; it.ID != was.ID || it.Text != was.Text || it.Status != was.Status || it.Kind != was.Kind {
			t.Errorf("item %d is %+v, was %+v", i, it, was)
		}
	}
}

// Without a model a message isn't taken, and the options say which there
// are. An effort the next model doesn't have goes.
func TestOptions(t *testing.T) {
	g := newGarden(t)
	s, err := g.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: g.folder})
	testcheck.NoErr(t, err)
	if o := s.ConfigOptions; len(o) != 1 || o[0].Select.CurrentValue != "" || len(o[0].Select.Options.Grouped) != 1 || len(o[0].Select.Options.Grouped[0].Options) != 2 {
		t.Errorf("a new chat's options are %s", testcheck.JSON(t, o))
	}
	if _, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: s.SessionID, Prompt: words("m-1", "Hello")}); err == nil || !strings.Contains(err.Error(), "Pick a model") {
		t.Errorf("got %v", err)
	}
	if o := g.pick(s.SessionID, modelOption, "shed/rose-1"); len(o) != 2 || o[1].Select.CurrentValue != noEffort || len(o[1].Select.Options.Ungrouped) != 3 {
		t.Errorf("with a model they are %s", testcheck.JSON(t, o))
	}
	g.pick(s.SessionID, effortOption, "high")
	if o := g.pick(s.SessionID, modelOption, "shed/fern-1"); len(o) != 1 || o[0].Select.CurrentValue != "shed/fern-1" {
		t.Errorf("with the other model they are %s", testcheck.JSON(t, o))
	}
	g.until("the options", func(e model.AgentEvent) bool { _, ok := e.(model.OptionsListed); return ok })
}

// A try that fails takes back what streamed and says when the next goes;
// the turn then goes on.
func TestARetryTellsItsWait(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Text("Half a sent"), fake.StreamError{Type: "overloaded_error", Message: "Overloaded"}},
		fake.Reply{fake.Text("A whole sentence.")})
	if _, err := g.ask(g.chat(), "m-1", "Say something"); err != nil {
		t.Fatal(err)
	}
	var lost []model.RequestLost
	again := 0
	for _, e := range g.all() {
		switch e := e.(type) { //nolint:gochecksumtype // only these
		case model.RequestLost:
			lost = append(lost, e)
		case model.RequestAgain:
			if e.Sent {
				again++
			}
		}
	}
	if len(lost) != 1 || lost[0].Why != "Overloaded" || lost[0].Again.IsZero() || len(lost[0].Drop) != 1 || again != 1 {
		t.Errorf("lost %+v, again %d", lost, again)
	}
	if it := g.items(); len(it) != 1 || it[0].Text != "A whole sentence." {
		t.Errorf("got %+v", it)
	}
}

// A turn that fails for good says why, without the key, and Continue goes
// on after it with no new message.
func TestAFailedTurnGoesOn(t *testing.T) {
	refusal := fake.HTTPError{Status: 401, Body: `{"type":"error","error":{"type":"authentication_error","message":"no such key: ` + madeUp + `"}}`}
	g := newGarden(t, refusal, refusal, // the key goes in the other header too
		fake.Reply{fake.Text("Good morning.")})
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "Hello")
	failed, ok := errors.AsType[*acp.Error](err)
	if !ok || !strings.Contains(string(failed.Data), "the server refused the key") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(string(failed.Data), madeUp) || strings.Contains(g.log.String(), madeUp) {
		t.Error("the key is in the error or the log")
	}
	wait, err := g.Continue(t.Context(), sid)
	testcheck.NoErr(t, err)
	if r, err := wait(t.Context()); err != nil || r.StopReason != acp.StopReasonEndTurn {
		t.Errorf("got %+v, %v", r, err)
	}
	if it := g.items(); len(it) != 1 || it[0].Text != "Good morning." {
		t.Errorf("got %+v", it)
	}
}

// A command that is left running is a row of its own with its output, and
// deshi begins a turn by itself when it ends.
func TestACommandInTheBackground(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Command{Command: "echo watering; for i in $(seq 200); do test -e stop && exit 0; sleep 0.1; done", Wait: 1}},
		fake.Reply{fake.Text("It waters on.")},
		fake.Reply{fake.Text("The watering is over.")})
	sid := g.chat()
	if _, err := g.ask(sid, "m-1", "Water the garden"); err != nil {
		t.Fatal(err)
	}
	g.until("the command in the background", func(e model.AgentEvent) bool {
		bg := call(e).BackgroundCommand
		return bg != nil && bg.State == model.RunRunning && strings.Contains(bg.Output, "watering")
	})
	if row := g.items()[0]; row.Text != "```\nwatering\n```" || !strings.Contains(g.sent(), `<job id=\"c1\" status=\"running\"`) {
		t.Errorf("only the model should get the job handoff, showed %q", row.Text)
	}
	g.clear()
	testcheck.Write(t, filepath.Join(g.folder, "stop"), "")
	g.until("its end", func(e model.AgentEvent) bool {
		bg := call(e).BackgroundCommand
		return bg != nil && bg.State == model.RunDone
	})
	g.until("the end of deshi's own turn", func(e model.AgentEvent) bool {
		end, ok := e.(model.TurnEnded)
		return ok && end.Went != nil && end.Went.End == model.TurnDone && end.Went.Output > 0
	})
	if strings.Count(g.sent(), `<job id=\"c1\" status=\"completed\" exit=\"0\"`) != 1 {
		t.Error("expected one completion notice for the model")
	}
	if !slices.ContainsFunc(g.all(), func(e model.AgentEvent) bool { s, ok := e.(model.TurnStarted); return ok && s.Shown }) {
		t.Error("its start wasn't told")
	}
}

// Stop on a command in the background ends it, and no turn of deshi's
// follows.
func TestStopABackgroundCommand(t *testing.T) {
	g := newGarden(t,
		fake.Reply{fake.Command{Command: "sleep 50", Wait: 1}},
		fake.Reply{fake.Text("It sleeps.")})
	sid := g.chat()
	if _, err := g.ask(sid, "m-1", "Sleep"); err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, it := range g.items() {
		if it.BackgroundCommand != nil {
			id = it.BackgroundCommand.ID
		}
	}
	testcheck.NoErr(t, Harness{}.EndTask(t.Context(), g.Call, string(sid), id))
	g.until("its end", func(e model.AgentEvent) bool {
		bg := call(e).BackgroundCommand
		return bg != nil && bg.State == model.RunStopped
	})
}

// Stop ends the turn, with its command, as cancelled.
func TestStopATurn(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Command{Command: "echo digging; sleep 50", Wait: 60}})
	sid := g.chat()
	wait, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-1", "Dig")})
	testcheck.NoErr(t, err)
	g.until("the live output", func(e model.AgentEvent) bool {
		return call(e).Status == "in_progress" && strings.Contains(call(e).Text, "digging")
	})
	testcheck.NoErr(t, g.Cancel(t.Context(), &acp.CancelNotification{SessionID: sid}))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if r, err := wait(ctx); err != nil || r.StopReason != acp.StopReasonCancelled {
		t.Errorf("got %+v, %v", r, err)
	}
	last := g.items()
	if row := last[len(last)-1]; row.Status != "failed" || row.Text != "Stopped\n\n```\ndigging\n```" {
		t.Errorf("the command's row is %+v", row)
	}
}

// A message into a turn that runs is taken with the next request; one after
// it isn't.
func TestSteer(t *testing.T) {
	hold := make(chan struct{})
	g := newGarden(t, fake.Reply{fake.Text("I start"), fake.Silence(hold)}, fake.Reply{fake.Text("Roses, then.")})
	sid := g.chat()
	asked := len(g.server.Requests()) // for the list of models
	wait, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-1", "Plant something")})
	testcheck.NoErr(t, err)
	g.until("the reply", func(e model.AgentEvent) bool { p, ok := e.(model.MessagePiece); return ok && p.Text != "" })
	taken := make(chan bool, 1)
	go func() {
		ok, err := g.Steer(t.Context(), sid, words("m-2", "Roses"))
		taken <- ok && err == nil
	}()
	time.AfterFunc(100*time.Millisecond, func() { close(hold) }) // the message waits for the reply's end
	if !<-taken {
		t.Error("the message wasn't taken")
	}
	if r, err := wait(t.Context()); err != nil || r.StopReason != acp.StopReasonEndTurn {
		t.Errorf("got %+v, %v", r, err)
	}
	if ok, err := g.Steer(t.Context(), sid, words("m-3", "Tulips")); ok || err != nil {
		t.Errorf("a message after the turn: %v, %v", ok, err)
	}
	if n := len(g.server.Requests()) - asked; n != 2 {
		t.Errorf("%d requests", n)
	}
}

// A Stop that comes while a message waits for a turn that is over counts for
// the turn the message was to start: it doesn't.
func TestAStopBetweenTwoTurns(t *testing.T) {
	g := newGarden(t)
	s, err := g.session(g.chat())
	testcheck.NoErr(t, err)
	asked := len(g.server.Requests())
	waits := s.expect("m-1", true)
	s.stop()
	_, err = s.send(t.Context(), harness.Prompt{ID: "m-1", Text: "Roses"}, waits)
	if _, unsent := errors.AsType[unsentError](err); !unsent {
		t.Errorf("got %v", err)
	}
	if n := len(g.server.Requests()); n != asked {
		t.Errorf("%d requests", n-asked)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.answers) != 0 {
		t.Errorf("%d answers wait", len(s.answers))
	}
}

// What Nushi adds goes as notes, a file by its path, an image made smaller.
func TestPrompt(t *testing.T) {
	var big bytes.Buffer
	testcheck.NoErr(t, png.Encode(&big, image.NewNRGBA(image.Rect(0, 0, 2400, 30))))
	p, err := prompt(append(words("m-1", "Look"),
		acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: "The branch is beds."}},
		acp.ContentBlock{Type: "resource_link", ResourceLink: &acp.ResourceLink{Name: "plan.txt", URI: "file:///tmp/a%20bed/plan.txt"}},
		acp.ContentBlock{Type: "image", Image: &acp.ImageContent{MimeType: "image/png", Data: base64.StdEncoding.EncodeToString(big.Bytes())}}))
	testcheck.NoErr(t, err)
	if p.ID != "m-1" || p.Text != "Look" || len(p.Notes) != 2 || p.Notes[0].Text != "The branch is beds." || p.Notes[1].Attrs[0] != [2]string{"path", "/tmp/a bed/plan.txt"} {
		t.Errorf("got %+v", p)
	}
	if size, _, err := image.DecodeConfig(bytes.NewReader(p.Images[0].Data)); err != nil || size.Width > maxEdge {
		t.Errorf("the image is %+v, %v", size, err)
	}
	if p, err := prompt([]acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "Name the garden"}}}); err != nil || p.Text != "Name the garden" || len(p.Notes) != 0 {
		t.Errorf("a prompt of Nushi's own is %+v, %v", p, err)
	}
}

// While another program works in the chat a message isn't taken, and Free
// says when it can go. What that one did is in the history told next.
func TestAnotherProgram(t *testing.T) {
	hold := make(chan struct{})
	g := newGarden(t, fake.Reply{fake.Text("One")}, fake.Reply{fake.Text("Two"), fake.Silence(hold)}, fake.Reply{fake.Text("Three")})
	sid := g.chat()
	if _, err := g.ask(sid, "m-1", "Count"); err != nil {
		t.Fatal(err)
	}
	other, err := harness.New(harness.Config{Home: Home(), Env: func(string) []string { return environ() }, Program: "The deshi CLI"})
	testcheck.NoErr(t, err)
	theirs, err := other.Open(t.Context(), string(sid))
	testcheck.NoErr(t, err)
	// Nushi hears that its turn is over just before the chat is let go of.
	testcheck.Wait(t, "Nushi to let go of the chat", func() bool {
		err = theirs.Send(t.Context(), harness.Prompt{Text: "Go on"})
		_, busy := errors.AsType[*harness.BusyError](err)
		return !busy
	})
	testcheck.NoErr(t, err)
	_, err = g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-2", "And then?")})
	busy, ok := errors.AsType[*InUseError](err)
	if !ok {
		t.Fatalf("got %v", err)
	}
	if program, _ := busy.InUse(); program != "The deshi CLI" {
		t.Errorf("it is %q", program)
	}
	if _, ok := errors.AsType[*InUseError](g.Free(t.Context(), sid)); !ok {
		t.Error("it is free already")
	}
	close(hold)
	testcheck.Wait(t, "the chat to be free", func() bool { return g.Free(t.Context(), sid) == nil })
	testcheck.NoErr(t, other.Close(t.Context()))
	if _, err := g.ask(sid, "m-2", "And then?"); err != nil {
		t.Fatal(err)
	}
	// Nushi's own message is left to the chat, which has it.
	if got := kinds(g.items()); !slices.Contains([]string{"user agent user agent" + " agent", "user agent user agent user agent"}, got) {
		t.Errorf("got %s", got)
	}
}

// A chat that is deleted is gone: opening it says so, and deleting it again
// is fine. The list has the folder's chats.
func TestListAndDelete(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Text("Yes.")})
	sid := g.chat()
	if _, err := g.ask(sid, "m-1", "Is it spring?"); err != nil {
		t.Fatal(err)
	}
	r, err := g.ListSessions(t.Context(), &acp.ListSessionsRequest{Cwd: g.folder})
	if err != nil || len(r.Sessions) != 1 || r.Sessions[0].SessionID != sid || r.Sessions[0].Title != "Is it spring?" {
		t.Errorf("listed %+v, %v", r, err)
	}
	for range 2 {
		if _, err := g.DeleteSession(t.Context(), &acp.DeleteSessionRequest{SessionID: sid}); err != nil {
			t.Error(err)
		}
	}
	if _, err := g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid}); !(Harness{}).Gone(err) {
		t.Errorf("opening it: %v", err)
	}
}

// Closing the agent ends the turn, whose message hears of it.
func TestCloseEndsATurn(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Command{Command: "sleep 50", Wait: 60}})
	sid := g.chat()
	wait, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: words("m-1", "Sleep")})
	testcheck.NoErr(t, err)
	g.until("the command", func(e model.AgentEvent) bool { return call(e).Status == "in_progress" })
	testcheck.NoErr(t, g.Stop(30*time.Second))
	if _, err := wait(t.Context()); err == nil {
		t.Error("the turn was done")
	}
}

func TestReady(t *testing.T) {
	t.Setenv("DESHI_HOME", t.TempDir())
	h := &Host{}
	if err := h.Ready(); err == nil || !strings.Contains(err.Error(), "Settings › Model providers") {
		t.Errorf("without a connection: %v", err)
	}
	if a, err := h.Open(environ, nil, nil, slog.New(slog.DiscardHandler)); err == nil {
		t.Errorf("opened %v", a)
	}
	t.Setenv("DESHI_HOME", "beds")
	if err := h.Ready(); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Errorf("with a relative folder: %v", err)
	}
}

//go:build unix

package e2e

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// deshiHome gives deshi a home of the test's, with a connection to a fake
// model server that plays script.
func deshiHome(t *testing.T, script ...fake.Step) *fake.Server {
	t.Helper()
	home := filepath.Join(t.TempDir(), "deshi")
	t.Setenv("DESHI_HOME", home)
	server := fake.New(script...)
	server.SetModels(fake.Model{ID: "rye-1", Name: "Rye", Window: 200_000, Output: 8000, Adaptive: true, Efforts: []string{"low", "high"}})
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	t.Cleanup(func() {
		for _, v := range server.Violations() {
			t.Errorf("the model server found: %s", v)
		}
	})
	lib, err := deshi.New(deshi.Config{Home: home, Env: func(string) []string { return deshiEnv() }, Program: "tests"})
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, lib.SaveConnection(deshi.Connection{Name: "oven", API: deshi.APIMessages, BaseURL: web.URL, KeyEnv: "BAKERY_KEY"}))
	_, err = lib.Refresh(t.Context(), "oven")
	testcheck.NoErr(t, err)
	return server
}

// saysOfOven changes deshiHome's connection in the library's own file, as the user
// may.
func saysOfOven(t *testing.T, change func(*deshi.Connection)) {
	t.Helper()
	lib, err := deshi.New(deshi.Config{Home: os.Getenv("DESHI_HOME"), Program: "tests"})
	testcheck.NoErr(t, err)
	all, err := lib.Connections()
	testcheck.NoErr(t, err)
	change(&all[0])
	testcheck.NoErr(t, lib.SaveConnection(all[0]))
}

// modelRequests is what the model was sent so far, without the requests for
// the list of models, of which deshiHome makes one.
func modelRequests(s *fake.Server) []fake.Request {
	return slices.DeleteFunc(s.Requests(), func(r fake.Request) bool { return !strings.HasSuffix(r.Path, "/messages") })
}

// deshiChat is a chat of deshi's on its model.
func deshiChat(a *app, folder string) string {
	id := a.start(&nushiv1.StartChatRequest{Agent: "deshi", Folder: folder})
	a.pick(id, "model", "oven/rye-1")
	return id
}

func (a *app) pick(id, option, value string) {
	a.t.Helper()
	must(a.c.SetConfigOption(a.t.Context(), connect.NewRequest(&nushiv1.SetConfigOptionRequest{ChatId: id, ConfigId: option, Value: value})))
	until(a.t, "the option "+option, func() bool {
		return slices.ContainsFunc(a.get(id).Config, func(o *nushiv1.ConfigOption) bool { return o.Id == option && o.Current == value })
	})
}

// The sidebar can name the current model without opening the chat. After
// a restart only its saved pick is known, and listing it must not wake it.
func TestDeshiListedModel(t *testing.T) {
	deshiHome(t)
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := deshiChat(a, t.TempDir())
	listed := func() *nushiv1.ChatStatus {
		for _, c := range must(a.c.ListChats(t.Context(), connect.NewRequest(&nushiv1.ListChatsRequest{}))).Chats {
			if c.Id == id {
				return c.Status
			}
		}
		t.Fatal("chat not listed")
		return nil
	}
	if m := listed().CurrentModel; m.GetValue() != "oven/rye-1" || m.GetName() != "Rye" || m.GetGroup() != "oven" {
		t.Errorf("live model: %v", m)
	}
	a = d.reopen(t)
	if st := listed(); !st.Asleep || st.CurrentModel.GetValue() != "oven/rye-1" {
		t.Errorf("after restart: %v", st)
	}
}

// A chat of deshi's: a turn with a command, its tokens, the context's
// size, the message the model gets; and the same after the daemon starts
// again, where it goes on.
func TestDeshi(t *testing.T) {
	server := deshiHome(t,
		fake.Reply{fake.Text("I look."), fake.Command{Command: "echo rye"}},
		fake.Reply{fake.Text("There is rye.")},
		fake.Reply{fake.Text("Yes, rye.")})
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := deshiChat(a, t.TempDir())
	a.pick(id, "effort", "high")
	a.say(id, "Which flour is here?")
	want := "USER_MESSAGE:Which flour is here?:\nAGENT_MESSAGE:I look.:\nTOOL_CALL:```\nrye\n```:completed\nAGENT_MESSAGE:There is rye.:"
	if got := transcript(a.get(id).Items); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if u := a.get(id).Usage; u.GetOutputTokens() == 0 || u.GetContextSize() != 200_000 || u.GetContextUsed() == 0 {
		t.Errorf("the usage is %v", u)
	}

	a = d.reopen(t)
	until(t, "the chat to be back", func() bool { return len(a.get(id).Config) == 2 && !a.get(id).Status.Busy })
	if got := transcript(a.get(id).Items); got != want {
		t.Errorf("after a restart\n%s\nwant\n%s", got, want)
	}
	if o := a.get(id).Config; o[0].Current != "oven/rye-1" || o[1].Current != "high" {
		t.Errorf("after a restart its options are %v", o)
	}
	a.say(id, "Sure?")
	if got := transcript(a.get(id).Items); got != want+"\nUSER_MESSAGE:Sure?:\nAGENT_MESSAGE:Yes, rye.:" {
		t.Errorf("then\n%s", got)
	}
	last := modelRequests(server)
	if body := string(last[len(last)-1].Body); !strings.Contains(body, "Which flour is here?") || !strings.Contains(body, "Sure?") {
		t.Errorf("the model got %s", body)
	}
	// The key is nowhere in what Nushi keeps.
	kept := os.DirFS(d.dataDir)
	testcheck.NoErr(t, fs.WalkDir(kept, ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		if b, err := fs.ReadFile(kept, path); err == nil && strings.Contains(string(b), deshiKey) {
			t.Errorf("the key is in %s", path)
		}
		return nil
	}))
}

// A turn that the daemon's end cut off says so after the restart, and goes
// on when told to, with no new message.
func TestDeshiGoesOnAfterARestart(t *testing.T) {
	deshiHome(t,
		fake.Reply{fake.Text("I bake."), fake.Command{Command: "echo hot; sleep 50", Wait: 60}},
		fake.Reply{fake.Text("Baked after all.")})
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := deshiChat(a, t.TempDir())
	a.send(id, "Bake")
	until(t, "the command's output", func() bool { return strings.Contains(transcript(a.get(id).Items), "hot") })
	if m := a.memory(); m.Chats[id] <= 0 || m.Transcripts[id] <= 0 {
		t.Errorf("a foreground command: %v", m)
	}
	a = d.reopen(t)
	until(t, "the end of the turn", func() bool {
		items := a.get(id).Items
		return !a.get(id).Status.Busy && len(items) > 0 && items[len(items)-1].Status == "turn_failed"
	})
	if got := transcript(a.get(id).Items); !strings.HasSuffix(got, "NOTICE:The turn was interrupted:turn_failed") || strings.Count(got, "Bake:") != 1 || strings.Count(got, "I bake.") != 1 || strings.Contains(got, "in_progress") {
		t.Errorf("after a restart\n%s", got)
	}
	must(a.c.ContinueTurn(t.Context(), connect.NewRequest(&nushiv1.ContinueTurnRequest{ChatId: id})))
	until(t, "the rest", func() bool { return strings.HasSuffix(transcript(a.get(id).Items), "AGENT_MESSAGE:Baked after all.:") })
}

// A command in the background is a row with a Stop; deshi hears of its end
// with its next request.
func TestDeshiStopsABackgroundCommand(t *testing.T) {
	deshiHome(t, fake.Reply{fake.Command{Command: "sleep 50", Wait: 1}}, fake.Reply{fake.Text("It proves.")})
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	id := deshiChat(a, t.TempDir())
	a.say(id, "Prove the dough")
	row := func() *nushiv1.Item {
		for _, it := range a.get(id).Items {
			if it.BackgroundCommand != nil {
				return it
			}
		}
		return nil
	}
	if row() == nil || a.get(id).Status.Background != 1 {
		t.Fatalf("it runs as %v", a.get(id).Items)
	}
	if m := a.memory(); m.Chats[id] <= 0 || m.Transcripts[id] <= 0 {
		t.Errorf("a background command: %v", m)
	}
	must(a.c.StopTask(t.Context(), connect.NewRequest(&nushiv1.StopTaskRequest{ChatId: id, CallId: row().Id})))
	until(t, "its end", func() bool { return row().BackgroundCommand.State == "stopped" && a.get(id).Status.Background == 0 })
	if m := a.memory(); len(m.Chats) != 0 || m.Transcripts[id] <= 0 {
		t.Errorf("after Stop: %v", m)
	}
}

// Without a connection no chat starts, and the app hears what to do.
func TestDeshiWithoutAConnection(t *testing.T) {
	t.Setenv("DESHI_HOME", t.TempDir())
	a := open(t, startDaemon(t, t.TempDir(), &acptest.History{}))
	_, err := a.c.StartChat(t.Context(), connect.NewRequest(&nushiv1.StartChatRequest{Agent: "deshi", Folder: t.TempDir()}))
	if err == nil || !strings.Contains(err.Error(), "Settings › Model providers") {
		t.Errorf("got %v", err)
	}
}

// A message that waits to go into a turn of deshi's own when that one is
// stopped goes back to the queue, and to deshi with the next message.
func TestDeshiStopsBeforeItHasTheMessage(t *testing.T) {
	hold := make(chan struct{})
	server := deshiHome(t,
		fake.Reply{fake.Command{Command: "for i in $(seq 200); do test -e risen && exit 0; sleep 0.1; done", Wait: 1}},
		fake.Reply{fake.Text("It rises.")},
		fake.Reply{fake.Text("It has risen."), fake.Silence(hold), fake.Command{Command: "echo hot; sleep 50", Wait: 60}},
		fake.Reply{fake.Text("Shaped.")},
		fake.Reply{fake.Text("With seeds.")})
	a := open(t, startDaemon(t, t.TempDir(), &acptest.History{}))
	folder := t.TempDir()
	id := deshiChat(a, folder)
	a.say(id, "Prove the dough")
	testcheck.Write(t, filepath.Join(folder, "risen"), "")
	shows := func(text string) {
		t.Helper()
		until(t, text, func() bool { return strings.Contains(transcript(a.get(id).Items), text) })
	}
	shows("It has risen.")
	a.send(id, "Add seeds")
	shows("Add seeds")
	close(hold)
	shows("hot")
	r := must(a.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: id, TakeBack: true})))
	until(t, "the end of the turn", func() bool { return !a.get(id).Status.Busy })
	if got := transcript(a.get(id).Items); strings.Contains(got, "Add seeds") || !strings.HasSuffix(got, "NOTICE:Stopped:cancelled") {
		t.Errorf("after the Stop\n%s", got)
	}
	if q := a.get(id).Queue.GetMessages(); r.Message != nil || len(q) != 1 || q[0].Text != "Add seeds" {
		t.Errorf("it gave back %v, the queue is %v", r.Message, q)
	}
	a.send(id, "Shape it")
	shows("With seeds.")
	if last := modelRequests(server); !strings.Contains(string(last[len(last)-1].Body), "Add seeds") || len(a.get(id).Queue.GetMessages()) != 0 {
		t.Errorf("the model got %s", last[len(last)-1].Body)
	}
}

// Deshi is set up in the app alone: a connection by its address and where
// its key is, its models, a chat, and what leads back when the key is
// refused. No answer, event or file of Nushi's has the key.
func TestDeshiIsSetUpInTheApp(t *testing.T) {
	refusal := fake.HTTPError{Status: 401, Body: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`}
	server := fake.New(fake.Reply{fake.Text("Two loaves.")}, refusal, refusal) // twice: the key goes in the other header too
	server.SetModels(fake.Model{ID: "rye-1", Name: "Rye", Window: 200_000, Output: 8000})
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	t.Setenv("DESHI_HOME", t.TempDir())
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	ctx := t.Context()
	if l := must(a.c.ListConnections(ctx, connect.NewRequest(&nushiv1.ListConnectionsRequest{}))); len(l.Connections) != 0 || l.Problem != "" {
		t.Errorf("at first: %v", l)
	}
	saved := must(a.c.SaveConnection(ctx, connect.NewRequest(&nushiv1.SaveConnectionRequest{Add: true,
		Connection: &nushiv1.Connection{Name: "oven", Api: "messages", BaseUrl: web.URL + "/v1", KeyEnv: "BAKERY_KEY"}}))).Connection
	if saved.BaseUrl != web.URL || saved.ModelsUrl != web.URL+"/v1/models" {
		t.Errorf("saved as %v", saved)
	}
	id := a.start(&nushiv1.StartChatRequest{Agent: "deshi", Folder: t.TempDir()})
	if o := a.get(id).Config; len(o) != 1 || o[0].Current != "" || len(o[0].Values) != 0 {
		t.Errorf("before the test its options are %v", o)
	}
	if r := must(a.c.TestConnection(ctx, connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "oven"}))); r.Models != 1 || r.Problem != "" {
		t.Errorf("the test says %v", r)
	}
	until(t, "the chat to offer the model", func() bool { return len(a.get(id).Config[0].Values) == 1 })
	if v := a.get(id).Config[0].Values[0]; v.Group != "oven" || v.Name != "Rye" {
		t.Errorf("the model is %v", v)
	}
	a.pick(id, "model", "oven/rye-1")
	a.say(id, "How many?")
	a.send(id, "And now?")
	last := func() *nushiv1.Item { items := a.get(id).Items; return items[len(items)-1] }
	until(t, "the refusal", func() bool { return last().Status == "turn_failed" })
	if o := last().Options; len(o) != 1 || o[0].Id != "connections" || !strings.Contains(last().Text, "refused the key") {
		t.Errorf("the refusal is %v", last())
	}
	must(a.c.DeleteConnection(ctx, connect.NewRequest(&nushiv1.DeleteConnectionRequest{Name: "oven"})))
	if o := a.get(id).Config[0]; o.Current != "oven/rye-1" || len(o.Values) != 1 {
		t.Errorf("the chat lost its pick: %v", o)
	}
	if _, err := openAt(t, d.devices).c.ListConnections(ctx, connect.NewRequest(&nushiv1.ListConnectionsRequest{})); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("a phone got %v", err)
	}
}

// The mark that counts down to the next try goes with a Stop, also from
// what Nushi keeps of the chat.
func TestDeshiStopsAWaitForTheNextTry(t *testing.T) {
	b := newBakery(t, fake.HTTPError{Status: 529, Header: http.Header{"Retry-After": {"40"}}, Body: `{"type":"error","error":{"type":"overloaded_error","message":"busy"}}`})
	b.send(b.id, "Bake")
	b.sees("Overloaded, trying again")
	must(b.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: b.id})))
	b.shows(b.id, "USER_MESSAGE:Bake:", "NOTICE:Stopped:cancelled")
}

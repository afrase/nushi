package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/afrase/nushi/internal/features/agents"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/shellenv"
	"github.com/afrase/nushi/internal/testcheck"
)

// fakeConnections keep one connection, and its key as the key store would.
type fakeConnections struct {
	saved model.Connection
	key   string
	add   bool
	err   error
}

func (f *fakeConnections) Connections() ([]model.Connection, error) {
	return []model.Connection{f.saved}, f.err
}

func (f *fakeConnections) SaveConnection(c model.Connection, key []byte, add bool) (model.Connection, error) {
	if f.err != nil {
		return model.Connection{}, f.err
	}
	c.HasKey = len(key) > 0
	f.saved, f.key, f.add = c, string(key), add
	return c, nil
}

func (f *fakeConnections) Prompts() (deshis, nushis string) {
	return "You bake in {{.Folder}}.", "This chat runs in a bakery."
}

func (f *fakeConnections) DeleteConnection(string) error { return f.err }

func (f *fakeConnections) TestConnection(context.Context, string) (model.ConnectionTest, error) {
	return model.ConnectionTest{Models: 3, Problem: "The server refused the key", NoList: true, Failure: model.FailedKeyRefused}, f.err
}

func (f *fakeConnections) SignInChatGPT(ctx context.Context, name string) (c model.Connection, problem string, err error) {
	if name == "slow" {
		<-ctx.Done()
		return model.Connection{}, "", ctx.Err()
	}
	f.saved = model.Connection{Name: name, ChatGPT: &model.ChatGPT{SignedIn: true, Email: "rye@bakery.example", UsagePage: "https://usage.example"}}
	return f.saved, "only for now", f.err
}

func (f *fakeConnections) SignOutChatGPT(context.Context, string) error {
	if f.err == nil {
		f.saved.ChatGPT.SignedIn = false
	}
	return f.err
}

// A pasted key goes to the key store's side alone: no answer has it, and
// the log neither, also when the call fails.
func TestAConnectionsKeyIsNeverTold(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	key := "sk-" + "moss-0123456789"
	f := &fakeConnections{}
	c := client(t, New(Services{Connections: f}))
	req := &nushiv1.SaveConnectionRequest{Add: true, Key: []byte(key), Connection: &nushiv1.Connection{Name: "greenhouse", Api: "messages",
		BaseUrl: "https://green.example", Typed: []*nushiv1.TypedModel{{Id: "moss-1", Window: 5, Output: 2}}}}
	saved, err := c.SaveConnection(t.Context(), connect.NewRequest(req))
	testcheck.NoErr(t, err)
	if f.key != key || !f.add || f.saved.BaseURL != "https://green.example" || f.saved.Typed[0] != (model.TypedModel{ID: "moss-1", Window: 5, Output: 2}) {
		t.Errorf("saved %+v", f.saved)
	}
	listed, err := c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{}))
	testcheck.NoErr(t, err)
	if got := listed.Msg.Connections; len(got) != 1 || !got[0].HasKey || got[0].Typed[0].Output != 2 || listed.Msg.Prompt != "This chat runs in a bakery." || listed.Msg.DeshisPrompt != "You bake in {{.Folder}}." {
		t.Errorf("listed %v", got)
	}
	tested, err := c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "greenhouse"}))
	testcheck.NoErr(t, err)
	if m := tested.Msg; m.Models != 3 || m.Problem != "The server refused the key" || !m.NoList || m.Failure != "key_refused" {
		t.Errorf("tested %v", m)
	}
	f.err = errors.New("the key store is locked")
	_, failed := c.SaveConnection(t.Context(), connect.NewRequest(req))
	if connect.CodeOf(failed) != connect.CodeFailedPrecondition || !strings.Contains(failed.Error(), "locked") {
		t.Fatalf("a save that failed: %v", failed)
	}
	// One that can't be read doesn't hide the others.
	if listed, err = c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{})); err != nil || len(listed.Msg.Connections) != 1 || listed.Msg.Problem != "the key store is locked" {
		t.Errorf("listed %v, %v", listed, err)
	}
	for what, text := range map[string]string{"an answer": saved.Msg.String() + listed.Msg.String(), "the error": failed.Error(), "the log": log.String()} {
		if strings.Contains(text, key) {
			t.Errorf("the key is in %s: %s", what, text)
		}
	}
	if !strings.Contains(log.String(), "SaveConnection") {
		t.Errorf("nothing was logged: %s", log.String())
	}
}

// An app before API 190 sends the one API that it knows and leaves Anthropic's
// address out. That chooses nothing, and undoes no choice. A newer one's word counts.
func TestAnOlderAppChoosesNoAPI(t *testing.T) {
	f := &fakeConnections{}
	c := client(t, New(Services{Connections: f}))
	save := func(r *nushiv1.SaveConnectionRequest) model.Connection {
		t.Helper()
		_, err := c.SaveConnection(t.Context(), connect.NewRequest(r))
		testcheck.NoErr(t, err)
		return f.saved
	}
	older := func(rows ...*nushiv1.TypedModel) *nushiv1.SaveConnectionRequest {
		return &nushiv1.SaveConnectionRequest{Connection: &nushiv1.Connection{Name: "greenhouse", Api: "messages", Typed: rows}}
	}
	if got := save(older(&nushiv1.TypedModel{Id: "moss-1"})); got.API != "" || got.BaseURL != "https://api.anthropic.com" || got.Typed[0].API != "" {
		t.Errorf("a new one is %+v", got)
	}
	newer := older(&nushiv1.TypedModel{Id: "moss-1", Api: "chat"})
	newer.ChoosesApis = true
	if got := save(newer); got.API != "messages" || got.BaseURL != "" || got.Typed[0].API != "chat" {
		t.Errorf("a newer app's is %+v", got)
	}
	if got := save(older(&nushiv1.TypedModel{Id: "fern-1"}, &nushiv1.TypedModel{Id: "moss-1", Window: 5})); got.API != "messages" || got.Typed[0].API != "" ||
		got.Typed[1] != (model.TypedModel{ID: "moss-1", Window: 5, API: "chat"}) {
		t.Errorf("then an older app's is %+v", got)
	}
	newer.Connection.Api = ""
	if got := save(newer); got.API != "" {
		t.Errorf("automatic again it is %+v", got)
	}
}

// agesAsked is an environment that notes how old a reading each Refresh takes.
type agesAsked struct {
	agents.Env
	ages []time.Duration
}

func (e *agesAsked) Refresh(_ context.Context, age time.Duration) { e.ages = append(e.ages, age) }

// Asking every server at once reads the login shell once: each would wait
// for the reading before it. One asked for by itself reads it anew.
func TestATestReadsTheEnvironmentWhenItMay(t *testing.T) {
	env := &agesAsked{Env: shellenv.Off(nil)}
	f := &fakeConnections{saved: model.Connection{Name: "greenhouse", KeyEnv: "GREEN_KEY"}}
	c := client(t, New(Services{Connections: f, Agents: agents.New(nil, nil, env)}))
	for _, recent := range []bool{true, false} {
		_, err := c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "greenhouse", RecentEnvironment: recent}))
		testcheck.NoErr(t, err)
	}
	if !slices.Equal(env.ages, []time.Duration{time.Minute, 0}) {
		t.Errorf("it took readings of %v", env.ages)
	}
}

// A daemon without the agent says so.
func TestNoConnections(t *testing.T) {
	c := client(t, New(Services{}))
	_, list := c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{}))
	_, save := c.SaveConnection(t.Context(), connect.NewRequest(&nushiv1.SaveConnectionRequest{}))
	_, del := c.DeleteConnection(t.Context(), connect.NewRequest(&nushiv1.DeleteConnectionRequest{}))
	_, test := c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{}))
	_, in := c.SignInChatGPT(t.Context(), connect.NewRequest(&nushiv1.SignInChatGPTRequest{}))
	_, out := c.SignOutChatGPT(t.Context(), connect.NewRequest(&nushiv1.SignOutChatGPTRequest{}))
	for _, err := range []error{list, save, del, test, in, out} {
		if connect.CodeOf(err) != connect.CodeUnimplemented {
			t.Errorf("got %v", err)
		}
	}
}

// A sign-in to ChatGPT says who is signed in, a failed one why, and one that the user
// gives up ends.
func TestSignInToChatGPT(t *testing.T) {
	f := &fakeConnections{}
	c := client(t, New(Services{Connections: f}))
	in, err := c.SignInChatGPT(t.Context(), connect.NewRequest(&nushiv1.SignInChatGPTRequest{Name: "plan"}))
	testcheck.NoErr(t, err)
	want := &nushiv1.ChatGPT{SignedIn: true, Email: "rye@bakery.example", UsagePage: "https://usage.example"}
	if got := in.Msg; got.Connection.GetName() != "plan" || !proto.Equal(got.Connection.GetChatGpt(), want) || got.Problem != "only for now" {
		t.Errorf("signed in: %v", got)
	}
	_, err = c.SignOutChatGPT(t.Context(), connect.NewRequest(&nushiv1.SignOutChatGPTRequest{Name: "plan"}))
	testcheck.NoErr(t, err)
	list, err := c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{}))
	testcheck.NoErr(t, err)
	if on := list.Msg.Connections[0].GetChatGpt(); on == nil || on.SignedIn || on.Email == "" {
		t.Errorf("signed out: %v", on)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err = c.SignInChatGPT(ctx, connect.NewRequest(&nushiv1.SignInChatGPTRequest{Name: "slow"})); connect.CodeOf(err) != connect.CodeDeadlineExceeded {
		t.Errorf("given up: %v", err)
	}
	f.err = errors.New("The sign-in was declined in the browser")
	_, err = c.SignInChatGPT(t.Context(), connect.NewRequest(&nushiv1.SignInChatGPTRequest{Name: "plan"}))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "declined") {
		t.Errorf("declined: %v", err)
	}
}

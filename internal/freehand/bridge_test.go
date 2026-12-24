package freehand

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
)

// fakeFreehand mimics `freehand acp` 0.1.3 over in-memory pipes, creating
// and reloading $FREEHAND_HOME/sessions/<sid>/config.json on disk.
type fakeFreehand struct {
	acp.UnimplementedAgent
	home     string
	client   *acp.ClientConn
	mu       sync.Mutex
	nextID   int
	loaded   map[string]map[string]any
	replays  int
	failLoad error
	native   bool
	blockCh  chan struct{}
	inPrompt chan struct{}
	// ask, when set, is asked of the client during a prompt, and its
	// answer kept in answer.
	ask    *acp.CreateElicitationRequest
	answer *acp.CreateElicitationResponse
	// cancelled gets each session a session/cancel names, when set.
	cancelled chan acp.SessionID
	// prompted, when set, runs in each prompt before it is answered.
	prompted func(context.Context, acp.SessionID)
	// failPrompt, when set, is what a prompt fails with.
	failPrompt error
	// loadServers is the MCP servers each session/load gave, in order.
	loadServers [][]acp.MCPServer
	// loading, when set, gets each session/load as it starts, and the
	// load then waits until holdLoad is closed (when set).
	loading  chan acp.SessionID
	holdLoad chan struct{}
	// quitLoad has a session/load replay one update and then end the
	// connection unanswered, as `freehand acp` exits 0 when a long
	// chat's replay overruns its output (docs/facts/freehand.md); how
	// and said are then how the process ended and what it said (ended).
	quitLoad  bool
	how, said string
	// waiting, when set, gets the text of each prompt "wait" once it
	// waits, as `freehand acp` does in a long turn, until its session's
	// Stop (stops, by session; stopSeq, where each session's last Stop
	// came, cancels a prompt read before it whose handler runs after).
	waiting chan string
	stops   map[acp.SessionID]chan struct{}
	stopSeq map[acp.SessionID]uint64
}

// ended is how the fake's process ended, as Child.Ended says it.
func (f *fakeFreehand) ended() (how, said string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.how, f.said
}

func (f *fakeFreehand) Cancel(ctx context.Context, n *acp.CancelNotification) error {
	if f.cancelled != nil {
		f.cancelled <- n.SessionID
	}
	seq, _ := acp.SequenceFromContext(ctx)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopSeq == nil {
		f.stopSeq, f.stops = map[acp.SessionID]uint64{}, map[acp.SessionID]chan struct{}{}
	}
	f.stopSeq[n.SessionID] = seq
	if stop := f.stops[n.SessionID]; stop != nil {
		close(stop)
		delete(f.stops, n.SessionID)
	}
	return nil
}

// wait is a "wait" prompt's turn: it ends cancelled at its session's
// Stop.
func (f *fakeFreehand) wait(ctx context.Context, sid acp.SessionID) (*acp.PromptResponse, error) {
	seq, _ := acp.SequenceFromContext(ctx)
	f.mu.Lock()
	if f.stopSeq == nil {
		f.stopSeq, f.stops = map[acp.SessionID]uint64{}, map[acp.SessionID]chan struct{}{}
	}
	if seq < f.stopSeq[sid] {
		f.mu.Unlock()
		return &acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	}
	stop := make(chan struct{})
	f.stops[sid] = stop
	f.mu.Unlock()
	if f.waiting != nil {
		f.waiting <- "wait"
	}
	select {
	case <-stop:
		return &acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func newFakeFreehand(home string) *fakeFreehand {
	return &fakeFreehand{home: home, loaded: map[string]map[string]any{}}
}

func (f *fakeFreehand) Initialize(_ context.Context, _ *acp.InitializeRequest) (*acp.InitializeResponse, error) {
	return &acp.InitializeResponse{
		ProtocolVersion: 1,
		AgentInfo:       &acp.Implementation{Name: "freehand", Version: "0.1.3"},
		AgentCapabilities: &acp.AgentCapabilities{
			LoadSession: true,
		},
	}, nil
}

func (f *fakeFreehand) NewSession(_ context.Context, req *acp.NewSessionRequest) (*acp.NewSessionResponse, error) {
	f.mu.Lock()
	f.nextID++
	sid := fmt.Sprintf("20261208-000001-a1b2c%d", f.nextID)
	f.mu.Unlock()
	dir := filepath.Join(f.home, "sessions", sid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	cfg := map[string]any{
		"provider":         "openai-responses",
		"model":            "meadow-1",
		"reasoning_effort": "high",
		"api_base":         "https://api.openai.com/v1",
		"workdir":          req.Cwd,
	}
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o600); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.loaded[sid] = cfg
	f.mu.Unlock()
	resp := &acp.NewSessionResponse{SessionID: acp.SessionID(sid)}
	if f.native {
		resp.ConfigOptions = []acp.SessionConfigOption{{
			ID: "model", Name: "Model", Category: acp.SessionConfigOptionCategoryModel, Type: "select",
			Select: &acp.SessionConfigSelect{
				CurrentValue: "native-1",
				Options:      acp.SessionConfigSelectOptions{Ungrouped: []acp.SessionConfigSelectOption{{Value: "native-1", Name: "Native 1"}}},
			},
		}}
	}
	return resp, nil
}

func (f *fakeFreehand) LoadSession(ctx context.Context, req *acp.LoadSessionRequest) (*acp.LoadSessionResponse, error) {
	if f.loading != nil {
		f.loading <- req.SessionID
	}
	if f.holdLoad != nil {
		<-f.holdLoad
	}
	f.mu.Lock()
	fail, quit := f.failLoad, f.quitLoad
	f.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	if quit {
		_ = f.client.SessionUpdate(ctx, &acp.SessionNotification{
			SessionID: req.SessionID,
			Update: acp.SessionUpdate{
				SessionUpdate:    "user_message_chunk",
				UserMessageChunk: &acp.ContentChunk{Content: acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: "replayed"}}},
			},
		})
		_ = f.client.Close()
		return nil, errors.New("gone")
	}
	sid := string(req.SessionID)
	raw, err := os.ReadFile(filepath.Join(f.home, "sessions", sid, "config.json"))
	if err != nil {
		return nil, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Session not found."}
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.loaded[sid] = cfg
	f.replays++
	f.loadServers = append(f.loadServers, req.MCPServers)
	f.mu.Unlock()
	// Emit a replayed message chunk as real `freehand acp` does on session/load.
	_ = f.client.SessionUpdate(ctx, &acp.SessionNotification{
		SessionID: req.SessionID,
		Update: acp.SessionUpdate{
			SessionUpdate: "agent_message_chunk",
			AgentMessageChunk: &acp.ContentChunk{
				Content: acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: "replayed"}},
			},
		},
	})
	return &acp.LoadSessionResponse{}, nil
}

func (f *fakeFreehand) SetSessionConfigOption(_ context.Context, req *acp.SetSessionConfigOptionRequest) (*acp.SetSessionConfigOptionResponse, error) {
	val := ""
	if req.ValueID != nil {
		val = string(req.ValueID.Value)
	}
	return &acp.SetSessionConfigOptionResponse{
		ConfigOptions: []acp.SessionConfigOption{{
			ID: req.ConfigID, Name: "Model", Category: acp.SessionConfigOptionCategoryModel, Type: "select",
			Select: &acp.SessionConfigSelect{
				CurrentValue: acp.SessionConfigValueID(val),
				Options:      acp.SessionConfigSelectOptions{Ungrouped: []acp.SessionConfigSelectOption{{Value: acp.SessionConfigValueID(val), Name: val}}},
			},
		}},
	}, nil
}

func (f *fakeFreehand) Prompt(ctx context.Context, req *acp.PromptRequest) (*acp.PromptResponse, error) {
	if len(req.Prompt) == 1 && req.Prompt[0].Text != nil && req.Prompt[0].Text.Text == "wait" {
		return f.wait(ctx, req.SessionID)
	}
	if f.ask != nil {
		answer, err := f.client.CreateElicitation(ctx, f.ask)
		if err != nil {
			return nil, err
		}
		f.mu.Lock()
		f.answer = answer
		f.mu.Unlock()
	}
	if f.inPrompt != nil {
		close(f.inPrompt)
	}
	if f.blockCh != nil {
		<-f.blockCh
	}
	if f.prompted != nil {
		f.prompted(ctx, req.SessionID)
	}
	if f.failPrompt != nil {
		return nil, f.failPrompt
	}
	return &acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

// teal answers every form as Nushi's question card would, accepted with
// one field.
func teal(*acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	return &acp.CreateElicitationResponse{Accept: &acp.ElicitationAcceptAction{
		Content: map[string]acp.ElicitationContentValue{"color": {String: new("teal")}},
	}}, nil
}

func startBridgeTest(t *testing.T, home string, fake *fakeFreehand, list func(context.Context) ([]modelEntry, error)) (*acp.AgentConn, *acptest.Client) {
	t.Helper()
	conn, rec, _ := startBridge(t, home, fake, list, io.Discard)
	return conn, rec
}

// updates are the kinds of the updates the client has, but the commands
// each session begins with.
func updates(rec *acptest.Client) (kinds []string) {
	for _, n := range rec.Updates() {
		if k := n.Update.SessionUpdate; k != "available_commands_update" {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// startBridge is startBridgeTest with the bridge's own lines to errOut,
// that also gives what is closed once Serve has returned.
func startBridge(t *testing.T, home string, fake *fakeFreehand, list func(context.Context) ([]modelEntry, error), errOut io.Writer) (*acp.AgentConn, *acptest.Client, <-chan struct{}) {
	t.Helper()
	child, _ := fakeChild(t, fake)
	c := acptest.Connect(t, func(in io.Reader, out io.Writer) {
		Serve(in, out, Config{Home: home, ListModels: list, ErrOut: errOut, StartChild: child})
	})
	c.AnswerForms(teal)
	return c.AgentConn, c.Client, c.Served()
}

// fakeChild is a StartChild of a `freehand acp` that is fake, in the
// test's process: it ends with its connection, as one ServeBridge kills
// then; die ends each started as a crash would, its output gone.
func fakeChild(t *testing.T, fake *fakeFreehand) (start func(acp.Client) (Child, error), die func()) {
	t.Helper()
	var mu sync.Mutex
	var ends []func()
	start = func(client acp.Client) (Child, error) {
		bToFReader, bToFWriter := io.Pipe()
		fToBReader, fToBWriter := io.Pipe()
		fc := acp.NewClientConn(bToFReader, fToBWriter, func(c *acp.ClientConn) acp.Agent {
			fake.client = c
			return fake
		})
		conn := acp.NewAgentConn(fToBReader, bToFWriter, func(*acp.AgentConn) acp.Client { return client })
		end := func() { _, _ = fc.Close(), fToBWriter.Close() }
		mu.Lock()
		ends = append(ends, end)
		mu.Unlock()
		go func() {
			<-conn.Done()
			end()
		}()
		t.Cleanup(func() { _ = conn.Close(); end() })
		return Child{Conn: conn, Ended: fake.ended}, nil
	}
	die = func() {
		mu.Lock()
		defer mu.Unlock()
		for _, end := range ends {
			end()
		}
	}
	return start, die
}

func TestBridgeOffersAndSwitchesModelAndEffort(t *testing.T) {
	home := t.TempDir()
	cacheJSON := `{"models":{"meadow-2":{"display_name":"Meadow Two","context_window":256000}},"efforts":{"openai":{"meadow-1":"low medium high","meadow-2":"low medium"}}}`
	if err := os.WriteFile(filepath.Join(home, "models.json"), []byte(cacheJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	fake := newFakeFreehand(home)
	conn, rec := startBridgeTest(t, home, fake, func(context.Context) ([]modelEntry, error) {
		return []modelEntry{
			{ID: "meadow-1", Name: "Meadow One"},
			{ID: "meadow-2", Name: "Meadow Two"},
		}, nil
	})
	ctx := context.Background()
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ns.ConfigOptions) != 2 || ns.ConfigOptions[0].ID != "model" || ns.ConfigOptions[0].Select.CurrentValue != "meadow-1" {
		t.Fatalf("new session configOptions = %+v", ns.ConfigOptions)
	}
	if ns.ConfigOptions[1].ID != "reasoning_effort" || ns.ConfigOptions[1].Select.CurrentValue != "high" {
		t.Fatalf("effort option = %+v", ns.ConfigOptions[1])
	}

	// Switch to meadow-2: effort ("high") should fit down to "medium", context_window to 256000,
	// and the reload's replayed update must be suppressed.
	setResp, err := conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
		SessionID: ns.SessionID,
		ConfigID:  "model",
		ValueID:   &acp.SetSessionConfigOptionRequestValueID{Value: "meadow-2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if setResp.ConfigOptions[0].Select.CurrentValue != "meadow-2" {
		t.Errorf("model = %q, want meadow-2", setResp.ConfigOptions[0].Select.CurrentValue)
	}
	if setResp.ConfigOptions[1].Select.CurrentValue != "medium" {
		t.Errorf("fitted effort = %q, want medium", setResp.ConfigOptions[1].Select.CurrentValue)
	}
	if got := updates(rec); len(got) != 0 {
		t.Errorf("reload replay leaked %v to client", got)
	}
	fake.mu.Lock()
	loaded := fake.loaded[string(ns.SessionID)]
	fake.mu.Unlock()
	if loaded["model"] != "meadow-2" || loaded["reasoning_effort"] != "medium" || loaded["context_window"] != float64(256000) {
		t.Errorf("reloaded child config = %+v", loaded)
	}

	// Switch effort to low.
	setResp, err = conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
		SessionID: ns.SessionID,
		ConfigID:  "reasoning_effort",
		ValueID:   &acp.SetSessionConfigOptionRequestValueID{Value: "low"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if setResp.ConfigOptions[1].Select.CurrentValue != "low" {
		t.Errorf("effort = %q, want low", setResp.ConfigOptions[1].Select.CurrentValue)
	}
}

// A change of model reloads the session in Freehand with the MCP servers
// the client gave it, opened or loaded: a load that left them out would
// take Nushi's tools from the chat (docs/facts/freehand.md).
func TestBridgeReloadKeepsTheSessionsMCPServers(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, _ := startBridgeTest(t, home, fake, func(context.Context) ([]modelEntry, error) {
		return []modelEntry{{ID: "meadow-1", Name: "Meadow 1"}, {ID: "meadow-2", Name: "Meadow 2"}}, nil
	})
	ctx := context.Background()
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	tools := []acp.MCPServer{{Stdio: &acp.MCPServerStdio{Name: "nushi", Command: "/bin/tools", Args: []string{"serve"},
		Env: []acp.EnvVariable{{Name: "TOOLS_KEY", Value: "made-up-key"}}}}}
	cwd := t.TempDir()
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: cwd, MCPServers: tools})
	if err != nil {
		t.Fatal(err)
	}
	set := func(model string) {
		t.Helper()
		if _, err := conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{SessionID: ns.SessionID, ConfigID: "model",
			ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: acp.SessionConfigValueID(model)}}); err != nil {
			t.Fatal(err)
		}
	}
	set("meadow-2")
	if _, err := conn.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: ns.SessionID, Cwd: cwd, MCPServers: tools}); err != nil {
		t.Fatal(err)
	}
	set("meadow-1")
	fake.mu.Lock()
	got := slices.Clone(fake.loadServers)
	fake.mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("%d loads, want the reload, the client's load and a reload", len(got))
	}
	for i, servers := range got {
		if !reflect.DeepEqual(servers, tools) {
			t.Errorf("load %d gave %+v, want the client's servers", i, servers)
		}
	}
}

func TestBridgeRefusesConfigDuringPromptAndRollsBackOnReloadFailure(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	fake.blockCh = make(chan struct{})
	fake.inPrompt = make(chan struct{})
	conn, _ := startBridgeTest(t, home, fake, func(context.Context) ([]modelEntry, error) {
		return []modelEntry{{ID: "meadow-1", Name: "Meadow 1"}, {ID: "meadow-2", Name: "Meadow 2"}}, nil
	})
	ctx := context.Background()
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	promptDone := make(chan error, 1)
	go func() {
		_, err := conn.Prompt(ctx, &acp.PromptRequest{
			SessionID: ns.SessionID,
			Prompt:    []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "hi"}}},
		})
		promptDone <- err
	}()
	<-fake.inPrompt
	if _, err := conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
		SessionID: ns.SessionID,
		ConfigID:  "model",
		ValueID:   &acp.SetSessionConfigOptionRequestValueID{Value: "meadow-2"},
	}); err == nil {
		t.Fatal("expected error changing model mid-prompt")
	}
	close(fake.blockCh)
	if err := <-promptDone; err != nil {
		t.Fatal(err)
	}

	// If child session/load fails, config.json must roll back to meadow-1.
	fake.mu.Lock()
	fake.failLoad = errors.New("reload failed")
	fake.mu.Unlock()
	if _, err := conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
		SessionID: ns.SessionID,
		ConfigID:  "model",
		ValueID:   &acp.SetSessionConfigOptionRequestValueID{Value: "meadow-2"},
	}); err == nil {
		t.Fatal("expected error when child reload fails")
	}
	raw, err := os.ReadFile(filepath.Join(home, "sessions", string(ns.SessionID), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg["model"] != "meadow-1" {
		t.Errorf("config not rolled back: %s", raw)
	}
}

func TestBridgePassesThroughNativeConfigOptions(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	fake.native = true
	conn, _ := startBridgeTest(t, home, fake, nil)
	ctx := context.Background()
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ns.ConfigOptions) != 1 || ns.ConfigOptions[0].Select.CurrentValue != "native-1" {
		t.Fatalf("expected native configOptions untouched, got %+v", ns.ConfigOptions)
	}
	resp, err := conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
		SessionID: ns.SessionID,
		ConfigID:  "model",
		ValueID:   &acp.SetSessionConfigOptionRequestValueID{Value: "native-2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ConfigOptions[0].Select.CurrentValue != "native-2" {
		t.Errorf("native passthrough got %q, want native-2", resp.ConfigOptions[0].Select.CurrentValue)
	}
}

// Nushi's initialize says it answers forms, and the bridge passes that
// on to Freehand unchanged, so a form Freehand asks for reaches Nushi
// and its answer comes back, not a method-not-found.
func TestBridgePassesFormsThrough(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	fake.ask = &acp.CreateElicitationRequest{
		Message: "Which color?",
		Form:    &acp.ElicitationFormMode{SessionID: "20261208-000001-a1b2c1"},
	}
	conn, rec := startBridgeTest(t, home, fake, nil)
	ctx := t.Context()
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{
		ProtocolVersion:    1,
		ClientCapabilities: &acp.ClientCapabilities{Elicitation: &acp.ElicitationCapabilities{Form: &acp.ElicitationFormCapabilities{}}},
	}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Prompt(ctx, &acp.PromptRequest{
		SessionID: ns.SessionID,
		Prompt:    []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "pick one"}}},
	}); err != nil {
		t.Fatal(err)
	}
	var asked []string
	for _, f := range rec.Forms() {
		asked = append(asked, f.Message)
	}
	fake.mu.Lock()
	answer := fake.answer
	fake.mu.Unlock()
	if !slices.Equal(asked, []string{"Which color?"}) {
		t.Errorf("Nushi was asked %q", asked)
	}
	if answer == nil || answer.Accept == nil || *answer.Accept.Content["color"].String != "teal" {
		t.Errorf("Freehand got %+v", answer)
	}
}

// within fails the test unless ch is closed, or sends, within 10 s: a
// bound on a hang, not a wait the test leans on.
func within[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("no %s", what)
		var zero T
		return zero
	}
}

// startedBridge is a bridge on a fake Freehand, initialized, so the
// fake runs and fake.client is its connection to the bridge.
func startedBridge(t *testing.T, fake *fakeFreehand) (*acp.AgentConn, <-chan struct{}) {
	t.Helper()
	conn, _, served := startBridge(t, t.TempDir(), fake, nil, io.Discard)
	if _, err := conn.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	return conn, served
}

// A session/cancel from Nushi reaches Freehand, naming the session.
func TestBridgePassesCancelThrough(t *testing.T) {
	fake := newFakeFreehand(t.TempDir())
	fake.cancelled = make(chan acp.SessionID, 1)
	conn, _ := startedBridge(t, fake)
	if err := conn.Cancel(t.Context(), &acp.CancelNotification{SessionID: "20261208-000001-a1b2c1"}); err != nil {
		t.Fatal(err)
	}
	if got := within(t, fake.cancelled, "cancel at Freehand"); got != "20261208-000001-a1b2c1" {
		t.Errorf("Freehand cancelled %q", got)
	}
}

// Freehand gone (its connection ended, as when `freehand acp` exits),
// the bridge closes Nushi's connection and Serve returns, so the chat
// sees its agent end rather than wait on a bridge with nothing behind
// it.
func TestBridgeEndsWhenFreehandExits(t *testing.T) {
	fake := newFakeFreehand(t.TempDir())
	conn, served := startedBridge(t, fake)
	_ = fake.client.Close()
	within(t, conn.Done(), "end of Nushi's connection")
	within(t, served, "return from Serve")
}

// Nushi gone (the bridge's input ended), Serve shuts Freehand down,
// ending its connection (its input closed, as Freehand takes for the
// end), and returns.
func TestBridgeShutsFreehandDownWhenNushiGoes(t *testing.T) {
	fake := newFakeFreehand(t.TempDir())
	conn, served := startedBridge(t, fake)
	_ = conn.Close()
	within(t, served, "return from Serve")
	within(t, fake.client.Done(), "end of Freehand's connection")
}

// A second pick while the first is still being applied (its reload under
// way) is refused as that, not as a prompt running, and the first goes
// through.
func TestBridgeRefusesASecondPickWhileTheFirstReloads(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, _ := startBridgeTest(t, home, fake, func(context.Context) ([]modelEntry, error) {
		return []modelEntry{{ID: "meadow-1", Name: "Meadow 1"}, {ID: "meadow-2", Name: "Meadow 2"}}, nil
	})
	ctx := t.Context()
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	fake.loading, fake.holdLoad = make(chan acp.SessionID, 1), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		_, err := conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
			SessionID: ns.SessionID, ConfigID: "reasoning_effort",
			ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: "low"},
		})
		first <- err
	}()
	within(t, fake.loading, "the first pick's reload")
	_, err = conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
		SessionID: ns.SessionID, ConfigID: "reasoning_effort",
		ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: "medium"},
	})
	if e, ok := errors.AsType[*acp.Error](err); !ok || e.Message != "A model or effort change is already being applied; try again once it's done." {
		t.Errorf("second pick = %v", err)
	}
	close(fake.holdLoad)
	if err := within(t, first, "the first pick's answer"); err != nil {
		t.Errorf("first pick = %v", err)
	}
}

// Nushi gone while a pick's reload is under way, the old config.json is
// back before Serve returns, and so before the bridge's process can end:
// Serve waits for the client's connection to end, which waits for its
// handlers (acp-go's conn), the pick's rollback among them.
func TestBridgePutsAPickBackBeforeItEnds(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, _, served := startBridge(t, home, fake, func(context.Context) ([]modelEntry, error) {
		return []modelEntry{{ID: "meadow-1", Name: "Meadow 1"}, {ID: "meadow-2", Name: "Meadow 2"}}, nil
	}, io.Discard)
	ctx := t.Context()
	if _, err := conn.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(ctx, &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	fake.loading, fake.holdLoad = make(chan acp.SessionID, 1), make(chan struct{})
	t.Cleanup(func() { close(fake.holdLoad) })
	go func() {
		_, _ = conn.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
			SessionID: ns.SessionID, ConfigID: "model",
			ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: "meadow-2"},
		})
	}()
	within(t, fake.loading, "the pick's reload")
	_ = conn.Close()
	within(t, served, "return from Serve")
	raw, err := os.ReadFile(filepath.Join(home, "sessions", string(ns.SessionID), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg["model"] != "meadow-1" {
		t.Errorf("config.json once Serve returned: %s", raw)
	}
}

// Nushi gone while `freehand models` runs, Serve cancels the fetch and
// returns only once it has ended, and the cancelled fetch says nothing:
// nothing the bridge started writes to its stderr, which its caller may
// close, once Serve has returned. ended is set by the fetch and read once
// Serve has returned with nothing to order the two but Serve's wait for
// the fetch, so without that wait the race detector fails the test even
// when the fetch happens to end first.
func TestServeEndsTheModelsFetchBeforeItReturns(t *testing.T) {
	listing, finished := make(chan struct{}), make(chan struct{})
	var ended bool
	stderr := &syncBuffer{}
	home := t.TempDir()
	conn, _, served := startBridge(t, home, newFakeFreehand(home), func(ctx context.Context) ([]modelEntry, error) {
		defer close(finished)
		close(listing)
		<-ctx.Done()
		ended = true
		return nil, ctx.Err()
	}, stderr)
	if _, err := conn.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	within(t, listing, "the models fetch")
	_ = conn.Close()
	within(t, served, "return from Serve")
	if !ended {
		t.Error("Serve returned while the models fetch ran")
	}
	within(t, finished, "the models fetch's end")
	if got := stderr.String(); got != "" {
		t.Errorf("stderr %q", got)
	}
}

// openedSession is a bridge on fake, initialized, with a session open,
// its own lines to errOut.
func openedSession(t *testing.T, home string, fake *fakeFreehand, errOut io.Writer) (*acp.AgentConn, acp.SessionID, <-chan struct{}) {
	t.Helper()
	conn, _, served := startBridge(t, home, fake, func(context.Context) ([]modelEntry, error) {
		return []modelEntry{{ID: "meadow-1", Name: "Meadow 1"}}, nil
	}, errOut)
	if _, err := conn.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	return conn, ns.SessionID, served
}

// Freehand quitting while Nushi loads a session (a reopen), the load
// answers with how it quit and what it said, not the connection's end;
// quitting with 0 and saying nothing, as a long chat's replay makes it,
// adds that such a chat still resumes in a terminal.
func TestBridgeSaysWhyFreehandQuitLoadingAChat(t *testing.T) {
	for _, tc := range []struct{ how, said, want string }{
		{"exit 0", "", "Freehand quit while loading the chat (exit 0). Freehand can fail to load a long chat; it still resumes with freehand --resume in a terminal."},
		{"exit 1", "Error: no such model", "Freehand quit while loading the chat (exit 1: Error: no such model)."},
		{"SIGKILL", "", "Freehand quit while loading the chat (SIGKILL)."},
	} {
		t.Run(tc.how, func(t *testing.T) {
			home := t.TempDir()
			fake := newFakeFreehand(home)
			conn, sid, _ := openedSession(t, home, fake, io.Discard)
			fake.mu.Lock()
			fake.quitLoad, fake.how, fake.said = true, tc.how, tc.said
			fake.mu.Unlock()
			_, err := conn.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid, Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
			if e, ok := errors.AsType[*acp.Error](err); !ok || e.Message != tc.want {
				t.Errorf("load = %v", err)
			}
		})
	}
}

// syncBuffer is a buffer the bridge's goroutines may write as a test
// reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Freehand quitting while it reloads a session for a pick, the old
// config.json is back, the bridge ends (so the chat sees its agent quit
// and reopens it), and its last stderr line, which the chat shows as why,
// says Freehand quit and that the pick wasn't applied.
func TestBridgeEndsSayingWhyFreehandQuitApplyingAPick(t *testing.T) {
	stderr := &syncBuffer{}
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, sid, served := openedSession(t, home, fake, stderr)
	fake.mu.Lock()
	fake.quitLoad, fake.how = true, "exit 0"
	fake.mu.Unlock()
	if _, err := conn.SetSessionConfigOption(t.Context(), &acp.SetSessionConfigOptionRequest{
		SessionID: sid, ConfigID: "reasoning_effort",
		ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: "low"},
	}); err == nil {
		t.Error("the pick went through")
	}
	within(t, conn.Done(), "end of Nushi's connection")
	within(t, served, "return from Serve")
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	want := "Freehand quit while loading the chat (exit 0), so the effort change wasn't applied. Freehand can fail to load a long chat; it still resumes with freehand --resume in a terminal"
	if last := lines[len(lines)-1]; last != want {
		t.Errorf("last stderr line %q", last)
	}
	raw, err := os.ReadFile(filepath.Join(home, "sessions", string(sid), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg["reasoning_effort"] != "high" {
		t.Errorf("config.json not put back: %s", raw)
	}
}

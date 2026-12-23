package freehand

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/model"
)

// writeFill leaves session sid's two numbers where Freehand keeps them: the
// context's size in .state/meta.json and the model's window in config.json,
// null for a model Freehand doesn't know.
func writeFill(t *testing.T, home string, sid acp.SessionID, used int, window any) {
	t.Helper()
	dir := filepath.Join(home, "sessions", string(sid))
	cfg := map[string]any{}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err == nil {
		err = json.Unmarshal(raw, &cfg)
	}
	if err != nil {
		t.Error(err)
		return
	}
	cfg["context_window"] = window
	writeFillFile(t, filepath.Join(dir, "config.json"), cfg)
	writeFillFile(t, filepath.Join(dir, ".state", "meta.json"), map[string]any{"last_context_tokens": used, "cost_known": false})
}

func writeFillFile(t *testing.T, path string, v any) {
	t.Helper()
	raw, _ := json.Marshal(v)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Error(err)
	}
}

// fills are the usage_updates the client has.
func fills(rec *acptest.Client) []sessionUsage {
	var out []sessionUsage
	for _, n := range rec.Updates() {
		u := n.Update.UsageUpdate
		if n.Update.SessionUpdate != "usage_update" || u == nil {
			continue
		}
		s := sessionUsage{used: u.Used, size: u.Size}
		if u.Cost != nil && u.Cost.Currency == "USD" {
			s.cost, s.costed = u.Cost.Amount, true
		}
		out = append(out, s)
	}
	return out
}

// usageBridge is a bridge on a fake Freehand with one session opened.
func usageBridge(t *testing.T, fake *fakeFreehand, home string) (*acp.AgentConn, *acptest.Client, acp.SessionID) {
	t.Helper()
	conn, rec, _ := startBridge(t, home, fake, func(context.Context) ([]modelEntry, error) {
		return []modelEntry{{ID: "meadow-1", Name: "Meadow One"}, {ID: "meadow-2", Name: "Meadow Two"}}, nil
	}, io.Discard)
	if _, err := conn.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	ns, err := conn.NewSession(t.Context(), &acp.NewSessionRequest{Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}})
	if err != nil {
		t.Fatal(err)
	}
	return conn, rec, ns.SessionID
}

func say(t *testing.T, conn *acp.AgentConn, sid acp.SessionID) {
	t.Helper()
	if _, err := conn.Prompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: []acp.ContentBlock{}}); err != nil {
		t.Fatal(err)
	}
}

// A turn's answer comes after how full the context is, when Freehand's
// files say both numbers, and only when they have changed.
func TestBridgeSaysHowFullTheContextIs(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	var used int
	var window any
	fake.prompted = func(_ context.Context, sid acp.SessionID) {
		if used > 0 {
			writeFill(t, home, sid, used, window)
		}
	}
	conn, rec, sid := usageBridge(t, fake, home)
	for _, turn := range []struct {
		what   string
		used   int
		window any
		want   []sessionUsage
	}{
		{"no model call yet", 0, nil, nil},
		{"a model Freehand knows no window of", 900, nil, nil},
		{"both known", 1200, 200000, []sessionUsage{{used: 1200, size: 200000}}},
		{"nothing new", 1200, 200000, []sessionUsage{{used: 1200, size: 200000}}},
		{"grown", 1500, 200000, []sessionUsage{{used: 1200, size: 200000}, {used: 1500, size: 200000}}},
	} {
		used, window = turn.used, turn.window
		say(t, conn, sid)
		if got := fills(rec); !slices.Equal(got, turn.want) {
			t.Errorf("%s: fills = %v, want %v", turn.what, got, turn.want)
		}
	}
}

// A long turn's fill is said as its tools finish, not only at its end.
func TestBridgeSaysTheFillAsToolsFinish(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, rec, sid := usageBridge(t, fake, home)
	fake.prompted = func(ctx context.Context, sid acp.SessionID) {
		writeFill(t, home, sid, 500, 1000)
		for _, status := range []acp.ToolCallStatus{acp.ToolCallStatusInProgress, acp.ToolCallStatusCompleted} {
			if err := fake.client.SessionUpdate(ctx, &acp.SessionNotification{SessionID: sid, Update: acp.SessionUpdate{
				SessionUpdate: "tool_call_update", ToolCallUpdate: &acp.ToolCallUpdate{ToolCallID: "c1", Status: status},
			}}); err != nil {
				t.Error(err)
			}
		}
		// The bridge reads the files after it passed the update on: wait for
		// what it read before the next model call's numbers replace it.
		for end := time.Now().Add(10 * time.Second); len(fills(rec)) == 0 && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		writeFill(t, home, sid, 800, 1000)
	}
	say(t, conn, sid)
	var got []string
	for _, n := range rec.Updates() {
		got = append(got, n.Update.SessionUpdate)
	}
	if want := []string{"tool_call_update", "tool_call_update", "usage_update", "usage_update"}; !slices.Equal(got, want) {
		t.Errorf("updates = %v, want %v", got, want)
	}
	if got, want := fills(rec), []sessionUsage{{used: 500, size: 1000}, {used: 800, size: 1000}}; !slices.Equal(got, want) {
		t.Errorf("fills = %v, want %v", got, want)
	}
}

// A reopened chat is told its fill at once, after the replay: a terminal
// may have added turns since.
func TestBridgeSaysTheFillOfALoadedSession(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, rec, sid := usageBridge(t, fake, home)
	writeFill(t, home, sid, 4000, 8000)
	if _, err := conn.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid, Cwd: t.TempDir(), MCPServers: []acp.MCPServer{}}); err != nil {
		t.Fatal(err)
	}
	updates := rec.Updates()
	if len(updates) == 0 || updates[len(updates)-1].Update.SessionUpdate != "usage_update" {
		t.Fatalf("updates = %+v, want the replay and then a usage_update", updates)
	}
	if got, want := fills(rec), []sessionUsage{{used: 4000, size: 8000}}; !slices.Equal(got, want) {
		t.Errorf("fills = %v, want %v", got, want)
	}
}

// Another model has another window: a pick says the fill against it.
func TestBridgeSaysTheFillAgainAfterAModelPick(t *testing.T) {
	home := t.TempDir()
	writeFillFile(t, filepath.Join(home, "models.json"),
		map[string]any{"models": map[string]any{"meadow-2": map[string]any{"context_window": 256000}}})
	fake := newFakeFreehand(home)
	conn, rec, sid := usageBridge(t, fake, home)
	fake.prompted = func(_ context.Context, sid acp.SessionID) { writeFill(t, home, sid, 1000, 128000) }
	say(t, conn, sid)
	if _, err := conn.SetSessionConfigOption(t.Context(), &acp.SetSessionConfigOptionRequest{
		SessionID: sid, ConfigID: "model", ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: "meadow-2"},
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := fills(rec), []sessionUsage{{used: 1000, size: 128000}, {used: 1000, size: 256000}}; !slices.Equal(got, want) {
		t.Errorf("fills = %v, want %v", got, want)
	}
}

// befores are what the usage_updates say the session had cost before a turn.
func befores(rec *acptest.Client) []float64 {
	var out []float64
	for _, n := range rec.Updates() {
		if u := n.Update.UsageUpdate; n.Update.SessionUpdate == "usage_update" && u != nil {
			if cost, ok := model.SpentBefore(u.Meta); ok {
				out = append(out, cost)
			}
		}
	}
	return out
}

// A session's cost is said with the context, once a model call was made, and
// each turn's end says what had been spent before it, though the turn failed
// or changed nothing. Neither when Freehand doesn't know the cost.
func TestBridgeSaysTheCost(t *testing.T) {
	home := t.TempDir()
	fake := newFakeFreehand(home)
	conn, rec, sid := usageBridge(t, fake, home)
	path := filepath.Join(home, "sessions", string(sid), ".state", "meta.json")
	writeFillFile(t, path, map[string]any{"input_tokens": 0, "cost_usd": 0.0, "cost_known": true})
	half, more := sessionUsage{cost: 0.5, costed: true}, sessionUsage{cost: 0.75, costed: true}
	for _, turn := range []struct {
		what   string
		meta   map[string]any
		fail   error
		want   []sessionUsage
		before []float64
	}{
		{"the first call", map[string]any{"input_tokens": 100, "cost_usd": 0.5, "cost_known": true}, nil,
			[]sessionUsage{half}, []float64{0}},
		{"the next", map[string]any{"input_tokens": 200, "cost_usd": 0.75}, nil,
			[]sessionUsage{half, more}, []float64{0, 0.5}},
		{"a turn that failed before any call", map[string]any{"input_tokens": 200, "cost_usd": 0.75}, errors.New("no quota"),
			[]sessionUsage{half, more, more}, []float64{0, 0.5, 0.75}},
		{"the cost lost in the turn", map[string]any{"input_tokens": 300, "cost_usd": 0.75, "cost_known": false}, nil,
			[]sessionUsage{half, more, more, {}}, []float64{0, 0.5, 0.75, 0.75}},
		{"unknown from the start", map[string]any{"input_tokens": 400, "cost_usd": 0.75, "cost_known": false}, nil,
			[]sessionUsage{half, more, more, {}}, []float64{0, 0.5, 0.75, 0.75}},
	} {
		fake.prompted = func(context.Context, acp.SessionID) { writeFillFile(t, path, turn.meta) }
		fake.failPrompt = turn.fail
		_, err := conn.Prompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: []acp.ContentBlock{}})
		if (err != nil) != (turn.fail != nil) {
			t.Fatalf("%s: %v", turn.what, err)
		}
		if got, before := fills(rec), befores(rec); !slices.Equal(got, turn.want) || !slices.Equal(before, turn.before) {
			t.Errorf("%s: told %+v before %v, want %+v before %v", turn.what, got, before, turn.want, turn.before)
		}
	}
}

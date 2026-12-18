package codexmcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/codex-acp-go/appserver"
	"github.com/afrase/codex-acp-go/appserver/appservertest"

	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// projectLayer is a project's .codex/config.toml layer, with config.
func projectLayer(config string) map[string]any {
	return map[string]any{"name": map[string]any{"type": "project", "dotCodexFolder": "/p/.codex"}, "version": "v", "config": json.RawMessage(config)}
}

func statusOf(name, auth string, toolsError any) map[string]any {
	return map[string]any{"name": name, "runtimeStatus": nil, "pluginId": nil, "httpOrigin": nil, "serverInfo": nil, "serverCapabilities": nil,
		"toolListMeta": nil, "tools": map[string]any{}, "toolsError": toolsError, "resources": []any{}, "resourceTemplates": []any{}, "authStatus": auth}
}

func checked(got []model.MCPServer) []string {
	var out []string
	for _, sv := range got {
		out = append(out, sv.Scope+" "+sv.Name+" "+sv.State+" "+sv.Detail)
	}
	return out
}

// Check reads the thread-less status list as states: connected, a sign-in
// wanted, failed in Codex's words without the server's values; a server
// that is off, or that a project's hides, isn't reported, and a project's
// own aren't checked.
func TestCheckSaysEachServersState(t *testing.T) {
	f := appservertest.New()
	readAs(f,
		projectLayer(`{"mcp_servers":{"recipe-box":{"command":"bake"},"flour-scale":{"command":"weigh"}}}`),
		userLayer(`{"mcp_servers":{"oven-timer":{"command":"bake","env":{"BAKE_TOKEN":"s3cret-oven"}},`+
			`"seed-catalog":{"url":"http://h/mcp","http_headers":{"X-Garden":"rose-secret"}},"off-proofer":{"command":"x","enabled":false},`+
			`"broken-mixer":{"command":"mix"},"flour-scale":{"command":"weigh"}}}`),
		map[string]any{"name": map[string]any{"type": "system", "file": "/etc/codex/config.toml"}, "version": "v",
			"config": json.RawMessage(`{"mcp_servers":{"pantry":{"url":"https://pantry.example/mcp"}}}`)},
	)
	pages := map[string]any{
		"": map[string]any{"data": []any{
			statusOf("oven-timer", "unsupported", nil),
			statusOf("seed-catalog", "notLoggedIn", "MCP startup failed: handshaking with MCP server failed: Auth required"),
			statusOf("off-proofer", "unsupported", nil),
		}, "nextCursor": "2"},
		"2": map[string]any{"data": []any{
			statusOf("broken-mixer", "unsupported", "MCP startup failed: No such file or directory (os error 2)\nwith BAKE_TOKEN s3cret-oven"),
			statusOf("flour-scale", "unsupported", nil),
			statusOf("pantry", "bearerToken", "MCP startup failed: header rose-secret refused"),
			statusOf("plugin-helper", "unsupported", nil),
		}, "nextCursor": nil},
	}
	f.On("mcpServerStatus/list", func(params json.RawMessage) (any, error) {
		var p struct {
			Detail, Cursor string
		}
		_ = json.Unmarshal(params, &p)
		if p.Detail != "toolsAndAuthOnly" {
			return nil, &appserver.Error{Code: appserver.CodeInvalidParams, Message: "detail " + p.Detail}
		}
		return pages[p.Cursor], nil
	})
	got, err := fakeCodex(f).Check(context.Background(), "/p")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"project flour-scale unknown " + notChecked,
		"project recipe-box unknown " + notChecked,
		"user oven-timer connected ",
		"user seed-catalog needs_auth ",
		"user broken-mixer failed No such file or directory (os error 2)",
		"other pantry failed header rose-secret refused",
		"other plugin-helper connected ",
	}
	slices.Sort(want[:2])
	g := checked(got)
	slices.Sort(g[:2])
	if !slices.Equal(g, want) {
		t.Errorf("checked\n%s\nwant\n%s", strings.Join(g, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(strings.Join(g, " "), "s3cret") {
		t.Errorf("a value shows: %q", g)
	}
	if spec := f.Spec(); !slices.Contains(spec.Env, "CODEX_HOME="+codex.Home()) || !strings.HasPrefix(filepath.Base(filepath.Dir(spec.Dir)), tempPrefix) {
		t.Errorf("checked in %s with %q", spec.Dir, spec.Env)
	}
}

// A server's words lose its own values; an unrelated server's are not
// known here and features/mcp masks them.
func TestACheckHidesTheServersValues(t *testing.T) {
	f := appservertest.New()
	readAs(f, userLayer(`{"mcp_servers":{"pantry":{"url":"http://h/mcp","http_headers_helper":"print-pantry-key","bearer_token":"tok-1234","oauth":{"client_secret":"cs-5678"}}}}`))
	f.On("mcpServerStatus/list", appservertest.Reply(map[string]any{"data": []any{
		statusOf("pantry", "oAuth", "MCP startup failed: print-pantry-key tok-1234 cs-5678 abc"),
	}, "nextCursor": nil}))
	got, err := fakeCodex(f).Check(context.Background(), "/p")
	if err != nil || len(got) != 1 || got[0].Detail != "•••• •••• •••• abc" {
		t.Errorf("checked %+v, %v", got, err)
	}
}

// The check waits as long as Codex gives its slowest enabled server to
// start, and says so when that passes; Codex's own refusal is its words,
// which the log doesn't get.
func TestACheckThatFailsSaysWhy(t *testing.T) {
	layers := func(config string) []layer {
		var l layer
		testcheck.NoErr(t, json.Unmarshal([]byte(`{"name":{"type":"user","profile":null},"config":`+config+`}`), &l))
		return []layer{l}
	}
	for config, want := range map[string]time.Duration{
		`{}`: 45 * time.Second,
		`{"mcp_servers":{"a":{"startup_timeout_sec":60.5},"b":{"startup_timeout_ms":9000}}}`:                 75500 * time.Millisecond,
		`{"mcp_servers":{"a":{"startup_timeout_sec":600,"enabled":false},"b":{"startup_timeout_ms":40000}}}`: 55 * time.Second,
		`{"mcp_servers":{"a":{"startup_timeout_sec":900}}}`:                                                  5 * time.Minute,
	} {
		if got := checkBound(layers(config)); got != want {
			t.Errorf("%s: bound %v, want %v", config, got, want)
		}
	}

	slow := appservertest.New()
	readAs(slow, userLayer(`{"mcp_servers":{"oven-timer":{"command":"bake"}}}`))
	slow.On("mcpServerStatus/list", func(json.RawMessage) (any, error) {
		<-slow.Exited() // never answers: the check's time passes
		return nil, errors.New("gone")
	})
	// The short bound is this case's alone: the cases after it answer at
	// once, and under load even that takes longer than a millisecond.
	restore := func() { startupDefault, checkSlack = 30*time.Second, 15*time.Second }
	t.Cleanup(restore)
	startupDefault, checkSlack = 0, time.Millisecond
	_, err := fakeCodex(slow).Check(context.Background(), "/p")
	restore()
	if err == nil || err.Error() != "Codex's check took longer than 0 s" {
		t.Errorf("too long: %v", err)
	}

	f := appservertest.New()
	readAs(f, userLayer(`{}`))
	f.On("mcpServerStatus/list", appservertest.Fail(appserver.CodeInternal, "failed to reload config: /h/config.toml:2:1: bad \"s3cret\"", nil))
	_, err = fakeCodex(f).Check(context.Background(), "/p")
	if q, ok := errors.AsType[*codexError](err); !ok || q.Logged() != "Codex's check failed" ||
		err.Error() != `Codex's check failed: failed to reload config: /h/config.toml:2:1: bad "••••"` {
		t.Errorf("refused: %v", err)
	}
	f = appservertest.New()
	readAs(f, userLayer(`{}`))
	if _, err := fakeCodex(f).Check(context.Background(), "/p"); err == nil || err.Error() != "Codex 0.163.0 can't check its MCP servers for Nushi: update Codex" {
		t.Errorf("too old: %v", err)
	}
	// Codex 0.172.0's words for a detail it doesn't know.
	f = appservertest.New()
	readAs(f, userLayer(`{}`))
	f.On("mcpServerStatus/list", appservertest.Fail(appserver.CodeInvalidRequest,
		"Invalid request: unknown variant `toolsAndAuthOnly`, expected `full`", nil))
	if _, err := fakeCodex(f).Check(context.Background(), "/p"); err == nil || err.Error() != "Codex 0.163.0 can't check its MCP servers for Nushi: update Codex" {
		t.Errorf("too old, in Codex's words: %v", err)
	}
}

// A server a higher layer than yours has too (a profile's, a managed
// one) is checked on that layer's row, the one Codex uses (rows), not on
// your hidden one.
func TestACheckGoesToTheRowCodexUses(t *testing.T) {
	f := appservertest.New()
	readAs(f,
		map[string]any{"name": map[string]any{"type": "user", "file": "/h/garden.config.toml", "profile": "garden"}, "version": "v",
			"config": json.RawMessage(`{"mcp_servers":{"oven-timer":{"command":"bake"}}}`)},
		userLayer(`{"mcp_servers":{"oven-timer":{"command":"bake"},"seed-catalog":{"command":"sow"}}}`),
	)
	f.On("mcpServerStatus/list", appservertest.Reply(map[string]any{"data": []any{
		statusOf("oven-timer", "unsupported", nil), statusOf("seed-catalog", "unsupported", nil),
	}, "nextCursor": nil}))
	got, err := fakeCodex(f).Check(context.Background(), "/p")
	if g := checked(got); err != nil || !slices.Equal(g, []string{"other oven-timer connected ", "user seed-catalog connected "}) {
		t.Errorf("checked %q, %v", g, err)
	}
}

// selfCodex is Codex run as this test binary, a fake codex that records
// how it was run in record (fakeCodexCLI), failing when fail; its
// app-server, a fake, lists layers.
func selfCodex(t *testing.T, record string, fail bool, layers ...map[string]any) Codex {
	t.Helper()
	self, err := os.Executable()
	testcheck.NoErr(t, err)
	env := append(os.Environ(), fakeCLI+"="+record)
	if fail {
		env = append(env, fakeCLI+"_FAIL=1")
	}
	if layers == nil {
		layers = []map[string]any{userLayer(`{}`)}
	}
	return Codex{Run: func() (model.AgentRun, error) { return model.AgentRun{CLI: self, Env: env}, nil },
		spawn: func(spec appserver.Spec) (appserver.Proc, error) {
			f := appservertest.New()
			readAs(f, layers...)
			return f.Spawn(spec)
		}}
}

// Log in and Log out run Codex's own `codex mcp login|logout -- NAME` in
// an empty temp folder on Codex's home; a failure says Codex's last line,
// which the log doesn't get.
func TestSignInIsCodexsOwn(t *testing.T) {
	ctx := context.Background()
	record := filepath.Join(t.TempDir(), "ran")
	for _, c := range []struct {
		do   func(Codex) error
		args string
		fail string
	}{
		{func(c Codex) error { return c.Login(ctx, "/p", "recipe-box") }, "mcp login -- recipe-box",
			"signing in to recipe-box didn't finish: Error: OAuth login failed: token s3cret-oven-token refused"},
		{func(c Codex) error { return c.Logout(ctx, "/p", "-recipe-box") }, "mcp logout -- -recipe-box",
			"signing out of -recipe-box failed: Error: OAuth login failed: token s3cret-oven-token refused"},
	} {
		testcheck.NoErr(t, c.do(selfCodex(t, record, false)))
		b, err := os.ReadFile(record)
		testcheck.NoErr(t, err)
		lines := strings.Split(string(b), "\n")
		if lines[0] != c.args || !strings.Contains(filepath.Base(lines[1]), tempPrefix) || lines[2] != codex.Home() {
			t.Errorf("ran %q", lines)
		}
		if _, err := os.Stat(lines[1]); !os.IsNotExist(err) {
			t.Errorf("its folder is left: %v", err)
		}
		err = c.do(selfCodex(t, record, true))
		if q, ok := errors.AsType[*codexError](err); !ok || err.Error() != c.fail || strings.Contains(q.Logged(), "s3cret") {
			t.Errorf("failed with %v", err)
		}
	}
}

// A failure's words lose the Rust types Codex names and the repeat it
// adds (Codex 0.172.0's words for a URL server answering 401).
func TestAFailureIsSaidPlainly(t *testing.T) {
	ty := "[codex_rmcp_client::tool_list_changes::ToolListChanges<codex_rmcp_client::event_notification_transport::EventNotificationTransport<" +
		"rmcp::transport::worker::WorkerTransport<rmcp::transport::streamable_http_client::StreamableHttpClientWorker<" +
		"codex_rmcp_client::http_client_adapter::StreamableHttpClientAdapter>>>>]"
	said := "handshaking with MCP server failed: Send message error Transport " + ty + " error: unexpected server response: HTTP 401: , when send initialize request: " +
		"Send message error Transport " + ty + " error: unexpected server response: HTTP 401: , when send initialize request"
	for in, want := range map[string]string{
		said:                                     "handshaking with MCP server failed: unexpected server response: HTTP 401: , when send initialize request",
		"No such file or directory (os error 2)": "No such file or directory (os error 2)",
		"Environment variable SEED_TOKEN for MCP server 'x' is not set": "Environment variable SEED_TOKEN for MCP server 'x' is not set",
		"a: b: c": "a: b: c",
		"a: b: b": "a: b",
	} {
		if got := plain(in); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}

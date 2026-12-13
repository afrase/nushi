package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/features/trust"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
)

// mcpJSONAgent says a folder with a .mcp.json runs its servers, as
// Claude's trust check does.
type mcpJSONAgent struct{}

func (mcpJSONAgent) Runs(folder string) ([]model.FolderRun, string, error) {
	file := filepath.Join(folder, ".mcp.json")
	if _, err := os.Stat(file); err != nil {
		return nil, "", nil //nolint:nilerr // nothing to run
	}
	return []model.FolderRun{{File: file, What: "An MCP server", Command: "mail-server"}}, "key", nil
}
func (mcpJSONAgent) Key(string) string                      { return "key" }
func (mcpJSONAgent) Trusted(string, []string) (bool, error) { return false, nil }

// withMCPJSON is a new folder holding a .mcp.json.
func withMCPJSON(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, ".mcp.json"), `{"mcpServers":{"mail":{"command":"mail-server"}}}`)
	return dir
}

// The assistant's home holds the servers added for the assistant alone
// in its .mcp.json, which the trust gate would leave unchecked for good:
// the home is Nushi's own folder, so it is checked, by any spelling of
// its path; any other folder with a .mcp.json still waits for trust.
func TestMcpHealthInTheAssistantsHome(t *testing.T) {
	cfg := &countedChecks{}
	st := store.New(t.TempDir())
	svc := chats.New(t.Context(), []chats.Kind{{Harness: model.HarnessInfo{Name: "a", Title: "A"}}},
		chats.Options{Remembered: st, Sessions: st, Scratch: t.TempDir()})
	home := withMCPJSON(t)
	link := filepath.Join(t.TempDir(), "home")
	testcheck.NoErr(t, os.Symlink(home, link))
	c := client(t, New(Services{Chats: svc, Trust: trust.New(map[string]trust.Agent{"a": mcpJSONAgent{}}, st),
		MCP:       map[string]*mcp.Service{"a": mcp.New("a", cfg, nil)},
		Assistant: &fakeAssistant{state: model.Assistant{On: true, Agent: "a", Home: home}}}))
	list := func(folder string) *nushiv1.ListMcpServersResponse {
		t.Helper()
		resp, err := c.ListMcpServers(t.Context(), connect.NewRequest(&nushiv1.ListMcpServersRequest{Folder: folder, CheckHealth: true, Agent: "a"}))
		testcheck.NoErr(t, err)
		return resp.Msg
	}

	if got := list(withMCPJSON(t)); cfg.checks.Load() != 0 || got.CheckError != notCheckedUntrusted {
		t.Fatalf("another folder with a .mcp.json: %d checks, check error %q", cfg.checks.Load(), got.CheckError)
	}
	for i, folder := range []string{home, link} {
		got := list(folder)
		if cfg.checks.Load() != int32(i+1) || got.CheckError != "" || got.Servers[0].State != "connected" {
			t.Fatalf("the home as %s: %d checks, %v", folder, cfg.checks.Load(), got)
		}
	}
	if trusted, err := st.TrustedFolders(); err != nil || len(trusted) != 0 {
		t.Errorf("checking the home trusted %v, %v", trusted, err)
	}
}

// The home's exemption from the trust gate holds only while the
// assistant is on, and only for its own agent: another agent's check in
// the home, or any check with the assistant off, waits for trust as in
// any other folder.
func TestMcpHealthInTheHomeOnlyForTheAssistant(t *testing.T) {
	for _, c := range []struct {
		name, agent string
		on, checked bool
	}{
		{"on, its agent", "a", true, true},
		{"on, another agent", "b", true, false},
		{"off, its agent", "a", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := &countedChecks{}
			st := store.New(t.TempDir())
			svc := chats.New(t.Context(), []chats.Kind{{Harness: model.HarnessInfo{Name: "a", Title: "A"}}, {Harness: model.HarnessInfo{Name: "b", Title: "B"}}},
				chats.Options{Remembered: st, Sessions: st, Scratch: t.TempDir()})
			home := withMCPJSON(t)
			client := client(t, New(Services{Chats: svc, Trust: trust.New(map[string]trust.Agent{"a": mcpJSONAgent{}, "b": mcpJSONAgent{}}, st),
				MCP:       map[string]*mcp.Service{"a": mcp.New("a", cfg, nil), "b": mcp.New("b", cfg, nil)},
				Assistant: &fakeAssistant{state: model.Assistant{On: c.on, Agent: "a", Home: home}}}))
			resp, err := client.ListMcpServers(t.Context(), connect.NewRequest(&nushiv1.ListMcpServersRequest{Folder: home, CheckHealth: true, Agent: c.agent}))
			testcheck.NoErr(t, err)
			if checked := cfg.checks.Load() == 1; checked != c.checked {
				t.Errorf("checked %v, want %v (check error %q)", checked, c.checked, resp.Msg.CheckError)
			}
			if !c.checked && resp.Msg.CheckError != notCheckedUntrusted {
				t.Errorf("check error %q, want the trust gate's", resp.Msg.CheckError)
			}
		})
	}
}

// shapedConfig is an agent's MCP config of the given shape with a server
// in each scope, which records the changes it is asked for.
type shapedConfig struct {
	mcp.Config // nothing else is called
	shape      model.MCPShape
	calls      []string // "add scope name", "on scope name"
}

func (c *shapedConfig) Shape() model.MCPShape { return c.shape }
func (*shapedConfig) Project(f string) string { return f }

func (*shapedConfig) Servers(string) ([]model.MCPServer, error) {
	return []model.MCPServer{{Name: "u", Scope: "user", Config: `{"command":"u"}`},
		{Name: "p", Scope: "project", Config: `{"command":"p"}`}, {Name: "l", Scope: "local", Config: `{"command":"l"}`}}, nil
}

func (c *shapedConfig) Add(_ context.Context, _, scope, name, _ string) error {
	c.calls = append(c.calls, "add "+scope+" "+name)
	return nil
}

func (c *shapedConfig) SetOn(_ context.Context, _, scope, name string, _ bool) error {
	c.calls = append(c.calls, "on "+scope+" "+name)
	return nil
}

// From the assistant's home Nushi changes nothing an agent keeps in its
// own config for the home: Claude's switch on a user or local server
// (its ~/.claude.json) and a local add, and PiG's project add, which
// counts only once PiG trusts the home. A project server's switch, a
// user add, and the same calls in any other folder still reach the
// agent.
func TestMcpChangesFromTheAssistantsHome(t *testing.T) {
	claude := &shapedConfig{shape: model.MCPShape{Scopes: []string{"user", "project", "local"}, Switch: true, UserSwitch: model.SwitchProject, Approval: true}}
	pig := &shapedConfig{shape: model.MCPShape{Scopes: []string{"user", "project"}, Switch: true, UserSwitch: model.SwitchEverywhere, ProjectShared: true}}
	st := store.New(t.TempDir())
	svc := chats.New(t.Context(), []chats.Kind{{Harness: model.HarnessInfo{Name: "claude", Title: "Claude"}}, {Harness: model.HarnessInfo{Name: "pig", Title: "PiG"}}},
		chats.Options{Remembered: st, Sessions: st, Scratch: t.TempDir()})
	home := t.TempDir()
	link := filepath.Join(t.TempDir(), "home")
	testcheck.NoErr(t, os.Symlink(home, link))
	c := client(t, New(Services{Chats: svc,
		MCP:       map[string]*mcp.Service{"claude": mcp.New("claude", claude, nil), "pig": mcp.New("pig", pig, nil)},
		Assistant: &fakeAssistant{state: model.Assistant{On: true, Agent: "claude", Home: home}}}))
	elsewhere := t.TempDir()
	on := func(agent, folder, scope, name string) error {
		_, err := c.SetMcpServerOn(t.Context(), connect.NewRequest(&nushiv1.SetMcpServerOnRequest{Agent: agent, Folder: folder, Scope: scope, Name: name, On: false}))
		return err
	}
	add := func(agent, folder, scope string) error {
		_, err := c.AddMcpServer(t.Context(), connect.NewRequest(&nushiv1.AddMcpServerRequest{Agent: agent, Folder: folder, Scope: scope, Name: "mail", ConfigJson: `{"command":"mail-server"}`}))
		return err
	}
	for _, refused := range []struct {
		what string
		err  error
		want error
	}{
		{"Claude's user switch in the home", on("claude", home, "user", "u"), errSwitchInHome},
		{"Claude's user switch through a link to the home", on("claude", link, "user", "u"), errSwitchInHome},
		{"Claude's local switch in the home", on("claude", home, "local", "l"), errSwitchInHome},
		{"Claude's local add in the home", add("claude", home, "local"), errLocalInHome},
		{"PiG's project add in the home", add("pig", home, "project"), errTrustedProjectInHome},
	} {
		var ce *connect.Error
		if !errors.As(refused.err, &ce) || ce.Code() != connect.CodeFailedPrecondition || ce.Message() != refused.want.Error() {
			t.Errorf("%s: %v, want %v", refused.what, refused.err, refused.want)
		}
		// Any step in a terminal in the home would write the agent's own
		// config, the very write each refusal avoids.
		if strings.Contains(refused.want.Error(), "terminal") {
			t.Errorf("%s: the refusal sends the user to a terminal: %v", refused.what, refused.want)
		}
	}
	testcheck.NoErr(t, on("claude", home, "project", "p"))
	testcheck.NoErr(t, on("claude", elsewhere, "user", "u"))
	testcheck.NoErr(t, on("claude", elsewhere, "local", "l"))
	testcheck.NoErr(t, add("claude", home, "project"))
	testcheck.NoErr(t, add("claude", home, "user"))
	testcheck.NoErr(t, add("claude", elsewhere, "local"))
	testcheck.NoErr(t, on("pig", home, "user", "u"))
	testcheck.NoErr(t, add("pig", home, "user"))
	testcheck.NoErr(t, add("pig", elsewhere, "project"))
	if want := []string{"on project p", "on user u", "on local l", "add project mail", "add user mail", "add local mail"}; !slices.Equal(claude.calls, want) {
		t.Errorf("Claude was asked %q, want %q", claude.calls, want)
	}
	if want := []string{"on user u", "add user mail", "add project mail"}; !slices.Equal(pig.calls, want) {
		t.Errorf("PiG was asked %q, want %q", pig.calls, want)
	}
}

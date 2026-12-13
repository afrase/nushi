package e2e

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/mcp"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/knownagents"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// barrier says text in a chat of its own and returns once b's stream
// has its message, failing the test for each event b got before it of
// the assistant's chat, which the clients must not hear of now.
func (as *assistantRun) barrier(b *app, text string) {
	as.t.Helper()
	other := as.a.start(&nushiv1.StartChatRequest{Folder: as.t.TempDir()})
	as.a.send(other, text)
	b.waitFor("the barrier", func(e *nushiv1.EventsResponse) bool {
		if e.ChatId == as.chat {
			as.t.Errorf("an event of the assistant's chat reached a client while it is off: %v", e)
		}
		it := e.GetItem().GetItem()
		return e.ChatId == other && it.GetKind() == nushiv1.ItemKind_ITEM_KIND_USER_MESSAGE && it.GetText() == text
	})
}

// Turn off while a turn runs (ADR 0168): the Stop and the sleep that
// follow send nothing of the assistant's chat to a client, which a
// barrier, another chat's message after the call, shows.
func TestTurnOffHidesTheChatsEnd(t *testing.T) {
	as := turnOn(t)
	as.a.send(as.chat, "wait for a while")
	until(t, "the turn's start", func() bool { return as.a.get(as.chat).Status.Busy })
	b := open(t, as.d)
	off := must(as.a.c.SetAssistant(t.Context(), connect.NewRequest(&nushiv1.SetAssistantRequest{On: false}))).Assistant
	if off.GetOn() {
		t.Fatalf("turned off: %v", off)
	}
	as.barrier(b, "a message after Turn off")
}

// A daemon started with the assistant off hides its chat from the
// first event on: the set of hidden chats is built at the first ask. A
// notice added to the chat (as the assistant's own checks would) is the
// event that must not reach a client.
func TestAnOffAssistantStaysHiddenAfterARestart(t *testing.T) {
	as := turnOn(t)
	as.a.say(as.chat, "hello there")
	must(as.a.c.SetAssistant(t.Context(), connect.NewRequest(&nushiv1.SetAssistantRequest{On: false})))
	as.a = as.d.reopen(t)
	b := open(t, as.d)
	testcheck.NoErr(t, as.d.chats.AddNotice(as.chat, model.NoticeAssistantHome, "a notice while the assistant is off"))
	as.barrier(b, "a message after the restart")
	if as.listed() {
		t.Error("the assistant's chat is listed while it is off")
	}
}

// chats_activity (ADR 0158's beta 2 amendment) through Nushi's tools
// endpoint: a project chat's turn in a window around it, while the
// assistant is on; off, the tool isn't listed.
func TestChatsActivityWhileTheAssistantIsOn(t *testing.T) {
	as := turnOn(t)
	project := as.a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	as.a.say(project, "hello from a project")
	key := as.d.tools.Key(tools.Grant{Chat: as.chat, Agent: "fake"})
	if _, ok := listTools(t, as.d, key)["chats_activity"]; !ok {
		t.Fatal("chats_activity isn't listed while the assistant is on")
	}
	now := time.Now()
	text, failed := callTool(t, as.d, key, "chats_activity", map[string]any{
		"from": now.Add(-time.Hour).Format(time.RFC3339), "to": now.Add(time.Hour).Format(time.RFC3339)})
	if failed || !strings.Contains(text, project) || !strings.Contains(text, "hello from a project") || !strings.Contains(text, "You said") {
		t.Errorf("chats_activity: %q, failed %v", text, failed)
	}
	must(as.a.c.SetAssistant(t.Context(), connect.NewRequest(&nushiv1.SetAssistantRequest{On: false})))
	other := as.d.tools.Key(tools.Grant{Chat: project, Agent: "fake"})
	if _, ok := listTools(t, as.d, other)["chats_activity"]; ok {
		t.Error("chats_activity is listed while the assistant is off")
	}
}

// homeMCP is the fake agent's MCP config: a check finds the server of a
// folder's .mcp.json, connected, and notes the folder it ran in.
type homeMCP struct {
	mu      sync.Mutex
	checked []string
}

var errNoMCPChange = errors.New("the fake MCP config changes nothing")

func (*homeMCP) Servers(string) ([]model.MCPServer, error) { return nil, nil }

func (m *homeMCP) Check(_ context.Context, folder string) ([]model.MCPServer, error) {
	m.mu.Lock()
	m.checked = append(m.checked, folder)
	m.mu.Unlock()
	if _, err := os.Stat(filepath.Join(folder, ".mcp.json")); err != nil {
		return nil, nil //nolint:nilerr // no project file: no server
	}
	return []model.MCPServer{{Name: "mail", Scope: "project", State: "connected"}}, nil
}

func (*homeMCP) Add(context.Context, string, string, string, string) error { return errNoMCPChange }
func (*homeMCP) Remove(context.Context, string, string, string) error      { return errNoMCPChange }
func (*homeMCP) Project(folder string) string                              { return folder }
func (*homeMCP) SetOn(context.Context, string, string, string, bool) error { return errNoMCPChange }
func (*homeMCP) Login(context.Context, string, string) error               { return errNoMCPChange }
func (*homeMCP) Logout(context.Context, string, string) error              { return errNoMCPChange }
func (*homeMCP) Shape() model.MCPShape {
	return model.MCPShape{Scopes: []string{"user", "project"}, Approval: true}
}
func (*homeMCP) ChecksInFolder() bool { return true }

// The assistant's home on the MCP page (ADR 0021's 2026-12-13
// amendment): ListMcpServers with check_health checks its .mcp.json's
// servers in the home, with no trust card asked, as the home is Nushi's
// own folder.
func TestMCPServersAreCheckedInTheHome(t *testing.T) {
	cfg := &homeMCP{}
	known := []knownagents.Agent{{Agent: agents.Agent{Name: "fake"}, MCP: func(func() (model.AgentRun, error)) mcp.Config { return cfg }}}
	d := startDaemonKnowing(t, t.TempDir(), &acptest.History{}, known)
	as := turnOnIn(t, d, "fake")
	as.write(".mcp.json", `{"mcpServers": {"mail": {"command": "mail-server"}}}`+"\n")
	got := must(as.a.c.ListMcpServers(t.Context(), connect.NewRequest(&nushiv1.ListMcpServersRequest{Agent: "fake", Folder: as.home, CheckHealth: true})))
	if got.GetCheckError() != "" || len(got.GetServers()) != 1 || got.GetServers()[0].GetState() != "connected" {
		t.Errorf("the home's servers: %v", got)
	}
	cfg.mu.Lock()
	defer cfg.mu.Unlock()
	if len(cfg.checked) != 1 || cfg.checked[0] != as.home {
		t.Errorf("checked in %q", cfg.checked)
	}
}

// A home removed between two ticks comes back from its git store at the
// next tick, with its notice, before the scheduler's step: a schedule
// due at that tick fires from the home put back. No commit records the
// home as deleted.
func TestARemovedHomeIsPutBack(t *testing.T) {
	as := turnOn(t)
	as.write("schedules/bees.md", "name: Bees\nwhen: daily 10:00\non: true\n---\nsay hello to the bees\n")
	as.tickAt(as.at(0, 9, 5))
	as.committed("Schedules changed")
	testcheck.NoErr(t, os.RemoveAll(as.home))
	as.tickAt(as.at(0, 10, 0))
	if !strings.Contains(as.read("SOUL.md"), "I keep bees.") || as.read("schedules/bees.md") == "" {
		t.Fatalf("the home wasn't put back: SOUL.md %q", as.read("SOUL.md"))
	}
	as.a.waitFor("the home's notice", func(e *nushiv1.EventsResponse) bool {
		it := e.GetItem().GetItem()
		return e.ChatId == as.chat && it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE &&
			strings.HasPrefix(it.GetText(), "The assistant's home folder was gone. Nushi put back its last saved copy")
	})
	until(t, "the schedule's run from the home put back", func() bool { return as.schedule("bees.md").GetLast().GetOutcome() == "done" })
	deleted := testcheck.Git(t, filepath.Join(as.d.dataDir, "assistant", "history.git"), "log", "--diff-filter=D", "--name-only", "--format=")
	if strings.TrimSpace(deleted) != "" {
		t.Errorf("a commit recorded the home as deleted: %q", deleted)
	}
}

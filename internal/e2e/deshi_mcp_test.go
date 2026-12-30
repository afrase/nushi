//go:build unix

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// weigh is the model's call of a server's tool.
func weigh(server string) fake.Reply {
	return fake.Reply{fake.Call{Tool: "mcp", Arguments: `{"server":"` + server + `","tool":"weigh","arguments":{}}`}}
}

// deshisServers are the servers the page lists for folder.
func (b *bakery) deshisServers() *nushiv1.ListMcpServersResponse {
	b.t.Helper()
	return must(b.c.ListMcpServers(b.t.Context(), connect.NewRequest(&nushiv1.ListMcpServersRequest{Folder: b.folder, Agent: "deshi"})))
}

// A server that the user adds in Settings is there for an open chat's next
// message, with no Reload. A project's isn't started until the folder's card is
// accepted, and then the same chat has it.
func TestDeshiUsesTheUsersAndAProjectsServers(t *testing.T) {
	b := newBakery(t, weigh("scales"), fake.Reply{fake.Text("Weighed.")},
		weigh("shop-scales"), fake.Reply{fake.Text("I can't.")},
		weigh("shop-scales"), fake.Reply{fake.Text("Weighed in the shop.")})
	ctx := t.Context()
	yours, _ := scalesEntry(t)
	must(b.c.AddMcpServer(ctx, connect.NewRequest(&nushiv1.AddMcpServerRequest{Folder: b.folder, Agent: "deshi", Scope: "user", Name: "scales", ConfigJson: yours})))
	if b.get(b.id).Status.McpChanged {
		t.Error("the chat has to be reloaded")
	}
	b.say(b.id, "Weigh the rye")
	opening(t, modelRequests(b.server)[0], b.folder, "- nushi\n- scales", "Weigh the rye")
	if got := transcript(b.get(b.id).Items); !strings.Contains(got, "750 grams") {
		t.Errorf("with the user's server:\n%s", got)
	}

	shops, ran := scalesEntry(t)
	testcheck.Write(t, filepath.Join(b.folder, ".mcp.json"), `{"mcpServers":{"shop-scales":`+shops+`}}`)
	b.say(b.id, "Weigh it in the shop")
	if _, err := os.Stat(ran); err == nil || strings.Count(transcript(b.get(b.id).Items), "750 grams") != 1 {
		t.Errorf("a project's server ran before anybody trusted it:\n%s", transcript(b.get(b.id).Items))
	}
	report := must(b.c.InspectSession(ctx, connect.NewRequest(&nushiv1.InspectSessionRequest{ChatId: b.id})))
	if len(report.Activity.GetTools()) != 2 || report.Activity.Tools[0].Server != "scales" || report.Activity.Tools[0].Tool != "weigh" || report.Activity.Tools[0].Starts != 1 || report.Activity.Tools[1].Kind != "rejected" {
		t.Error("expected one execution and one rejected call")
	}
	inventory := must(b.c.InspectSession(ctx, connect.NewRequest(&nushiv1.InspectSessionRequest{ChatId: b.id, At: report.At, Capabilities: true})))
	states := map[string]string{}
	for _, s := range inventory.Capabilities.GetServers() {
		states[s.Name] = s.State
	}
	if states["scales"] != "connected" || states["shop-scales"] != "not allowed" {
		t.Error("wrong server availability")
	}
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Error("inspection started a project server")
	}
	list := b.deshisServers()
	if list.GetFolderTrusted() || len(list.Servers) != 2 || !list.Servers[1].Untrusted || strings.Contains(list.Servers[1].ConfigJson, ran) {
		t.Errorf("before the card: %v", list)
	}

	card := must(b.c.CheckFolder(ctx, connect.NewRequest(&nushiv1.CheckFolderRequest{Folder: b.folder, Agent: "deshi"})))
	if len(card.Runs) == 0 || card.Runs[0].What != "MCP server shop-scales" {
		t.Fatalf("the card shows %v", card.Runs)
	}
	must(b.c.TrustFolder(ctx, connect.NewRequest(&nushiv1.TrustFolderRequest{Folder: b.folder, Agent: "deshi", Key: card.Key})))
	b.say(b.id, "And now?")
	if got := transcript(b.get(b.id).Items); strings.Count(got, "750 grams") != 2 {
		t.Errorf("once trusted:\n%s", got)
	}
	folder, _ := filepath.EvalSymlinks(b.folder)
	if in, err := os.ReadFile(ran); err != nil || string(in) != folder {
		t.Errorf("the project's server ran in %q, %v", in, err)
	}
	if list := b.deshisServers(); !list.GetFolderTrusted() || list.Servers[1].Untrusted {
		t.Errorf("after the card: %v", list)
	}
}

// A change of one of a project's servers in Settings leaves the others running in
// the chats that use them.
func TestAChangeKeepsTheProjectsOtherServers(t *testing.T) {
	b := newBakery(t, weigh("shop-scales"), fake.Reply{fake.Text("Weighed.")}, weigh("shop-scales"), fake.Reply{fake.Text("Weighed.")},
		weigh("shop-scales"), fake.Reply{fake.Text("Weighed.")}, weigh("shop-scales"), fake.Reply{fake.Text("Weighed.")})
	ctx := t.Context()
	shops, ran := scalesEntry(t)
	must(b.c.AddMcpServer(ctx, connect.NewRequest(&nushiv1.AddMcpServerRequest{Folder: b.folder, Agent: "deshi", Scope: "project", Name: "shop-scales", ConfigJson: shops})))
	b.say(b.id, "Weigh the rye")
	testcheck.NoErr(t, os.Remove(ran)) // only another start writes it again
	for n, change := range []func() error{
		func() error {
			_, err := b.c.AddMcpServer(ctx, connect.NewRequest(&nushiv1.AddMcpServerRequest{Folder: b.folder, Agent: "deshi", Scope: "project", Name: "oven", ConfigJson: `{"command":"oven"}`}))
			return err
		},
		func() error {
			_, err := b.c.EditMcpServer(ctx, connect.NewRequest(&nushiv1.EditMcpServerRequest{Folder: b.folder, Agent: "deshi", Scope: "project", Name: "oven", ConfigJson: `{"command":"mill"}`}))
			return err
		},
		func() error {
			_, err := b.c.RemoveMcpServer(ctx, connect.NewRequest(&nushiv1.RemoveMcpServerRequest{Folder: b.folder, Agent: "deshi", Scope: "project", Name: "oven"}))
			return err
		},
	} {
		testcheck.NoErr(t, change())
		b.say(b.id, "Again")
		if _, err := os.Stat(ran); err == nil || strings.Count(transcript(b.get(b.id).Items), "750 grams") != n+2 {
			t.Fatalf("after change %d the server was started anew:\n%s", n, transcript(b.get(b.id).Items))
		}
	}
}

// Another chat's agent can start a chat of deshi's in a folder nobody trusted, as
// the project's servers just stay out of it.
func TestAChatStartsDeshiInAnUntrustedFolder(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")}, weigh("shop-scales"), fake.Reply{fake.Text("No scales.")})
	b.say(b.id, "Knead it")
	shops, ran := scalesEntry(t)
	testcheck.Write(t, filepath.Join(b.folder, ".mcp.json"), `{"mcpServers":{"shop-scales":`+shops+`}}`)
	text, failed := callTool(t, b.d, keyOf(b.d, b.id), "chat_new", map[string]any{"text": "Weigh it.", "model": "oven/rye-1"})
	var made struct{ ID string }
	if failed || json.Unmarshal([]byte(text), &made) != nil || made.ID == "" {
		t.Fatalf("chat_new: %q, failed %v", text, failed)
	}
	until(t, "the new chat's turn", func() bool {
		return !b.get(made.ID).Status.Busy && strings.Contains(transcript(b.get(made.ID).Items), "No scales.")
	})
	if _, err := os.Stat(ran); err == nil {
		t.Error("the project's server ran, and nobody trusted it")
	}
}

// scalesEntry is that server's entry, and the file it writes when it runs.
func scalesEntry(t *testing.T) (entry, ran string) {
	t.Helper()
	path, err := os.Executable()
	testcheck.NoErr(t, err)
	ran = filepath.Join(t.TempDir(), "ran")
	return `{"command":"` + path + `","env":{"` + scalesRan + `":"` + ran + `"}}`, ran
}

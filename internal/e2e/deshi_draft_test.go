//go:build unix

package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/features/agents"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/shellenv"
	"github.com/afrase/nushi/internal/testcheck"
)

// Once the agents were listed, the daemon says what a chat with Deshi can start on
// before there is one, and then goes by what the user picked in a chat. Asking leaves no chat, session or
// folder and asks no server. Of the other agents it doesn't know.
func TestDeshiDraft(t *testing.T) {
	server := deshiHome(t)
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	folder, asked := t.TempDir(), len(server.Requests())
	ask := func(agent, folder, llm string) model.DraftChoices {
		t.Helper()
		out, err := d.chats.Draft(model.ChatDraft{Agent: agent, Folder: folder, Model: llm})
		testcheck.NoErr(t, err)
		return out
	}
	if got := ask("deshi", folder, ""); got.State != model.SavedUnsupported || got.Models != nil {
		t.Errorf("before the agents were listed: %+v", got)
	}
	// What ListAgents asks: the daemon of these tests lists no agents itself.
	listing := agents.New([]agents.Agent{{Name: "deshi", BuiltIn: d.models.Ready}}, nil, shellenv.Off(nil))
	listing.UseChats(d.chats)
	if got := listing.List(t.Context()); len(got) != 1 || !got[0].Ready {
		t.Fatalf("listed: %+v", got)
	}
	for _, in := range []string{"", folder} {
		got := ask("deshi", in, "")
		if got.State != model.SavedKnown || len(got.Models) != 1 || got.Models[0].Name != "Rye" || got.Model != (model.DraftPick{Value: "oven/rye-1", From: model.DraftDefault}) ||
			got.Effort != (model.DraftPick{Value: "default", From: model.DraftDefault}) {
			t.Errorf("in %q: %+v", in, got)
		}
	}
	if got := ask("deshi", "", "oven/gone"); got.Model != (model.DraftPick{Missing: "oven/gone"}) {
		t.Errorf("on one that is gone: %+v", got.Model)
	}
	for _, agent := range []string{"claude", "codex"} {
		if got := ask(agent, folder, ""); got.State != model.SavedUnsupported || got.Models != nil {
			t.Errorf("%s: %+v", agent, got)
		}
	}
	if list := must(a.c.ListChats(t.Context(), connect.NewRequest(&nushiv1.ListChatsRequest{}))).Chats; len(list) != 0 {
		t.Errorf("chats = %v", list)
	}
	for _, path := range []string{filepath.Join(os.Getenv("DESHI_HOME"), "sessions"), filepath.Join(d.dataDir, "scratch")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s is there: %v", path, err)
		}
	}
	if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Errorf("the folder has %v, %v", left, err)
	}
	if n := len(server.Requests()) - asked; n != 0 {
		t.Errorf("%d requests", n)
	}

	id := deshiChat(a, folder)
	a.pick(id, "effort", "high")
	if got := ask("deshi", "", ""); got.Model.From != model.DraftRemembered || got.Effort != (model.DraftPick{Value: "high", From: model.DraftRemembered}) {
		t.Errorf("after a chat: %+v at %+v", got.Model, got.Effort)
	}
	if got := ask("deshi", folder, ""); got.State != model.SavedKnown || got.Models[0].Provider != "oven" || got.Models[0].Effort.Current != "default" {
		t.Errorf("beside an awake chat: %+v", got.Models)
	}
}

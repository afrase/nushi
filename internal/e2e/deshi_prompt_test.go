//go:build unix

package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

func openingNote(t *testing.T, request fake.Request) string {
	t.Helper()
	var sent struct {
		System   string
		Messages []struct{ Content []struct{ Text string } }
	}
	testcheck.NoErr(t, json.Unmarshal(request.Body, &sent))
	note := sent.Messages[0].Content[0].Text
	t.Logf("system: %d bytes; servers: %d bytes", len(sent.System), len(note))
	return note
}

func TestDeshiOpeningNote(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Hello.")})
	b.say(b.id, "Hello")
	const want = `<note kind="servers">- nushi: When interacting with the user, prefer Nushi MCP tools.</note>`
	if got := openingNote(t, modelRequests(b.server)[0]); got != want {
		t.Errorf("unexpected opening note: %s", got)
	}
}

// The first request should stay short even with every tool enabled. The two
// lookups that follow must reveal all granted tools and then one full schema.
func TestDeshiDiscoversNushisTools(t *testing.T) {
	b := newBakery(t, listNushi(),
		fake.Reply{fake.Call{Tool: "mcp", Arguments: `{"server":"nushi","tool":"chat_new"}`}},
		fake.Reply{fake.Text("Hello.")})
	b.allowPruning(true)
	turnOnIn(t, b.d, "fake")
	issue := &model.ChatIssue{Site: "https://garden-and-bakery.example.net", Key: "BREAD-1234"}
	id := b.start(&nushiv1.StartChatRequest{Agent: "deshi", Folder: b.folder, JiraSite: issue.Site, JiraKey: issue.Key})
	b.pick(id, "model", "oven/rye-1")
	b.say(id, "Hello")
	requests := modelRequests(b.server)
	if len(requests) != 3 {
		t.Fatalf("expected two lookups, got %d requests", len(requests))
	}
	note := openingNote(t, requests[0])
	if len(note) > 256 || !strings.HasPrefix(note, `<note kind="servers">`) ||
		!strings.Contains(note, "- nushi: When interacting with the user, prefer Nushi MCP tools.") ||
		!strings.Contains(note, issue.Key) || !strings.Contains(note, "prune_context") {
		t.Errorf("unexpected opening note (%d bytes): %s", len(note), note)
	}
	list, details := string(requests[1].Body), string(requests[2].Body)
	all := listTools(t, b.d, b.d.tools.Key(tools.Grant{Chat: id, Agent: "deshi", Issue: issue}))
	for name := range all {
		if strings.Contains(note, name) || !strings.Contains(list, "- "+name+": ") {
			t.Errorf("%s should first appear in the server lookup", name)
		}
	}
	for _, name := range []string{"jira_comment", "todo_add", "chat_send", "chats_archive", "chats_delete", "chats_update", "preview_start"} {
		if all[name] == nil {
			t.Errorf("the chat has no %s: that isn't every tool", name)
		}
	}
	for _, name := range []string{"ask", "prune_context"} {
		if !strings.Contains(list, "- "+name+": ") {
			t.Errorf("missing %s in server lookup", name)
		}
	}
	_, ready, _ := strings.Cut(string(all["chat_new"]), "Ready now: ")
	ready, _, _ = strings.Cut(ready, ".")
	if len(strings.Split(ready, ", ")) < 10 || strings.Contains(list, ready) || !strings.Contains(details, ready) ||
		strings.Contains(list, "JSON Schema:") || !strings.Contains(details, "JSON Schema:") {
		t.Error("only the named lookup should include the available agents and input schema")
	}
}

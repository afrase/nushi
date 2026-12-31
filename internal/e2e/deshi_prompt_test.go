//go:build unix

package e2e

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// opening checks the first user message, not the fixed tool definitions or
// the system prompt. Generated context and user text are separate parts.
func opening(t *testing.T, request fake.Request, folder, servers, message string) string {
	t.Helper()
	var sent struct {
		System   string
		Messages []struct {
			Role    string
			Content []struct{ Text string }
		}
	}
	testcheck.NoErr(t, json.Unmarshal(request.Body, &sent))
	if len(sent.Messages) == 0 || sent.Messages[0].Role != "user" {
		t.Fatal("expected a user message first")
	}
	parts := sent.Messages[0].Content
	if len(parts) != 2 || parts[1].Text != message {
		t.Fatal("expected one context part followed by the user’s message")
	}
	text := parts[0].Text
	if !strings.HasPrefix(text, "<context>\n<environment>\ncwd: "+folder+"\nsystem: ") ||
		!strings.HasSuffix(text, "\n</context>") || strings.Contains(text, "\n\n") ||
		strings.Contains(sent.System, folder) || strings.Contains(sent.System, "<environment>") || strings.Contains(text, "<note ") {
		t.Errorf("unexpected system prompt %q or context %q", sent.System, text)
	}
	want := "<mcp_servers>\n" + servers + "\n</mcp_servers>"
	t.Logf("system: %d bytes; servers: %d bytes", len(sent.System), len(want))
	if !strings.Contains(text, "</environment>\n"+want+"\n") || strings.Count(text, "<mcp_servers>") != 1 {
		t.Errorf("expected just the server names %q in %q", want, text)
	}
	return text
}

func TestDeshiOpeningNote(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Hello.")})
	description := strings.Repeat("Check the dough. ", 10)
	b.skill(b.folder, "proof", proof(description, proofSteps))
	b.say(b.id, "Hello")
	got := opening(t, modelRequests(b.server)[0], b.folder, "- nushi", "Hello")
	if !strings.Contains(got, "- proof: "+description[:157]+"...\n</skills>") || strings.Contains(got, proofSteps) {
		t.Error("expected a 160-character skill description without the instructions")
	}
	if strings.Contains(got, "<jira>") {
		t.Errorf("unexpected issue in %s", got)
	}
}

// The link is a fact about the chat, not a tool hint or a user message.
func TestDeshiLinkedIssue(t *testing.T) {
	yes := fake.Reply{fake.Text("Yes.")}
	b := newBakery(t, yes, yes, fake.Reply{fake.Text("Made two loaves.")}, yes, yes)
	b.id = b.start(&nushiv1.StartChatRequest{Agent: "deshi", Folder: b.folder, JiraSite: "https://bakery.example.net", JiraKey: "LOAF-21"})
	b.pick(b.id, "model", "oven/rye-1")
	b.say(b.id, "Bake")
	b.reopen(b.id)
	b.say(b.id, "And again")
	b.compact("/compact", 5)
	b.say(b.id, "Count them")
	b.rewind("Bake")
	b.say(b.id, "Try again")
	requests := modelRequests(b.server)
	if len(requests) != 5 {
		t.Fatalf("expected five requests, got %d", len(requests))
	}
	for i, request := range requests {
		if sent := string(request.Body); strings.Count(sent, "LOAF-21") != 1 || strings.Contains(sent, "bakery.example.net") {
			t.Errorf("request %d should contain the key once and no site", i)
		}
	}
	if strings.Contains(b.items(b.id), "LOAF-21") {
		t.Error("the issue key appeared in the transcript")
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
	note := opening(t, requests[0], b.folder, "- nushi", "Hello")
	if !strings.Contains(note, "<jira>\n"+issue.Key+"\n</jira>") || strings.Contains(string(requests[0].Body), "prune_context") {
		t.Errorf("expected only the linked issue key alongside the server list: %s", note)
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

// Skipping project files must not suppress the user's instructions, skills
// or the assistant's memory in its own AGENTS.md.
func TestDeshiProjectInstructions(t *testing.T) {
	yes := fake.Reply{fake.Text("Yes.")}
	b := newBakery(t, yes, yes, yes)
	testcheck.Write(t, filepath.Join(b.folder, "AGENTS.md"), "Weigh the flour twice.")
	testcheck.Write(t, filepath.Join(b.folder, "CLAUDE.md"), "Use the large oven.")
	b.say(b.id, "Bake")
	if got := b.model(); !strings.Contains(got, "<instructions file=") || !strings.Contains(got, "Weigh the flour twice.") || strings.Contains(got, "Use the large oven.") {
		t.Fatal("expected AGENTS.md by default")
	}
	must(b.c.EditSettings(t.Context(), connect.NewRequest(&nushiv1.EditSettingsRequest{Edits: []*nushiv1.SettingsEdit{
		{Key: "deshi.projectInstructions", Value: "false"},
		{Key: "deshi.instructions", Value: `"Always use rye."`},
	}})))
	b.skill(b.folder, "proof", proof("Check the dough.", "Keep covered."))
	b.say(deshiChat(b.app, b.folder), "Bake")
	if got := b.model(); strings.Contains(got, "Weigh the flour twice.") || strings.Contains(got, "Use the large oven.") ||
		!strings.Contains(got, "Always use rye.") || !strings.Contains(got, "<skills>") || !strings.Contains(got, "Check the dough.") {
		t.Fatal("only project instruction files should be omitted")
	}
	as := turnOnIn(t, b.d, "deshi")
	b.say(as.chat, "Hello")
	if !strings.Contains(b.model(), "I keep bees.") {
		t.Fatal("the assistant lost its own instructions")
	}
}

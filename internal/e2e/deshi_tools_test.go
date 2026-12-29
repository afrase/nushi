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

// toNushi is a call to one of Nushi's own tools.
func toNushi(tool, arguments string) fake.Call {
	return fake.Call{Tool: "mcp", Arguments: `{"server":"nushi","tool":"` + tool + `","arguments":` + arguments + `}`}
}

// asksFlour is a question to the user with two answers to pick from.
func asksFlour() fake.Reply {
	return fake.Reply{fake.Text("One thing."), toNushi("ask", `{"questions":[{"question":"Which flour?","options":[{"label":"Rye","description":"Recommended: it is here","preview":"A dark loaf"},"Spelt"]}]}`)}
}

// question is the card that waits for an answer, once it is there.
func (b *bakery) question() *nushiv1.Item {
	b.t.Helper()
	var last *nushiv1.Item
	until(b.t, "a question", func() bool {
		for _, it := range b.get(b.id).Items {
			if it.Kind == nushiv1.ItemKind_ITEM_KIND_QUESTION {
				last = it
			}
		}
		return last.GetStatus() == "pending"
	})
	return last
}

func (b *bakery) answers(r *nushiv1.AnswerQuestionRequest) {
	b.t.Helper()
	r.ChatId, r.ItemId = b.id, b.question().Id
	must(b.c.AnswerQuestion(b.t.Context(), connect.NewRequest(r)))
}

// Nushi's own tools in a chat of deshi's: show opens its card beside the
// chat, and an explanation of it opens nothing. The rows name server and tool,
// live and after a restart.
func TestDeshiShowsAFile(t *testing.T) {
	b := newBakery(t,
		fake.Reply{fake.Call{Tool: "mcp", Arguments: `{"server":"nushi","tool":"show"}`}},
		fake.Reply{toNushi("show", `{"path":"loaf.html"}`)},
		fake.Reply{fake.Text("There.")})
	testcheck.Write(t, filepath.Join(b.folder, "loaf.html"), "<h1>A loaf</h1>")
	b.send(b.id, "Show the loaf")
	shown := 0
	b.waitFor("the end of the turn", func(e *nushiv1.EventsResponse) bool {
		if e.GetShow() != "" {
			shown++
			if e.ChatId != b.id || e.GetShow() != "loaf.html" {
				t.Errorf("it showed %v", e)
			}
		}
		return e.GetItem().GetItem().GetKind() == nushiv1.ItemKind_ITEM_KIND_AGENT_MESSAGE
	})
	if shown != 1 {
		t.Errorf("it showed %d files", shown)
	}
	items := b.get(b.id).Items
	if len(items) != 4 || items[1].Title != "Looked up show in nushi" || items[1].McpTool != "" ||
		items[2].Title != "show (nushi)" || items[2].McpServer != "nushi" || items[2].McpTool != "show" || items[2].Status != "completed" {
		t.Errorf("the rows are %v", items)
	}
	was := b.items(b.id)
	if b.reopen(b.id); b.items(b.id) != was {
		t.Errorf("after a restart\n%s\nwas\n%s", b.items(b.id), was)
	}
}

// A question of deshi's is the card that every agent's is. Answered, it stays
// where it was over a restart and a rewind, and goes with its call.
func TestDeshiAsks(t *testing.T) {
	b := newBakery(t, asksFlour(), fake.Reply{fake.Text("Rye it is.")}, asksFlour(), fake.Reply{fake.Text("As you like.")}, fake.Reply{fake.Text("Spelt then.")})
	b.send(b.id, "Bake")
	q := b.question()
	if len(q.Fields) != 2 || len(q.Fields[0].Options) != 2 || q.Fields[0].Options[0].Preview != "A dark loaf" || q.Fields[1].OtherFor != q.Fields[0].Id || !q.Fields[1].Note || !b.get(b.id).Status.Waiting {
		t.Errorf("the card is %v, the chat %v", q, b.get(b.id).Status)
	}
	b.answers(&nushiv1.AnswerQuestionRequest{Answers: []*nushiv1.FieldAnswer{{FieldId: q.Fields[0].Id, Values: []string{"Rye"}}, {FieldId: q.Fields[1].Id, Values: []string{"fine"}}}})
	first := []string{"USER_MESSAGE:Bake:", "AGENT_MESSAGE:One thing.:", "TOOL_CALL:Which flour? The user picked: Rye. Their note: fine:completed",
		"QUESTION:Which flour?:answered", "AGENT_MESSAGE:Rye it is.:"}
	b.sees("Rye it is.")
	b.shows(b.id, first...)
	if items := b.get(b.id).Items; items[3].QuestionCall != items[2].Id {
		t.Errorf("the question is for %q, not for %q", items[3].QuestionCall, items[2].Id)
	}

	b.send(b.id, "Again")
	b.answers(&nushiv1.AnswerQuestionRequest{Decline: true})
	b.sees("As you like.")
	b.shows(b.id, append(first[:5:5], "USER_MESSAGE:Again:", "AGENT_MESSAGE:One thing.:", "TOOL_CALL:The user declined to answer.:completed",
		"QUESTION:Which flour?:declined", "AGENT_MESSAGE:As you like.:")...)

	b.rewind("Again")
	b.shows(b.id, append(first[:5:5], rewoundLine)...)
	b.rewind("Their note")
	b.shows(b.id, append(first[:4:4], rewoundLine)...)
	b.say(b.id, "Spelt after all")
	if sent := b.model(); !strings.Contains(sent, "The user picked: Rye") || strings.Contains(sent, "Rye it is.") || strings.Contains(sent, "declined") {
		t.Errorf("the model got %s", sent)
	}
}

// A message to a chat that waits for an answer takes the question back, and
// so does a Stop. The card says that it is over.
func TestDeshisQuestionIsTakenBack(t *testing.T) {
	b := newBakery(t, asksFlour(), fake.Reply{fake.Text("Oats, sure.")}, asksFlour(), fake.Reply{fake.Text("Fine.")})
	b.send(b.id, "Bake")
	b.question()
	b.steer("Use oats")
	b.sees("Oats, sure.")
	first := []string{"USER_MESSAGE:Bake:", "AGENT_MESSAGE:One thing.:", "TOOL_CALL:The question was taken back.:completed",
		"QUESTION:Which flour?:cancelled", "USER_MESSAGE:Use oats:", "AGENT_MESSAGE:Oats, sure.:"}
	b.shows(b.id, first...)
	if sent := b.model(); !strings.Contains(sent, "the user sent a message instead") || strings.Contains(sent, "declined") {
		t.Errorf("the model got %s", sent)
	}

	b.send(b.id, "Another")
	b.question()
	b.stop()
	b.shows(b.id, append(first, "USER_MESSAGE:Another:", "AGENT_MESSAGE:One thing.:", "TOOL_CALL:The question was taken back.:completed",
		"QUESTION:Which flour?:cancelled", "NOTICE:Stopped:cancelled")...)
	b.say(b.id, "Go on")
	if sent := b.model(); strings.Contains(sent, "declined") {
		t.Errorf("the model got %s", sent)
	}
}

// Another chat's message that comes before a question of deshi's leaves it to
// the user: it goes in once they have answered.
func TestAChatsMessageLeavesDeshisQuestion(t *testing.T) {
	hold := make(chan struct{})
	b := newBakery(t, fake.Reply{fake.Text("Hello.")}, append(fake.Reply{fake.Silence(hold)}, asksFlour()...),
		fake.Reply{fake.Text("Rye it is.")}, fake.Reply{fake.Text("Good.")})
	other := deshiChat(b.app, b.folder)
	b.say(other, "Dig the beds")
	b.send(b.id, "Bake")
	until(t, "the request", func() bool { return len(modelRequests(b.server)) == 2 })
	if text, failed := callTool(t, b.d, keyOf(b.d, other), "chat_send", map[string]any{"id": b.id, "text": "The beds are dug."}); failed {
		t.Fatalf("chat_send: %s", text)
	}
	b.sees("The beds are dug.") // on its way
	close(hold)
	q := b.question()
	until(t, "the message back in the queue", func() bool { return len(b.get(b.id).Queue.GetMessages()) == 1 })
	b.answers(&nushiv1.AnswerQuestionRequest{Answers: []*nushiv1.FieldAnswer{{FieldId: q.Fields[0].Id, Values: []string{"Rye"}}}})
	// It goes with the answer or, if the next request was out already, after it.
	until(t, "the message at the model", func() bool { return !b.get(b.id).Status.Busy && strings.Contains(b.model(), "The beds are dug.") })
	if got := transcript(b.get(b.id).Items); !strings.Contains(got, "TOOL_CALL:Which flour? The user picked: Rye:completed\nQUESTION:Which flour?:answered\n") {
		t.Errorf("it shows\n%s", got)
	}
	if sent := b.model(); !strings.Contains(sent, "nushi-from-chat") || strings.Contains(sent, "not run") {
		t.Errorf("the model got %s", sent)
	}
}

// An effort picked while deshi works waits for the turn's end. A message
// doesn't wait with it once deshi asks something: the turn waits for the user
// then, so it would never end. One queued before the question is such a
// message too.
func TestAMessageTakesDeshisQuestionBackPastAnOptionThatWaits(t *testing.T) {
	hold := make(chan struct{})
	b := newBakery(t, asksFlour(), fake.Reply{fake.Text("Oats, sure.")},
		append(fake.Reply{fake.Silence(hold)}, asksFlour()...), fake.Reply{fake.Text("Barley, sure.")})
	b.pick(b.id, "effort", "low")
	effort := func(value string) {
		t.Helper()
		must(b.c.SetConfigOption(t.Context(), connect.NewRequest(&nushiv1.SetConfigOptionRequest{ChatId: b.id, ConfigId: "effort", Value: value})))
		if got := b.effort(); !strings.Contains(got, ">"+value+":") {
			t.Fatalf("the effort is %q: %s doesn't wait", got, value)
		}
	}
	b.send(b.id, "Bake")
	b.question()
	effort("high")
	b.steer("Use oats")
	b.sees("Oats, sure.")
	until(t, "the effort that waited", func() bool { return strings.HasPrefix(b.effort(), "high>:") })

	b.send(b.id, "Another")
	until(t, "the request", func() bool { return len(modelRequests(b.server)) == 3 })
	effort("low")
	must(b.c.SendPrompt(t.Context(), connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: b.id, Text: "Use barley", Queue: true})))
	if q := b.get(b.id).Queue.GetMessages(); len(q) != 1 {
		t.Errorf("before the question the queue is %v", q)
	}
	close(hold)
	b.sees("Barley, sure.")
	until(t, "the effort that waited", func() bool { return strings.HasPrefix(b.effort(), "low>:") })
	b.shows(b.id, "USER_MESSAGE:Bake:", "AGENT_MESSAGE:One thing.:", "TOOL_CALL:The question was taken back.:completed",
		"QUESTION:Which flour?:cancelled", "USER_MESSAGE:Use oats:", "AGENT_MESSAGE:Oats, sure.:",
		"USER_MESSAGE:Another:", "AGENT_MESSAGE:One thing.:", "TOOL_CALL:The question was taken back.:completed",
		"QUESTION:Which flour?:cancelled", "USER_MESSAGE:Use barley:", "AGENT_MESSAGE:Barley, sure.:")
}

// A fork from a question has its card, and so has one from the text before it,
// since a step goes over whole. A question after the fork's end stays behind.
func TestDeshiForksAtAQuestion(t *testing.T) {
	b := newBakery(t, asksFlour(), fake.Reply{fake.Text("Rye it is.")}, asksFlour(), fake.Reply{fake.Text("As you like.")})
	b.send(b.id, "Bake")
	q := b.question()
	b.answers(&nushiv1.AnswerQuestionRequest{Answers: []*nushiv1.FieldAnswer{{FieldId: q.Fields[0].Id, Values: []string{"Rye"}}}})
	idle := func() { until(t, "the end of the turn", func() bool { return !b.get(b.id).Status.Busy }) }
	idle()
	b.send(b.id, "Again")
	b.answers(&nushiv1.AnswerQuestionRequest{Decline: true})
	idle()
	items := b.get(b.id).Items
	step := []string{"USER_MESSAGE:Bake:", "AGENT_MESSAGE:One thing.:", "TOOL_CALL:Which flour? The user picked: Rye:completed", "QUESTION:Which flour?:answered"}
	for _, c := range []struct {
		at   *nushiv1.Item
		want []string
	}{
		{items[1], step},
		{items[2], step},
		{items[4], append(step[:4:4], "AGENT_MESSAGE:Rye it is.:")},
	} {
		fork := must(b.c.ForkAsChat(t.Context(), connect.NewRequest(&nushiv1.ForkAsChatRequest{ChatId: b.id, ItemId: c.at.Id}))).ChatId
		b.shows(fork, c.want...)
	}
}

// A setting that adds tools or takes them away is told to deshi with the next
// message, and what is off can't be called. A chat it starts is a whole answer
// of the tool's, of which the row makes its link, live and after a restart.
func TestDeshiStartsAChat(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Hello.")},
		fake.Reply{toNushi("chat_new", `{"text":"Bake the rolls","title":"Rolls","model":"oven/rye-1"}`)}, fake.Reply{fake.Text("It is off.")},
		fake.Reply{toNushi("chat_new", `{"text":"Bake the rolls","title":"Rolls","model":"oven/rye-1"}`)}, fake.Reply{fake.Text("Started.")}, fake.Reply{fake.Text("Started.")})
	allow := func(on string) {
		testcheck.Write(t, filepath.Join(b.d.dataDir, "User", "settings.json"), `{"chats.agentsMessageChats": `+on+"}\n")
		b.d.settings.Look()
	}
	allow("false")
	b.say(b.id, "Hello")
	if sent := b.model(); strings.Contains(sent, "chat_new(") || !strings.Contains(sent, "- show(") {
		t.Errorf("with the setting off the model got %s", sent)
	}
	b.say(b.id, "Start one")
	if row := b.find(b.id, "chat_new"); row.Status != "failed" {
		t.Errorf("with the setting off its row is %v", row)
	}
	allow("true")
	b.say(b.id, "Now start one")
	if sent := b.model(); !strings.Contains(sent, "chat_new(") {
		t.Errorf("then it got %s", sent)
	}
	row := b.find(b.id, "chat_new")
	var made struct{ ID, State string }
	if row.Status != "completed" || json.Unmarshal([]byte(row.Text), &made) != nil || b.get(made.ID).Chat.GetStartedBy() != b.id {
		t.Errorf("its row is %v", row)
	}
	until(t, "the new chat's turn", func() bool { return strings.Contains(transcript(b.get(made.ID).Items), "Started.") })
	was := b.items(b.id)
	if b.reopen(b.id); b.items(b.id) != was {
		t.Errorf("after a restart\n%s\nwas\n%s", b.items(b.id), was)
	}
}

// A session that nobody sees can't ask the user nor write to other chats: the
// tools aren't there, and calling them all the same does nothing.
func TestDeshisHiddenSessionAsksNobody(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Hello.")}, asksFlour(), fake.Reply{toNushi("chat_send", `{"id":"none","text":"Hello"}`)}, fake.Reply{fake.Text("Two loaves.")})
	as := turnOnIn(t, b.d, "deshi")
	b.say(as.chat, "Hello")
	was := b.items(as.chat)
	report, err := b.d.chats.RunHidden(t.Context(), as.chat, "Count the loaves", nil)
	if err != nil || !strings.Contains(report, "Two loaves.") {
		t.Errorf("it said %q, %v", report, err)
	}
	sent := b.model()
	for _, name := range []string{"ask", "chat_send"} {
		if strings.Contains(sent, "\\n- "+name+"(") || !strings.Contains(sent, `has no tool \"`+name) {
			t.Errorf("%s is there: %s", name, sent)
		}
	}
	if !strings.Contains(sent, "\\n- show(") || b.items(as.chat) != was {
		t.Errorf("the model got %s, the chat shows %s", sent, b.items(as.chat))
	}
}

// The system prompt of a chat has what the settings file says as it begins: the
// user's text or Deshi's own, Nushi's part and the user's instructions. The app
// hears the two that aren't the user's. A chat that began before keeps what it had.
func TestDeshisSystemPrompt(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Yes.")}, fake.Reply{fake.Text("Yes.")})
	testcheck.Write(t, filepath.Join(b.d.dataDir, "User", "settings.json"), `{
		"deshi.prompt": "You bake in {{.Folder}}.",
		"deshi.instructions": "{{if .InGit}}\nWeigh the flour in {{.ProjectName}}.\nTwice.\n{{end}}"
	}`)
	b.d.settings.Look()
	// An invalid edit leaves the working templates in place for the next chat.
	for _, key := range []string{"deshi.prompt", "deshi.instructions"} {
		_, err := b.c.EditSettings(t.Context(), connect.NewRequest(&nushiv1.EditSettingsRequest{Edits: []*nushiv1.SettingsEdit{
			{Key: key, Value: `"{{.Unknown}}"`},
		}}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), key) {
			t.Fatalf("bad field in %s: %v", key, err)
		}
	}
	system := func(id string) string {
		b.say(id, "Ready?")
		var sent struct{ System string }
		testcheck.NoErr(t, json.Unmarshal([]byte(b.model()), &sent))
		return sent.System
	}
	told := must(b.c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{})))
	deshis, _, found := strings.Cut(told.DeshisPrompt, "{{.Folder}}")
	if got := system(b.id); !found || told.Prompt == "" || deshis == "" || !strings.HasPrefix(got, deshis) || !strings.HasSuffix(got, "\n\n"+told.Prompt) {
		t.Errorf("the chat from before has %q", got)
	}
	testcheck.Write(t, filepath.Join(b.folder, ".git"), "")
	want := "You bake in " + b.folder + ".\n\n" + told.Prompt + "\n\nFrom the user, for every chat:\nWeigh the flour in " + filepath.Base(b.folder) + ".\nTwice."
	if got := system(deshiChat(b.app, b.folder)); got != want {
		t.Errorf("a new one has %q", got)
	}
}

// A message of another chat's stands beside its note, which deshi reads as
// Nushi's word and not as the user's.
func TestAnotherChatWritesToDeshi(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Hello.")}, fake.Reply{fake.Text("On it.")})
	b.say(b.id, "Hello")
	from := b.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	b.say(from, "The oven")
	if text, failed := callTool(t, b.d, b.d.tools.Key(tools.Grant{Chat: from, Agent: "fake"}), "chat_send", map[string]any{"id": b.id, "text": "Bake at noon"}); failed {
		t.Fatal(text)
	}
	b.sees("On it.")
	if sent := b.model(); !strings.Contains(sent, `<note kind=\"nushi\"><nushi-from-chat id=\"`+from) || !strings.Contains(sent, `"text":"Bake at noon"`) {
		t.Errorf("the model got %s", sent)
	}
}

// With every tool there is, the assistant on, Nushi's lines in the note on tool servers stay
// under the 10 KB from which deshi gives only the names of a server's tools. A
// description that has grown too long fails here.
func TestNushisToolsStandWholeInTheNote(t *testing.T) {
	b := newBakery(t, fake.Reply{fake.Text("Hello.")})
	b.allowPruning(true)
	turnOnIn(t, b.d, "fake")
	id := b.start(&nushiv1.StartChatRequest{Agent: "deshi", Folder: b.folder, JiraSite: "https://garden-and-bakery.example.net", JiraKey: "BREAD-1234"})
	b.pick(id, "model", "oven/rye-1")
	b.say(id, "Hello")
	var sent struct {
		Messages []struct{ Content []struct{ Text string } }
	}
	testcheck.NoErr(t, json.Unmarshal([]byte(b.model()), &sent))
	_, lines, _ := strings.Cut(sent.Messages[0].Content[0].Text, "\nnushi: ")
	lines, _, whole := strings.Cut(lines, "</note>")
	t.Logf("Nushi's lines are %d bytes", len(lines))
	if !whole || len(lines) > 10<<10-len("nushi: ") {
		t.Errorf("Nushi's lines are %d bytes: %s", len(lines), lines)
	}
	all := listTools(t, b.d, b.d.tools.Key(tools.Grant{Chat: id, Agent: "deshi", Issue: &model.ChatIssue{Site: "https://garden-and-bakery.example.net", Key: "BREAD-1234"}}))
	for name := range all {
		if !strings.Contains(lines, "\n- "+name+"(") {
			t.Errorf("%s isn't there with its arguments", name)
		}
	}
	for _, name := range []string{"jira_comment", "todo_add", "chat_send", "chats_archive", "chats_delete", "chats_update", "preview_start"} {
		if all[name] == nil {
			t.Errorf("the chat has no %s: that isn't every tool", name)
		}
	}
	for _, name := range []string{"ask", "prune_context"} {
		if !strings.Contains(lines, "\n- "+name+"(") {
			t.Errorf("%s isn't there", name)
		}
	}
	// Every agent that can start is named too, more than any computer has.
	_, ready, _ := strings.Cut(string(all["chat_new"]), "Ready now: ")
	ready, _, _ = strings.Cut(ready, ".")
	if n := len(strings.Split(ready, ", ")); n < 10 || !strings.Contains(lines, ready) {
		t.Errorf("%d agents are ready (%s), or the note doesn't name them", n, ready)
	}
}

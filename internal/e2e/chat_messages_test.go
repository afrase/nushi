package e2e

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/knownagents"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// fromChats are chat id's user messages another chat sent, ended labels
// among them, as GetChat has them.
func (a *app) fromChats(id string) []*nushiv1.Item {
	var out []*nushiv1.Item
	for _, it := range a.get(id).Items {
		if it.GetKind() == nushiv1.ItemKind_ITEM_KIND_USER_MESSAGE && it.GetFromChat() != nil {
			out = append(out, it)
		}
	}
	return out
}

// keyOf is the tools key of chat id's own sessions.
func keyOf(d *daemon, id string) string { return d.tools.Key(tools.Grant{Chat: id, Agent: "fake"}) }

// One chat's agent sends another a message with chat_send, through the
// tools server's endpoint: it runs there as a turn of its own, its note
// and then the text, marked with the sender; the sender, which asked to
// be told, gets a turn of the note alone once it ends, and chat_read
// heads the message as the chat's, not the user's. Off, the tools are
// gone.
func TestAChatSendsToAnotherAndItRuns(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	checkout := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(checkout, "Checkout rework")
	labels := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(labels, "Price labels")
	key := keyOf(d, checkout)

	listed := listTools(t, d, key)
	for _, name := range []string{"chat_send", "chat_new"} {
		if !strings.Contains(string(listed[name]), `"annotations":{"destructiveHint":true,"openWorldHint":true}`) {
			t.Errorf("%s listed as %s", name, listed[name])
		}
	}

	text, failed := callTool(t, d, key, "chat_send", map[string]any{"id": labels, "text": "Run the tests and fix what fails.", "notify": true})
	if failed || text != `{"status":"sent","title":"Price labels"}` {
		t.Fatalf("chat_send: %q, failed %v", text, failed)
	}
	until(t, "the message's turn", func() bool { return len(a.fromChats(labels)) == 1 && !a.get(labels).Status.Busy })
	got := a.fromChats(labels)[0]
	if f := got.GetFromChat(); f.GetId() != checkout || f.GetTitle() != "Checkout rework" || f.GetEnded() != "" || got.GetText() != "Run the tests and fix what fails." {
		t.Errorf("the message: %v", got)
	}
	session := a.get(labels).Chat.SessionId
	prompts := d.history.Prompts(session)
	want := []string{`<nushi-from-chat id="` + checkout + `" title="Checkout rework"/>`, "Run the tests and fix what fails."}
	if last := prompts[len(prompts)-1]; !slices.Equal(last, want) {
		t.Errorf("the prompt: %q", last)
	}

	until(t, "the ended turn's label", func() bool { return len(a.fromChats(checkout)) == 1 })
	label := a.fromChats(checkout)[0]
	if f := label.GetFromChat(); f.GetId() != labels || f.GetTitle() != "Price labels" || f.GetEnded() != "done" || label.GetText() != "" {
		t.Errorf("the label: %v", label)
	}
	a.settled(checkout)
	prompts = d.history.Prompts(a.get(checkout).Chat.SessionId)
	if last := prompts[len(prompts)-1]; !slices.Equal(last, []string{`<nushi-chat-ended id="` + labels + `" title="Price labels" end="done"/>`}) {
		t.Errorf("the ended turn's prompt: %q", last)
	}

	read, failed := callTool(t, d, key, "chat_read", map[string]string{"id": labels})
	if failed || !strings.Contains(read, "## From chat \"Checkout rework\"") || !strings.Contains(read, "Run the tests and fix what fails.") {
		t.Errorf("chat_read: %q", read)
	}

	// The setting off: the tools go, and a call from a session that
	// listed them gets no tool.
	testcheck.Write(t, filepath.Join(d.dataDir, "User", "settings.json"), "{\"chats.agentsMessageChats\": false}\n")
	d.settings.Look()
	if _, ok := listTools(t, d, key)["chat_send"]; ok {
		t.Error("chat_send listed with the setting off")
	}
	if text, failed := callTool(t, d, key, "chat_send", map[string]any{"id": labels, "text": "again"}); !failed || !strings.Contains(text, "no tool") {
		t.Errorf("off: %q, failed %v", text, failed)
	}
	if n := len(a.fromChats(labels)); n != 1 {
		t.Errorf("off, %d messages", n)
	}
}

// A message whose turn leaves a Monitor watching tells its sender once, when
// the watch has ended and Claude's own turn on that has.
func TestAChatHearsOnceAWatchIsDone(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	lead := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	worker := a.start(&nushiv1.StartChatRequest{Agent: "claude-fake", Folder: t.TempDir()})
	if text, failed := callTool(t, d, keyOf(d, lead), "chat_send", map[string]any{"id": worker, "text": "monitor the build", "notify": true}); failed {
		t.Fatalf("chat_send: %q", text)
	}
	session := a.get(worker).Chat.SessionId
	until(t, "the watch", func() bool { st := a.get(worker).Status; return !st.Busy && st.Background == 1 })
	if !d.history.EndBackground(session) { // the watch ends
		t.Fatal("nothing to end")
	}
	until(t, "the watch's end", func() bool { return a.get(worker).Status.Background == 0 })
	if n := len(a.fromChats(lead)); n != 0 {
		t.Errorf("told %d times before Claude answered", n)
	}
	d.history.EndBackground(session) // and Claude's own turn on it comes
	until(t, "the ended turn's label", func() bool { return len(a.fromChats(lead)) == 1 })
	a.settled(lead)
	prompts := d.history.Prompts(a.get(lead).Chat.SessionId)
	if last := prompts[len(prompts)-1]; len(last) != 1 || !strings.HasSuffix(last[0], ` end="done"/>`) {
		t.Errorf("the ended turn's prompt: %q", last)
	}
}

// One chat's agent starts a chat with chat_new in its own folder, on its
// own agent: the chat records who started it and runs the first message
// as a turn of its own. A folder whose code for the agent nobody trusted
// is refused, and so is an unknown folder.
func TestAChatStartsANewChat(t *testing.T) {
	var trusted atomic.Bool
	trusted.Store(true)
	known := []knownagents.Agent{{Agent: agents.Agent{Name: "fake"}, Trust: trustOnFake{&trusted}}}
	d := startDaemonKnowing(t, t.TempDir(), &acptest.History{}, known)
	a := open(t, d)
	folder, _ := filepath.EvalSymlinks(t.TempDir())
	checkout := a.start(&nushiv1.StartChatRequest{Folder: folder})
	a.say(checkout, "Checkout rework")
	key := keyOf(d, checkout)

	text, failed := callTool(t, d, key, "chat_new", map[string]any{"text": "Split off the price labels."})
	var made struct{ ID, Project, Agent, State string }
	if failed || json.Unmarshal([]byte(text), &made) != nil || made.ID == "" || made.Project != folder || made.State != "working" {
		t.Fatalf("chat_new: %q, failed %v", text, failed)
	}
	until(t, "the new chat's turn", func() bool { return len(a.fromChats(made.ID)) == 1 && !a.get(made.ID).Status.Busy })
	chat := a.get(made.ID).Chat
	if chat.GetStartedBy() != checkout || chat.GetFolder() != folder || chat.GetTitle() != "Split off the price labels." {
		t.Errorf("the new chat: %v", chat)
	}
	if m := a.fromChats(made.ID)[0]; m.GetFromChat().GetId() != checkout || m.GetText() != "Split off the price labels." {
		t.Errorf("its first message: %v", m)
	}

	trusted.Store(false)
	text, failed = callTool(t, d, key, "chat_new", map[string]any{"text": "One more."})
	if !failed || !strings.Contains(text, "nobody trusted it") {
		t.Errorf("an untrusted folder: %q, failed %v", text, failed)
	}
	trusted.Store(true)
	text, failed = callTool(t, d, key, "chat_new", map[string]any{"text": "One more.", "project": t.TempDir()})
	if !failed || !strings.Contains(text, "only in a known project") {
		t.Errorf("a folder no chat has: %q, failed %v", text, failed)
	}
	n := 0
	for _, c := range must(a.c.ListChats(t.Context(), connect.NewRequest(&nushiv1.ListChatsRequest{}))).Chats {
		if c.GetStartedBy() == checkout {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d chats started by the chat", n)
	}
}

func TestChatNewInEmptySidebarProject(t *testing.T) {
	dir := t.TempDir()
	var trusted atomic.Bool
	trusted.Store(true)
	known := []knownagents.Agent{{Agent: agents.Agent{Name: "fake"}, Trust: trustOnFake{&trusted}}}
	d := startDaemonKnowing(t, dir, &acptest.History{}, known)
	a := open(t, d)
	from := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	key := keyOf(d, from)
	project, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	args := map[string]any{"text": "Design the labels.", "project": project}
	path := filepath.Join(dir, "app.json")
	data, err := json.Marshal(map[string][]string{"sidebarProjects": {project}})
	testcheck.NoErr(t, err)
	testcheck.Write(t, path, string(data))
	trusted.Store(false)
	if text, failed := callTool(t, d, key, "chat_new", args); !failed || !strings.Contains(text, "nobody trusted it") {
		t.Fatalf("untrusted project: %q, failed %v", text, failed)
	}
	trusted.Store(true)
	testcheck.Write(t, path, `{}`)
	if text, failed := callTool(t, d, key, "chat_new", args); !failed || !strings.Contains(text, "only in a known project") {
		t.Fatalf("removed project: %q, failed %v", text, failed)
	}
	testcheck.Write(t, path, string(data))
	text, failed := callTool(t, d, key, "chat_new", args)
	var made struct{ ID string }
	if failed || json.Unmarshal([]byte(text), &made) != nil || made.ID == "" || a.get(made.ID).Chat.GetFolder() != project {
		t.Fatalf("empty project: %q, failed %v", text, failed)
	}
}

// chat_new's title, model and effort are the new chat's: its agent is on
// them for its first turn, and chats_list and the sidebar show them. One
// that OpenCode doesn't offer is refused with the ones it does, and no
// client ever hears of a chat.
func TestAChatStartsANewChatOnAModel(t *testing.T) {
	var trusted atomic.Bool
	trusted.Store(true)
	d := startDaemonKnowing(t, t.TempDir(), &acptest.History{}, []knownagents.Agent{{Agent: agents.Agent{Name: "opencode"}, Trust: trustOnFake{&trusted}}},
		func(tm *chats.Timing) { tm.LateModels = 50 * time.Millisecond }) // no list comes late here
	a := open(t, d)
	folder, _ := filepath.EvalSymlinks(t.TempDir())
	from := a.start(&nushiv1.StartChatRequest{Folder: folder, Agent: "opencode"})
	key := keyOf(d, from)
	for _, refused := range []struct{ model, effort, want string }{
		{"small-pickle", "", "No chat was started: OpenCode doesn't offer that model. It offers: fake/fake-model (fake/Fake Model); opencode/big-pickle (opencode/Big Pickle)."},
		{"fake/fake-model", "huge", "No chat was started: OpenCode on fake/fake-model doesn't offer that effort. It offers: low; high; default."},
		{"opencode/big-pickle", "low", "No chat was started: OpenCode on opencode/big-pickle offers no choice of effort. Leave effort out."},
	} {
		text, failed := callTool(t, d, key, "chat_new", map[string]any{"text": "Bake.", "title": "Rye labels", "model": refused.model, "effort": refused.effort})
		if !failed || text != refused.want {
			t.Errorf("%s at %q: %q, failed %v", refused.model, refused.effort, text, failed)
		}
	}
	if chats := must(a.c.ListChats(t.Context(), connect.NewRequest(&nushiv1.ListChatsRequest{}))).Chats; len(chats) != 1 {
		t.Errorf("refused starts left %d chats", len(chats)-1)
	}

	text, failed := callTool(t, d, key, "chat_new", map[string]any{"text": "Split off the price labels.", "title": "Rye labels", "model": "FAKE/Fake Model", "effort": "Low"})
	var made struct{ ID, Model, Effort string }
	if failed || json.Unmarshal([]byte(text), &made) != nil || made.Model != "fake/fake-model" || made.Effort != "low" {
		t.Fatalf("chat_new: %q, failed %v", text, failed)
	}
	until(t, "the new chat's turn", func() bool { return len(a.fromChats(made.ID)) == 1 && !a.get(made.ID).Status.Busy })
	if got := a.get(made.ID).Chat.GetTitle(); got != "Rye labels" {
		t.Errorf("its title: %q", got)
	}
	if listed, _ := callTool(t, d, key, "chats_list", map[string]any{}); !strings.Contains(listed, `"title":"Rye labels"`) || !strings.Contains(listed, `"model":"fake/fake-model"`) {
		t.Errorf("chats_list: %s", listed)
	}
}

// A new opencode process lists the models of a freshly fetched catalogue
// only after its session has opened: chat_new waits for one of them.
func TestAChatStartsANewChatOnAModelThatComesLate(t *testing.T) {
	var trusted atomic.Bool
	trusted.Store(true)
	d := startDaemonKnowing(t, t.TempDir(), &acptest.History{LateModel: "bakery/rye-1"}, []knownagents.Agent{{Agent: agents.Agent{Name: "opencode"}, Trust: trustOnFake{&trusted}}})
	a := open(t, d)
	from := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	text, failed := callTool(t, d, keyOf(d, from), "chat_new", map[string]any{"text": "Bake.", "title": "Rye labels", "agent": "OpenCode", "model": "bakery/rye-1"})
	if failed || !strings.Contains(text, `"model":"bakery/rye-1"`) {
		t.Errorf("chat_new: %q, failed %v", text, failed)
	}
}

// chat_rename sets a chat's title as Rename does, this chat's when it
// names none: a client following the chats hears of it at once. The
// answer has the title to put back.
func TestAChatRenamesAChat(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	menu := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(menu, "Fix the menu page")
	labels := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(labels, "Price labels")
	key := keyOf(d, menu)
	if listed := listTools(t, d, key)["chat_rename"]; !strings.Contains(string(listed), `"annotations":{"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`) {
		t.Errorf("listed as %s", listed)
	}
	for _, tc := range []struct {
		id, title, old string
		args           map[string]any
	}{
		{labels, "Rye labels", "Price labels", map[string]any{"id": labels, "title": "Rye labels"}},
		{menu, "Menu", "Fix the menu page", map[string]any{"title": "Menu"}},
	} {
		text, failed := callTool(t, d, key, "chat_rename", tc.args)
		if want := fmt.Sprintf(`{"id":%q,"title":%q,"old":%q}`, tc.id, tc.title, tc.old); failed || text != want {
			t.Fatalf("chat_rename: %q, failed %v", text, failed)
		}
		a.waitFor("the new title "+tc.title, func(e *nushiv1.EventsResponse) bool { return e.ChatId == tc.id && e.GetChat().GetTitle() == tc.title })
	}
}

// Two chats that answer each other with chat_send stop at the hop limit:
// the 10th message in a row is refused, in words that say why. The user
// writing in either chat starts the count again.
func TestATwoChatLoopStopsAtTheHopLimit(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	one := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	two := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	from, to := one, two
	for round := 1; round < 10; round++ {
		if text, failed := callTool(t, d, keyOf(d, from), "chat_send", map[string]any{"id": to, "text": fmt.Sprintf("round %d", round)}); failed {
			t.Fatalf("round %d: %q", round, text)
		}
		until(t, fmt.Sprintf("round %d's turn", round), func() bool {
			got := a.fromChats(to)
			return len(got) > 0 && got[len(got)-1].GetText() == fmt.Sprintf("round %d", round) && !a.get(to).Status.Busy
		})
		from, to = to, from
	}
	text, failed := callTool(t, d, keyOf(d, from), "chat_send", map[string]any{"id": to, "text": "round 10"})
	if !failed || text != "This message would be the 10th in a row between chats. The user can start the next round." {
		t.Fatalf("the 10th: %q, failed %v", text, failed)
	}
	a.say(from, "start again")
	if text, failed := callTool(t, d, keyOf(d, from), "chat_send", map[string]any{"id": to, "text": "round 1 again"}); failed {
		t.Errorf("after the user wrote: %q", text)
	}
	a.settled(to)
}

// A schedule's run in the assistant's chat is a turn of its own, hop 0
// with a budget of its own: its chat_send goes every night, and the
// project chat gets each message under "Assistant". The schedule runs at
// 22:00, out of the way of the dream's 03:00.
func TestAScheduledRunSendsEveryNight(t *testing.T) {
	as := turnOn(t)
	garden := as.a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	as.write("schedules/seeds.md", "name: Seeds\nwhen: daily 22:00\non: true\n---\ntell the garden chat to update the seed list\n")
	key := keyOf(as.d, as.chat)
	nights := []time.Time{as.at(0, 22, 0), as.at(1, 22, 0)} // from the clock as it stands now; the dream runs at 03:00
	for night, due := range nights {
		as.tickAt(due.Add(-5 * time.Minute))
		until(t, "the run", func() bool { // a tick at the slot each look: the night's dream may still run at the first
			as.tickAt(due)
			last := as.schedule("seeds.md").GetLast()
			return last.GetOutcome() == "done" && last.GetDue() == due.UnixMilli()
		})
		if text, failed := callTool(t, as.d, key, "chat_send", map[string]any{"id": garden, "text": "Update the seed list."}); failed {
			t.Fatalf("night %d: %q", night+1, text)
		}
		until(t, "the garden chat's turn", func() bool { return len(as.a.fromChats(garden)) == night+1 && !as.a.get(garden).Status.Busy })
	}
	for _, m := range as.a.fromChats(garden) {
		if f := m.GetFromChat(); f.GetId() != as.chat || f.GetTitle() != "Assistant" {
			t.Errorf("a night's message: %v", m)
		}
	}
}

// A chat that tries something out in three new chats, as flow (i) of
// the design has it: each new chat's turn ends with the orchestrator told
// (hop 0 again), which sends the next step to each, for nine rounds; 30
// calls in all, and neither the hop limit nor the budget trips.
func TestAnOrchestratingChatRunsToTheEnd(t *testing.T) {
	var trusted atomic.Bool
	trusted.Store(true)
	known := []knownagents.Agent{{Agent: agents.Agent{Name: "fake"}, Trust: trustOnFake{&trusted}}}
	d := startDaemonKnowing(t, t.TempDir(), &acptest.History{}, known)
	a := open(t, d)
	lead := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(lead, "Try the recipe card")
	key := keyOf(d, lead)
	told := func(n int) {
		t.Helper()
		until(t, fmt.Sprintf("%d ended turns told", n), func() bool { return len(a.fromChats(lead)) == n && !a.get(lead).Status.Busy })
	}
	var tries []string
	for i := range 3 {
		text, failed := callTool(t, d, key, "chat_new", map[string]any{"text": fmt.Sprintf("Show the recipe card, try %d.", i+1), "notify": true})
		var made struct{ ID string }
		if failed || json.Unmarshal([]byte(text), &made) != nil {
			t.Fatalf("chat_new %d: %q", i+1, text)
		}
		tries = append(tries, made.ID)
	}
	told(3)
	for round := 1; round <= 9; round++ {
		for _, id := range tries {
			if text, failed := callTool(t, d, key, "chat_send", map[string]any{"id": id, "text": fmt.Sprintf("Step %d.", round), "notify": true}); failed {
				t.Fatalf("round %d: %q", round, text)
			}
		}
		told(3 + 3*round)
	}
}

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

// One chat's agent starts a chat with chat_new in its own folder, on its
// own agent: the chat records who started it and runs the first message
// as a turn of its own. A folder whose code for the agent nobody trusted
// is refused, and so is one no open chat has.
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
	if !failed || !strings.Contains(text, "only in a project that has an open chat") {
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

package e2e

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// turnOn is a daemon on its own data folder with the assistant turned on
// for the fake agent, and an app on it.
func turnOn(t *testing.T) *assistantRun {
	t.Helper()
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	return turnOnIn(t, d, "fake")
}

// turnOnIn turns the assistant on in d for agent, through a new app.
func turnOnIn(t *testing.T, d *daemon, agent string) *assistantRun {
	t.Helper()
	a := open(t, d)
	on := must(a.c.SetAssistant(t.Context(), connect.NewRequest(&nushiv1.SetAssistantRequest{On: true, Agent: agent, About: "I keep bees."}))).Assistant
	if !on.GetOn() || on.GetChatId() == "" || on.GetProblem() != "" {
		t.Fatalf("turned on: %v", on)
	}
	return &assistantRun{t: t, d: d, a: a, home: on.GetHome(), chat: on.GetChatId()}
}

// session is the assistant's chat's agent session now.
func (as *assistantRun) session() string { return as.a.get(as.chat).Chat.SessionId }

// record is the assistant's chat's record as the chats keep it.
func (as *assistantRun) record() model.ChatRecord {
	as.t.Helper()
	rec, err := as.d.chats.Session(as.chat)
	if err != nil {
		as.t.Fatal(err)
	}
	return rec
}

// sentTo counts the prompts of session that hold text.
func (as *assistantRun) sentTo(session, text string) int {
	n := 0
	for _, p := range as.d.history.Prompts(session) {
		if strings.Contains(strings.Join(p, "\n"), text) {
			n++
		}
	}
	return n
}

// answered waits for the agent's reply to text in the chat (the fake's
// "You said: " and the text), and for the turn to end.
func (as *assistantRun) answered(text string) {
	as.t.Helper()
	until(as.t, "the reply to "+text, func() bool {
		got := as.a.get(as.chat)
		if got.Status.Busy {
			return false
		}
		for _, it := range got.Items {
			if it.GetKind() == nushiv1.ItemKind_ITEM_KIND_AGENT_MESSAGE && strings.Contains(it.GetText(), text) {
				return true
			}
		}
		return false
	})
}

// state is assistant.json in <data>/assistant.
func (as *assistantRun) state() assistantState {
	as.t.Helper()
	var st assistantState
	testcheck.NoErr(as.t, json.Unmarshal([]byte(as.file(filepath.Join(as.d.dataDir, "assistant", "assistant.json"))), &st))
	return st
}

// assistantState is what the tests read of assistant.json.
type assistantState struct {
	RollPending string
	Dreamed     map[string]int64
	Offers      *bool
}

// rollPending waits for a roll marked pending for why.
func (as *assistantRun) rollPending(why string) {
	as.t.Helper()
	until(as.t, "a roll pending for "+why, func() bool { return as.state().RollPending == why })
}

// earlier are the ids of the chat's earlier sessions, oldest first.
func (as *assistantRun) earlier() []string {
	var ids []string
	for _, e := range as.record().Earlier {
		ids = append(ids, e.ID)
	}
	return ids
}

// The assistant's chat goes on after failures (ADR 0168, beta 2), on
// the daemon that ships: a reopen that fails rolls it, and the message
// that waited is answered from the new session; a prompt that failed
// before any tool call goes once more, unchanged, to a fresh session;
// two failed turns that ran a tool send nothing again, but the next
// prompt opens a fresh session first.
func TestTheAssistantGoesOnAfterFailures(t *testing.T) {
	as := turnOn(t)
	ctx := t.Context()
	as.a.say(as.chat, "hello there")
	first := as.session()

	// A failed reopen: the chat asleep, its session's load fails.
	must(as.a.c.SleepChat(ctx, connect.NewRequest(&nushiv1.SleepChatRequest{ChatId: as.chat})))
	as.d.history.FailLoad(as.home)
	as.a.send(as.chat, "after a failed reopen")
	as.answered("after a failed reopen")
	second := as.session()
	if second == first || as.sentTo(second, "after a failed reopen") != 1 || as.sentTo(first, "after a failed reopen") != 0 {
		t.Errorf("after the failed reopen: session %q (was %q), sent %d to it, %d to the old one",
			second, first, as.sentTo(second, "after a failed reopen"), as.sentTo(first, "after a failed reopen"))
	}
	if !slices.Contains(as.earlier(), first) {
		t.Errorf("earlier %q lacks %q", as.earlier(), first)
	}

	// A failed prompt that ran no tool: sent once more to a new session.
	as.a.send(as.chat, "fail once: tidy the shelf")
	as.answered("fail once: tidy the shelf")
	third := as.session()
	if third == second || as.sentTo(second, "fail once: tidy the shelf") != 1 || as.sentTo(third, "fail once: tidy the shelf") != 1 {
		t.Errorf("after the failed prompt: session %q (was %q), sent %d to the old one, %d to the new",
			third, second, as.sentTo(second, "fail once: tidy the shelf"), as.sentTo(third, "fail once: tidy the shelf"))
	}
	failedNotices := func() int {
		n := 0
		for _, it := range as.a.get(as.chat).Items {
			if it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE && strings.HasPrefix(it.GetText(), "The turn failed") {
				n++
			}
		}
		return n
	}
	if n := failedNotices(); n != 0 {
		t.Errorf("%d failed-turn notices after the prompt went again", n)
	}

	// Two failed turns that ran a tool: nothing sent again, each keeps its
	// notice, and the next prompt goes to a fresh session.
	as.a.say(as.chat, "tool run, then fail once: first")
	as.a.say(as.chat, "tool run, then fail once: second")
	// The assistant hears the turn's end on its own: its worker marks the
	// roll, then writes the turn to chat/, so the day file holding it says
	// the mark is seen.
	as.inDays("tool run, then fail once: second")
	as.rollPending("failed")
	if got := as.session(); got != third || failedNotices() != 2 {
		t.Errorf("after two failed turns that ran a tool: session %q (was %q), %d notices", got, third, failedNotices())
	}
	as.a.say(as.chat, "after two failures")
	fourth := as.session()
	if fourth == third || as.sentTo(fourth, "after two failures") != 1 || as.sentTo(third, "after two failures") != 0 {
		t.Errorf("after two failures: session %q (was %q)", fourth, third)
	}
	for _, line := range []string{"first", "second"} {
		if n := as.sentTo(fourth, "fail once: "+line); n != 0 {
			t.Errorf("the failed turn %q went again %d times", line, n)
		}
	}
	if got := as.earlier(); !slices.Equal(got[len(got)-3:], []string{first, second, third}) {
		t.Errorf("earlier %q", got)
	}
}

// The agent switch (ADR 0168, beta 2) moves the assistant's chat to a
// second fake kind: its record names the first agent's session in
// Earlier, its items stay, its events after the switch come with higher
// seqs, and the new agent's first session opens in the home on an
// AGENTS.md written for it, which holds the conversation so far.
func TestTheAssistantSwitchesItsAgent(t *testing.T) {
	as := turnOn(t)
	ctx := t.Context()
	as.a.say(as.chat, "hello before the switch")
	first := as.session()
	seq := as.a.get(as.chat).Seq
	agentsBefore := as.read("AGENTS.md")
	sessions := len(as.d.sent.all())

	on := must(as.a.c.SetAssistantAgent(ctx, connect.NewRequest(&nushiv1.SetAssistantAgentRequest{Agent: "claude-fake"}))).Assistant
	if on.GetAgent() != "claude-fake" || on.GetChatId() != as.chat {
		t.Fatalf("switched: %v", on)
	}
	rec := as.record()
	if rec.Agent != "claude-fake" || rec.SessionID != "" || len(rec.Earlier) == 0 ||
		rec.Earlier[len(rec.Earlier)-1] != (model.AgentSession{ID: first, Folder: rec.Folder, Agent: "fake"}) {
		t.Errorf("the record after the switch: agent %q, session %q, earlier %v", rec.Agent, rec.SessionID, rec.Earlier)
	}
	agents := as.read("AGENTS.md")
	if agents == agentsBefore || !strings.Contains(agents, "hello before the switch") {
		t.Errorf("AGENTS.md wasn't written for the new agent: %q", agents)
	}

	// The next prompt opens the new agent's session in the home; the
	// first agent's items are still the chat's.
	b := open(as.t, as.d)
	as.a.say(as.chat, "hello after the switch")
	after := b.waitFor("an event after the switch", func(e *nushiv1.EventsResponse) bool { return e.ChatId == as.chat && e.Seq != 0 })
	if after.Seq <= seq || as.a.get(as.chat).Seq <= seq {
		t.Errorf("an event after the switch has seq %d, and GetChat %d, not after %d", after.Seq, as.a.get(as.chat).Seq, seq)
	}
	if got := as.session(); got == "" || got == first || len(as.d.sent.all()) != sessions+1 || as.sentTo(got, "hello after the switch") != 1 {
		t.Errorf("after the switch: session %q (was %q), %d session/news", got, first, len(as.d.sent.all())-sessions)
	}
	var texts []string
	for _, it := range as.a.get(as.chat).Items {
		texts = append(texts, it.GetText())
	}
	for _, want := range []string{"hello before the switch", "hello after the switch"} {
		if !slices.Contains(texts, want) {
			t.Errorf("the chat's items %q lack %q", texts, want)
		}
	}
}

// dreamNow runs the dream with rule as its task (an "append to" line
// the fake agent carries out), a minute after the last one, and returns
// the run once its record is listed.
func (as *assistantRun) dreamNow(rule string) *nushiv1.Dream {
	as.t.Helper()
	as.d.clock.Add(time.Minute)
	ran := len(as.dreams().GetDreams())
	as.write("schedules/dream.md", "name: Dream\nwhen: daily 05:00\non: true\n---\n"+rule+"\n")
	must(as.a.c.RunScheduleNow(as.t.Context(), connect.NewRequest(&nushiv1.RunScheduleNowRequest{File: "dream.md"})))
	until(as.t, "the dream's end", func() bool {
		l := as.dreams()
		return len(l.GetDreams()) > ran && l.GetDreams()[0].GetEnded() != 0 && as.schedule("dream.md").GetRunning() == nil
	})
	return as.dreams().GetDreams()[0]
}

// dreams is ListDreams' answer.
func (as *assistantRun) dreams() *nushiv1.ListDreamsResponse {
	return must(as.a.c.ListDreams(as.t.Context(), connect.NewRequest(&nushiv1.ListDreamsRequest{})))
}

// undo undoes run, which must be the one ListDreams names next.
func (as *assistantRun) undo(run string) *nushiv1.Dream {
	as.t.Helper()
	if next := as.dreams().GetNext(); next != run {
		as.t.Fatalf("the next to undo is %q, not %q", next, run)
	}
	return must(as.a.c.UndoDream(as.t.Context(), connect.NewRequest(&nushiv1.UndoDreamRequest{Run: run}))).Dream
}

// Undo last dream (ADR 0168, beta 2) on the daemon that ships: a dream
// that changed MEMORY.md is listed with its count; Undo puts the file
// and the dream's offsets back and marks a roll, which waits for the
// chat's quiet; a second Undo steps back one run more; and an Undo
// whose lines the user edited since keeps the file and puts the run's
// earlier text in restored/.
func TestTheAssistantUndoesItsDreams(t *testing.T) {
	as := turnOn(t)
	as.a.say(as.chat, "hello before the first dream")
	before := as.read("MEMORY.md")
	first := as.dreamNow("append to MEMORY.md: - Likes green tea")
	afterFirst := as.state().Dreamed
	as.a.say(as.chat, "hello before the second dream")
	second := as.dreamNow("append to MEMORY.md: - Keeps two hives")
	if second.GetRun() == first.GetRun() || second.GetAdded() < 1 || as.dreams().GetNext() != second.GetRun() {
		t.Fatalf("the dreams: %v", as.dreams())
	}
	if mem := as.read("MEMORY.md"); !strings.Contains(mem, "green tea") || !strings.Contains(mem, "two hives") {
		t.Fatalf("MEMORY.md after two dreams: %q", mem)
	}

	// The dreams' roll first, after ten quiet minutes.
	session := as.session()
	as.d.clock.Add(11 * time.Minute)
	as.tick()
	until(t, "the dreams' roll", func() bool { return as.session() != session && as.state().RollPending == "" })

	// Undo the second: its line goes, the first's stays, the offsets are
	// the first's, and a roll waits for ten quiet minutes after the
	// chat's last turn.
	as.a.say(as.chat, "hello after the roll")
	session = as.session()
	if undone := as.undo(second.GetRun()); undone.GetUndone() == 0 {
		t.Errorf("undone: %v", undone)
	}
	if mem := as.read("MEMORY.md"); !strings.Contains(mem, "green tea") || strings.Contains(mem, "two hives") {
		t.Errorf("MEMORY.md after Undo: %q", mem)
	}
	if got := as.state().Dreamed; !maps.Equal(got, afterFirst) {
		t.Errorf("the offsets after Undo: %v, want %v", got, afterFirst)
	}
	as.rollPending("undo")
	as.tick()
	if got := as.session(); got != session {
		t.Errorf("rolled at once: %q", got)
	}
	as.d.clock.Add(11 * time.Minute)
	as.tick()
	until(t, "the roll after Undo", func() bool { return as.session() != session })

	// A second Undo steps back the first dream.
	if as.undo(first.GetRun()); as.read("MEMORY.md") != before || len(as.state().Dreamed) != 0 {
		t.Errorf("after the second Undo: MEMORY.md %q, offsets %v", as.read("MEMORY.md"), as.state().Dreamed)
	}

	// A clash: the user edited the dream's line since, so the file stays
	// and the run's earlier text goes to restored/.
	as.a.say(as.chat, "hello before the third dream")
	third := as.dreamNow("append to MEMORY.md: - Grows tomatoes")
	as.write("MEMORY.md", strings.Replace(as.read("MEMORY.md"), "- Grows tomatoes", "- Grows tomatoes and basil", 1))
	undone := as.undo(third.GetRun())
	kept, err := filepath.Glob(filepath.Join(as.home, "restored", "*", "MEMORY.md"))
	testcheck.NoErr(t, err)
	if undone.GetRestored() == "" || len(kept) != 1 || !strings.Contains(as.read("MEMORY.md"), "and basil") {
		t.Fatalf("a clashing Undo: %v, restored %q, MEMORY.md %q", undone, kept, as.read("MEMORY.md"))
	}
	if restored := as.file(kept[0]); strings.Contains(restored, "tomatoes") {
		t.Errorf("restored/ holds the dream's line: %q", restored)
	}
}

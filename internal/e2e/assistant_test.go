package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// The assistant (ADR 0168) on the daemon that ships, its chat on the fake
// agent and its clock the test's: Turn on, a prompt and its day file, a
// schedule's run that waits on the user while a tick finds a schedule
// the turn added, a quiet run, the dream and the roll it calls
// for once the chat is quiet, a roll for an edit of SOUL.md, then Turn
// off and on again. The test waits on items and on what the daemon
// answers, never on the order of status events.
func TestTheAssistant(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	as := &assistantRun{t: t, d: d, a: a, home: filepath.Join(d.dataDir, "assistant", "home")}
	day1 := d.clock.Now()
	at := func(day int, hour, minute int) time.Time {
		y, m, dd := day1.Date()
		return time.Date(y, m, dd+day, hour, minute, 0, 0, day1.Location())
	}

	// Turn on: the home with its starter files, the "Start" commit, and
	// the chat, listed.
	on := must(a.c.SetAssistant(t.Context(), connect.NewRequest(&nushiv1.SetAssistantRequest{On: true, Agent: "fake", About: "I keep bees."}))).Assistant
	if !on.GetOn() || on.GetChatId() == "" || on.GetProblem() != "" || on.GetHome() != as.home {
		t.Fatalf("turned on: %v", on)
	}
	chat := on.GetChatId()
	as.chat = chat
	if soul := as.read("SOUL.md"); !strings.Contains(soul, "I keep bees.") {
		t.Errorf("SOUL.md: %q", soul)
	}
	if as.read("schedules/dream.md") == "" || as.read("MEMORY.md") == "" {
		t.Error("the starter files are missing")
	}
	as.committed("Start")
	if !as.listed() {
		t.Error("the assistant's chat isn't listed while it is on")
	}

	// A prompt: its words in a chat/ day file.
	a.say(chat, "hello there")
	as.inDays("hello there")

	// Two schedules written while the chat is idle: a tick takes them in
	// with no notice, and commits them.
	as.write("schedules/check-in.md", "name: Check-in\nwhen: daily 10:00\non: true\n---\npermission to look at the hives\n")
	as.write("schedules/quiet-look.md", "name: Quiet look\nwhen: daily 11:00\non: true\n---\nanswer quietly unless something is new\n")
	d.clock.Set(at(0, 9, 1))
	as.tick()
	as.committed("Schedules changed")

	// 10:00: Check-in fires, after its "Before" commit (which takes in
	// the user's own edit), with its tag in the agent's prompt. It waits
	// on the user, letting the computer sleep; a schedule the turn adds
	// meanwhile, found by a tick, gets its notice at the turn's end, and
	// the run is "done".
	as.write("TODO.md", "# To do\n\n- [ ] Order more frames\n\n## Done\n")
	d.clock.Set(at(0, 10, 0))
	as.tick()
	perm := a.waitFor("the scheduled run's permission", func(e *nushiv1.EventsResponse) bool {
		return e.ChatId == chat && pendingPermission(e)
	}).GetItem().GetItem()
	as.committed("Before Check-in")
	until(t, "the run waiting on the user", func() bool {
		r := as.schedule("check-in.md").GetRunning()
		return r.GetOutcome() == "waiting" && r.GetStarted() != 0
	})
	if held, taken := d.awake.count(); held != 0 || taken != 1 {
		t.Errorf("waiting on the user: %d keep-awakes held, %d taken", held, taken)
	}
	prompts := d.history.Prompts(a.get(chat).Chat.SessionId)
	if last := strings.Join(prompts[len(prompts)-1], "\n"); !strings.Contains(last, `<nushi-scheduled name="Check-in"`) || !strings.Contains(last, "permission to look") {
		t.Errorf("the scheduled prompt: %q", last)
	}
	as.write("schedules/later.md", "name: Later\nwhen: daily 23:00\non: false\n---\nsay goodnight\n")
	as.tick()
	must(a.c.AnswerPermission(t.Context(), connect.NewRequest(&nushiv1.AnswerPermissionRequest{ChatId: chat, ItemId: perm.GetId(), OptionId: "allow"})))
	as.notice("Schedule added: Later")
	until(t, "the run's end", func() bool { return as.schedule("check-in.md").GetLast().GetOutcome() == "done" })
	until(t, "the keep-awake let go", func() bool { held, _ := d.awake.count(); return held == 0 })
	// Taken again once answered, unless the turn ended first.
	if _, taken := d.awake.count(); taken < 1 || taken > 2 {
		t.Errorf("the run took the keep-awake %d times", taken)
	}

	// 11:00: a quiet run: its turn is quiet, nothing of it reaches chat/,
	// and its outcome says so.
	d.clock.Set(at(0, 11, 0))
	as.tick()
	a.waitFor("the quiet run's end", func(e *nushiv1.EventsResponse) bool {
		return e.ChatId == chat && e.GetStatus().GetEnded() != nushiv1.TurnEnd_TURN_END_UNSPECIFIED && e.GetStatus().GetQuiet()
	})
	until(t, "the quiet outcome", func() bool { return as.schedule("quiet-look.md").GetLast().GetOutcome() == "quiet" })
	quiet := 0
	for _, it := range a.get(chat).Items {
		if strings.Contains(it.GetText(), "answer quietly") || it.GetText() == "<nushi-quiet/>" {
			if !it.GetQuiet() {
				t.Errorf("an item of the quiet run isn't quiet: %v", it)
			}
			quiet++
		}
	}
	if quiet != 2 {
		t.Errorf("%d items of the quiet run", quiet)
	}
	as.writesDays() // the end's work done
	if days := as.days(); strings.Contains(days, "answer quietly") || strings.Contains(days, "nushi-quiet") {
		t.Errorf("the quiet run in chat/: %q", days)
	}

	// The next morning, 04:55: a turn that waits on the user while the
	// dream's file gets its rules (the dream appends to MEMORY.md) and is
	// moved to 05:00, away from a night's change of daylight saving time;
	// its end gives the notice and is written to chat/, so both followers
	// saw it end before 05:00.
	d.clock.Set(at(1, 4, 55))
	a.send(chat, "permission for a late note")
	perm = a.waitFor("the late turn's permission", func(e *nushiv1.EventsResponse) bool {
		return e.ChatId == chat && pendingPermission(e) && e.GetItem().GetItem().GetId() != perm.GetId()
	}).GetItem().GetItem()
	as.write("schedules/dream.md", "name: Dream\nwhen: daily 05:00\non: true\n---\nappend to MEMORY.md: - Likes green tea in the morning\n")
	must(a.c.AnswerPermission(t.Context(), connect.NewRequest(&nushiv1.AnswerPermissionRequest{ChatId: chat, ItemId: perm.GetId(), OptionId: "allow"})))
	as.notice("Schedule changed: Memory consolidation")
	as.inDays("permission for a late note")

	// 05:00: the dream, in a hidden session of its own, between its two
	// commits ("Before dream" taking in the user's own edit); it moves
	// its offsets and marks a roll, which waits for ten quiet minutes.
	as.write("journal/bees.md", "Two hives, both calm.\n")
	sessions := len(d.sent.all())
	session := a.get(chat).Chat.SessionId
	d.clock.Set(at(1, 5, 0))
	as.tick()
	until(t, "the dream's end", func() bool { return as.schedule("dream.md").GetLast().GetOutcome() == "done" })
	as.committed("Before dream")
	as.committed("Dream " + at(1, 5, 0).Format(time.DateOnly))
	if got := len(d.sent.all()); got != sessions+1 {
		t.Errorf("the dream opened %d sessions, want 1", got-sessions)
	}
	if !strings.Contains(as.read("MEMORY.md"), "green tea") {
		t.Errorf("MEMORY.md after the dream: %q", as.read("MEMORY.md"))
	}
	var state struct{ Dreamed map[string]int64 }
	testcheck.NoErr(t, json.Unmarshal([]byte(as.file(filepath.Join(d.dataDir, "assistant", "assistant.json"))), &state))
	if len(state.Dreamed) == 0 {
		t.Error("the dream moved no offset")
	}
	d.clock.Set(at(1, 5, 1))
	as.tick()
	if got := a.get(chat).Chat.SessionId; got != session || len(d.sent.all()) != sessions+1 {
		t.Fatalf("rolled after 6 quiet minutes: session %q, %d session/news", got, len(d.sent.all())-sessions)
	}
	d.clock.Set(at(1, 5, 5))
	as.tick()
	until(t, "the roll", func() bool { return a.get(chat).Chat.SessionId != session })
	if agents := as.read("AGENTS.md"); !strings.Contains(agents, "green tea") {
		t.Errorf("AGENTS.md after the roll: %q", agents)
	}

	// An edit of SOUL.md rolls the same way, the chat quiet already.
	session = a.get(chat).Chat.SessionId
	as.write("SOUL.md", "# About me\n\nI keep bees and grow tomatoes.\n")
	d.clock.Set(at(1, 5, 6))
	as.tick()
	until(t, "the roll for SOUL.md", func() bool { return a.get(chat).Chat.SessionId != session })
	if agents := as.read("AGENTS.md"); !strings.Contains(agents, "grow tomatoes") {
		t.Errorf("AGENTS.md after SOUL.md's roll: %q", agents)
	}

	// Turn off: the chat leaves ListChats and another chat's chats_list,
	// and a slot due meanwhile never fires.
	as.write("schedules/tea.md", "name: Tea\nwhen: daily 06:00\non: true\n---\nsay it is time for tea\n")
	d.clock.Set(at(1, 5, 10))
	as.tick()
	off := must(a.c.SetAssistant(t.Context(), connect.NewRequest(&nushiv1.SetAssistantRequest{On: false}))).Assistant
	if off.GetOn() || off.GetChatId() != chat {
		t.Fatalf("turned off: %v", off)
	}
	if as.listed() {
		t.Error("the assistant's chat is listed while it is off")
	}
	other := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	key := d.tools.Key(tools.Grant{Chat: other, Agent: "fake"})
	if text, failed := callTool(t, d, key, "chats_list", map[string]any{}); failed || strings.Contains(text, chat) {
		t.Errorf("chats_list while off: %q, failed %v", text, failed)
	}
	prompted := len(d.history.Prompts(a.get(chat).Chat.SessionId))
	d.clock.Set(at(1, 6, 0))
	as.tick()
	if got := len(d.history.Prompts(a.get(chat).Chat.SessionId)); got != prompted || as.schedule("tea.md").GetLast() != nil {
		t.Errorf("a slot fired while off: %d prompts, last run %v", got-prompted, as.schedule("tea.md").GetLast())
	}

	// Turn on again: the same chat, its home as it was.
	again := must(a.c.SetAssistant(t.Context(), connect.NewRequest(&nushiv1.SetAssistantRequest{On: true}))).Assistant
	if !again.GetOn() || again.GetChatId() != chat || again.GetAgent() != "fake" {
		t.Fatalf("turned on again: %v", again)
	}
	if !as.listed() || !strings.Contains(as.read("MEMORY.md"), "green tea") || !strings.Contains(as.read("SOUL.md"), "tomatoes") {
		t.Error("turning on again lost the chat or the home")
	}
}

// assistantRun is a test's view of the assistant: its home and chat,
// through the app and the files.
type assistantRun struct {
	t          *testing.T
	d          *daemon
	a          *app
	home, chat string
}

// tick runs one of the daemon's ticks, and returns once it is done.
func (as *assistantRun) tick() {
	as.t.Helper()
	ctx, cancel := context.WithTimeout(as.t.Context(), 5*time.Second)
	defer cancel()
	if err := as.d.clock.Tick(ctx); err != nil {
		as.t.Fatalf("the tick: %v", err)
	}
}

// file is the file at path, "" when it is missing.
func (as *assistantRun) file(path string) string {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		as.t.Fatal(err)
	}
	return string(data)
}

// read is the home's file name.
func (as *assistantRun) read(name string) string { return as.file(filepath.Join(as.home, name)) }

// write writes the home's file name, as the user or the agent would.
func (as *assistantRun) write(name, text string) {
	as.t.Helper()
	testcheck.Write(as.t, filepath.Join(as.home, name), text)
}

// days are the home's chat/ day files, one after the other.
func (as *assistantRun) days() string {
	as.t.Helper()
	files, err := filepath.Glob(filepath.Join(as.home, "chat", "*.md"))
	testcheck.NoErr(as.t, err)
	var b strings.Builder
	for _, f := range files {
		b.WriteString(as.file(f))
	}
	return b.String()
}

// inDays waits for text in the day files.
func (as *assistantRun) inDays(text string) {
	as.t.Helper()
	until(as.t, text+" in chat/", func() bool { return strings.Contains(as.days(), text) })
}

// writesDays waits until the day files hold the chat's last plain
// message ("hello"), sent now: what the turns' ends before it left to
// write is written then, as the assistant writes them in order.
func (as *assistantRun) writesDays() {
	as.t.Helper()
	as.a.say(as.chat, "one more hello")
	as.inDays("one more hello")
}

// committed checks the home's git store has a commit of message.
func (as *assistantRun) committed(message string) {
	as.t.Helper()
	log := testcheck.Git(as.t, filepath.Join(as.d.dataDir, "assistant", "history.git"), "log", "--format=%s")
	for line := range strings.Lines(log) {
		if strings.TrimSpace(line) == message {
			return
		}
	}
	as.t.Errorf("no commit %q in %q", message, log)
}

// schedule is the schedule of file as ListSchedules has it.
func (as *assistantRun) schedule(file string) *nushiv1.Schedule {
	for _, s := range must(as.a.c.ListSchedules(as.t.Context(), connect.NewRequest(&nushiv1.ListSchedulesRequest{}))).Schedules {
		if s.GetFile() == file {
			return s
		}
	}
	return nil
}

// listed says ListChats lists the assistant's chat.
func (as *assistantRun) listed() bool {
	for _, c := range must(as.a.c.ListChats(as.t.Context(), connect.NewRequest(&nushiv1.ListChatsRequest{}))).Chats {
		if c.GetId() == as.chat {
			return true
		}
	}
	return false
}

// notice waits for a notice in the assistant's chat saying text.
func (as *assistantRun) notice(text string) {
	as.t.Helper()
	as.a.waitFor("the notice "+text, func(e *nushiv1.EventsResponse) bool {
		it := e.GetItem().GetItem()
		return e.ChatId == as.chat && it.GetKind() == nushiv1.ItemKind_ITEM_KIND_NOTICE && it.GetText() == text
	})
}

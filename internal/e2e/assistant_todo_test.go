package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// The To do list through the daemon: an item's project resolves to a
// chat's project folder, a tick moves the line and tells the app, and an
// edit the agent makes reaches the app at the next tick, after the
// rule's pick at the day's first.
func TestTheTodoList(t *testing.T) {
	as := turnOn(t)
	folder := filepath.Join(t.TempDir(), "bakery-site")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	as.a.start(&nushiv1.StartChatRequest{Folder: folder})
	as.write("TODO.md", "# To do\n- [ ] Fix the coupon rounding (project: bakery-site)\n- [ ] Call Ivy (project: orchard)\n\n## Done\n")
	ctx := t.Context()
	l := must(as.a.c.ListTodo(ctx, connect.NewRequest(&nushiv1.ListTodoRequest{})))
	if len(l.GetEntries()) != 2 {
		t.Fatalf("listed %v", l)
	}
	coupon, ivy := l.GetEntries()[0], l.GetEntries()[1]
	if filepath.Base(coupon.GetProjectFolder()) != "bakery-site" || coupon.GetProjectWhy() != "" {
		t.Errorf("bakery-site: %v", coupon)
	}
	if ivy.GetProjectWhy() != "No project named orchard in Nushi." {
		t.Errorf("orchard: %v", ivy)
	}
	ch := must(as.a.c.ChangeTodo(ctx, connect.NewRequest(&nushiv1.ChangeTodoRequest{Version: l.GetVersion(), Index: ivy.GetIndex(),
		Line: ivy.GetLine(), Op: "tick"})))
	if ch.GetChanged() || ch.GetUndo() == "" || !strings.Contains(as.read("TODO.md"), "## Done\n- [x] Call Ivy (project: orchard; done ") {
		t.Fatalf("tick: %v\n%s", ch, as.read("TODO.md"))
	}
	as.a.waitFor("the tick's todo_changed", func(e *nushiv1.EventsResponse) bool { return e.GetTodoChanged() })
	as.tick() // the day's first: the rule picks what is open
	as.a.waitFor("the pick's todo_changed", func(e *nushiv1.EventsResponse) bool { return e.GetTodoChanged() })
	if !strings.Contains(as.read("TODO.md"), "- [ ] Fix the coupon rounding (project: bakery-site; today: ") {
		t.Errorf("not picked: %s", as.read("TODO.md"))
	}
	as.write("TODO.md", as.read("TODO.md")+"- [ ] The agent's own\n")
	as.tick()
	as.a.waitFor("the hand edit's todo_changed", func(e *nushiv1.EventsResponse) bool { return e.GetTodoChanged() })
}

// A focus chat through the daemon (the fake agent): Open gives a fresh
// session beside the assistant's chat and sends nothing; the user's first
// message there goes after the item's tag, and the chat survives a roll of the main chat and a daemon restart, still
// answering; a Result it writes after the restart comes back to the main
// chat as a notice.
func TestAFocusChat(t *testing.T) {
	as := turnOn(t)
	as.a.say(as.chat, "good morning")
	as.write("TODO.md", "# To do\n- [ ] Send Rosa the sourdough order numbers (from: me 2026-12-13)\n")
	ctx := t.Context()
	l := must(as.a.c.ListTodo(ctx, connect.NewRequest(&nushiv1.ListTodoRequest{})))
	var f *nushiv1.OpenTodoFocusResponse
	// The day's first tick may pick the item meanwhile, changing its line:
	// the answer is the list as it is then, as the app takes it.
	for range 3 {
		e := l.GetEntries()[0]
		f = must(as.a.c.OpenTodoFocus(ctx, connect.NewRequest(&nushiv1.OpenTodoFocusRequest{Version: l.GetVersion(), Index: e.GetIndex(),
			Line: e.GetLine()})))
		if !f.GetChanged() {
			break
		}
		l = f.GetList()
	}
	focus := f.GetChatId()
	if focus == "" || f.GetChanged() {
		t.Fatalf("opened %v", f)
	}
	opened := as.a.get(focus)
	note := opened.Chat.GetTodo()
	if !strings.HasPrefix(note, "todo/") || len(opened.Items) != 0 || len(as.d.history.Prompts(opened.Chat.SessionId)) != 0 {
		t.Fatalf("focus chat on %q, items %v", note, opened.Items)
	}
	as.a.say(focus, "what is left to send?")
	if as.sentTo(as.a.get(focus).Chat.SessionId, `<nushi-todo note="`+note+`"/>`) != 1 {
		t.Fatal("the first message went without its item's tag")
	}
	if st := as.a.get(as.chat).Status; st.GetSideChat() != focus || st.GetSideTodo() != note {
		t.Errorf("main status %v", st)
	}
	testcheck.NoErr(t, as.d.chats.Roll(ctx, as.chat))
	as.a.say(focus, "after the roll")
	as.a.say(as.chat, "the main chat after the roll") // the fake reopens a session with messages only
	as.a = as.d.reopen(t)
	// The kept focus chat, beside the main chat as the daemon starts again:
	// what it writes back flows to the main chat without being opened anew.
	until(t, "the kept focus chat", func() bool { return as.a.get(as.chat).Status.GetSideTodo() == note })
	told := func() bool {
		for _, it := range as.a.get(as.chat).Items {
			if it.GetStatus() == "todo_result" && strings.Contains(it.GetText(), "Result: sent the numbers") {
				return true
			}
		}
		return false
	}
	// The flow-back's memory starts as the assistant's worker takes the
	// status that shows the focus chat, a moment after the chat shows it:
	// a Result written before then is where it starts, not news. So each
	// round writes a newer one (newest first), until one is told.
	for i := 1; !told(); i++ {
		if i > 10 {
			t.Fatal("no notice of a result written after the restart")
		}
		as.write(note, strings.Replace(as.read(note), "## Results\n", fmt.Sprintf("## Results\nResult 2026-12-14: sent the numbers, round %d\n", i), 1))
		as.a.say(focus, "after the restart")
		for end := time.Now().Add(2 * time.Second); !told() && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
	}
	// Open from the notice or the row brings the kept one back, not a new one.
	back := must(as.a.c.OpenTodoFocus(ctx, connect.NewRequest(&nushiv1.OpenTodoFocusRequest{Note: note})))
	if back.GetChatId() != focus || back.GetPicked() {
		t.Fatalf("after the restart, opened %v", back)
	}
}

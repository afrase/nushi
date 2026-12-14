package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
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

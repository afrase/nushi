package assistant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sampleTodo is a TODO.md with open and done items, a note line and an
// item whose brackets are its own words.
const sampleTodo = `# To do
Things for the bakery.
- [ ] Send Dana the flour numbers (due 2026-12-16; from: chat 2026-12-14)
- [ ] Renew the oven service plan (due 2026-12-31; from: assistant)
- [ ] Book the tasting room (from: chat 2026-12-10)
- [ ] Call the mill (maybe Thursday)
  - [ ] Ask about rye (due 2026-12-18)

## Done
- [x] Send Dana the flour numbers (done 2026-12-15; note: todo/2026-12-15-send-dana-the-flour-numbers.md)
- [X] Fix the sign (done 2026-12-08)
- [x] Plain done
`

// Items read with their details split off at the last " (" only when a
// detail's word follows it; lines that are not items are passed over.
func TestTodoItems(t *testing.T) {
	items := todoItems([]byte(sampleTodo))
	want := []todoItem{
		{Text: "Send Dana the flour numbers", Due: "2026-12-16", From: "chat 2026-12-14"},
		{Text: "Renew the oven service plan", Due: "2026-12-31", From: "assistant"},
		{Text: "Book the tasting room", From: "chat 2026-12-10"},
		{Text: "Call the mill (maybe Thursday)"},
		{Text: "Ask about rye", Due: "2026-12-18"},
		{Text: "Send Dana the flour numbers", Done: true, DoneOn: "2026-12-15", Note: "todo/2026-12-15-send-dana-the-flour-numbers.md"},
		{Text: "Fix the sign", Done: true, DoneOn: "2026-12-08"},
		{Text: "Plain done", Done: true},
	}
	if len(items) != len(want) {
		t.Fatalf("%d items: %+v", len(items), items)
	}
	for i, w := range want {
		got := items[i]
		got.Line = ""
		if got != w {
			t.Errorf("item %d: %+v, want %+v", i, got, w)
		}
	}
	for _, c := range []struct{ line, text string }{
		{"- [ ] Read (draft) notes", "Read (draft) notes"},
		{"- [ ] Due diligence (duet)", "Due diligence (duet)"},
		{"- [ ] Half open (due 2026-12-16", "Half open (due 2026-12-16"},
		{"- [ ] Two (see a) and (due 2026-12-20)", "Two (see a) and"},
	} {
		if got := todoItems([]byte(c.line)); len(got) != 1 || got[0].Text != c.text {
			t.Errorf("%q: %+v", c.line, got)
		}
	}
}

// AGENTS.md's open items are the open lines as written.
func TestOpenItems(t *testing.T) {
	want := "- [ ] Send Dana the flour numbers (due 2026-12-16; from: chat 2026-12-14)\n" +
		"- [ ] Renew the oven service plan (due 2026-12-31; from: assistant)\n" +
		"- [ ] Book the tasting room (from: chat 2026-12-10)\n" +
		"- [ ] Call the mill (maybe Thursday)\n" +
		"- [ ] Ask about rye (due 2026-12-18)\n"
	if got := string(openItems([]byte(sampleTodo))); got != want {
		t.Errorf("got\n%s", got)
	}
	if openItems([]byte("# To do\n\n## Done\n- [x] All of it\n")) != nil {
		t.Error("open items from a list with none")
	}
	r := newRig(t)
	r.on(t, "")
	if err := os.WriteFile(filepath.Join(r.dir, homeDir, todoFile), []byte(sampleTodo), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := r.s.parts(monday)
	if err != nil || string(p.Open) != want {
		t.Errorf("parts' open items %q, %v", p.Open, err)
	}
	if blockOf(t, string(Build(p)), openHeading) != strings.TrimSpace(want) {
		t.Error("AGENTS.md lacks them")
	}
}

package assistant

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// todoCorpus are hand-written lists: headings of its own, prose, blank
// lines, a comment, Windows line endings, no final newline, Japanese.
var todoCorpus = []string{
	"# To do\n- [ ] Send Rosa the sourdough order numbers (due 2026-12-16; from: chat 2026-12-14)\n" +
		"Some prose about the bakery.\n\n### Garden\n- [ ] Order seed trays for spring (from: assistant 2026-12-10; snooze: 2026-12-21)\n" +
		"<!-- a comment -->\n\n## Someday\n- [ ] Repaint the shop sign (from: me 2026-11-20)\n\n## Done\n- [x] Book the flour delivery (done 2026-12-14)\n",
	"# To do\r\n- [ ] Get the oven repair quote (waiting: Theo)\r\n- [ ] Call Ivy\r\n\r\n## Someday\r\n- [ ] Plant a hedge\r\n\r\n## Done\r\n- [X] Sweep the yard (done 2026-12-01)",
	"# To do\n- [ ] 種を注文する (due 2026-12-20)\n  - [ ] Weigh the flour (step: call Theo [the oven guy])\n\n## Someday\n- [ ] Learn to graft\n\n## Done\n", //nolint:gosmopolitan // Japanese text, on purpose
}

// todoOpValue is a value each op takes on the corpus's day.
var todoOpValue = map[string]string{"edit": "Something else", "due": "2026-12-30", "waiting": "Ivy"}

// without is data's lines with the first line equal to drop left out
// (its ending too).
func without(data, drop string) string {
	d := parseTodo([]byte(data))
	for i, l := range d.lines {
		if l.text == drop {
			d.remove(i)
			break
		}
	}
	return string(d.bytes())
}

// Each op changes only its item's line: the rest of the file is the
// same byte for byte, line endings and a missing final newline too; and
// its Undo puts every byte back.
func TestTodoOpsChangeOneLine(t *testing.T) {
	const day = "2026-12-15"
	for ci, data := range todoCorpus {
		for name, op := range todoOps {
			for _, it := range parseTodo([]byte(data)).items {
				d := parseTodo([]byte(data))
				edits, refused := op(d, it, todoOpValue[name], day)
				if refused != "" {
					continue
				}
				if len(edits) != 1 {
					t.Fatalf("%s: %d edits", name, len(edits))
				}
				out := string(d.bytes())
				e := edits[0]
				edits = append(d.headEdits, edits...)
				left := data
				if e.hasBefore {
					left = without(data, e.before)
				}
				right := out
				if e.hasAfter {
					right = without(out, e.after)
				}
				if left != right {
					t.Errorf("corpus %d, %s of %q changed other lines:\n%q\n%q", ci, name, it.Line, data, out)
				}
				back := parseTodo([]byte(out))
				if !back.undoEdits(edits) || string(back.bytes()) != data {
					t.Errorf("corpus %d, %s of %q: undo gave %q", ci, name, it.Line, back.bytes())
				}
			}
		}
	}
}

// Ops on one line: a tick keeps every key, adds done and moves the line
// under "## Done"; untick takes done off and moves it to the end of the
// To do part; Someday and back; a missing heading is added.
func TestTodoOps(t *testing.T) {
	const day = "2026-12-15"
	run := func(data, name, value string, at int) (string, string) {
		d := parseTodo([]byte(data))
		it, _ := d.itemAt(at)
		edits, refused := todoOps[name](d, it, value, day)
		out := string(d.bytes())
		back := parseTodo(d.bytes())
		if !back.undoEdits(append(d.headEdits, edits...)) || string(back.bytes()) != data {
			t.Errorf("%s of %q undone as %q", name, data, back.bytes())
		}
		return out, refused
	}
	list := "# To do\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n- [ ] B\n\n## Done\n- [x] C (done 2026-12-14)\n"
	for _, c := range []struct {
		name, value string
		at          int
		want        string
	}{
		{"tick", "", 1, "# To do\n- [ ] B\n\n## Done\n- [x] A (due 2026-12-16; done 2026-12-15; today: 2026-12-15; step: ring; colour: red)\n- [x] C (done 2026-12-14)\n"},
		{"untick", "", 5, "# To do\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n- [ ] B\n- [ ] C\n\n## Done\n"},
		{"someday", "", 1, "# To do\n- [ ] B\n\n## Someday\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n\n## Done\n- [x] C (done 2026-12-14)\n"},
		{"edit", "Ask (maybe) Theo", 2, "# To do\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n- [ ] Ask (maybe) Theo\n\n## Done\n- [x] C (done 2026-12-14)\n"},
		{"edit", "Ask Theo (due 2026-12-20)", 2, "# To do\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n- [ ] Ask Theo [due 2026-12-20]\n\n## Done\n- [x] C (done 2026-12-14)\n"},
		{"edit", "Ask Theo (due soon)", 2, "# To do\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n- [ ] Ask Theo (due soon)\n\n## Done\n- [x] C (done 2026-12-14)\n"},
		{"edit", "Ring the mill", 1, "# To do\n- [ ] Ring the mill (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n- [ ] B\n\n## Done\n- [x] C (done 2026-12-14)\n"},
		{"due", "", 1, "# To do\n- [ ] A (today: 2026-12-15; step: ring; colour: red)\n- [ ] B\n\n## Done\n- [x] C (done 2026-12-14)\n"},
		{"waiting", "Theo (the oven guy)", 2, "# To do\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n- [ ] B (waiting: Theo [the oven guy])\n\n## Done\n- [x] C (done 2026-12-14)\n"},
		{"remove", "", 2, "# To do\n- [ ] A (due 2026-12-16; today: 2026-12-15; step: ring; colour: red)\n\n## Done\n- [x] C (done 2026-12-14)\n"},
	} {
		if got, refused := run(list, c.name, c.value, c.at); got != c.want || refused != "" {
			t.Errorf("%s %q: %q\n%q", c.name, c.value, refused, got)
		}
	}
	for _, c := range []struct {
		name, value string
		at          int
		refused     string
	}{
		{"tick", "", 5, isDone}, {"untick", "", 1, isOpen}, {"due", "soon", 1, notADay},
		{"unsomeday", "", 1, notInSomeday}, {"edit", " ", 1, errTodoEmpty.Error()}, {"edit", strings.Repeat("a", 501), 1, errTodoLong.Error()},
	} {
		if got, refused := run(list, c.name, c.value, c.at); refused != c.refused || got != list {
			t.Errorf("%s %q: %q, wrote %v", c.name, c.value, refused, got != list)
		}
	}
	// A list with no headings gets them as needed.
	if got, _ := run("- [ ] A\n", "tick", "", 0); got != "## Done\n- [x] A (done 2026-12-15)\n" {
		t.Errorf("tick with no Done: %q", got)
	}
	if got, _ := run("- [ ] A\n- [ ] B\n\n## Done\n", "someday", "", 0); got != "- [ ] B\n\n## Someday\n- [ ] A\n\n## Done\n" {
		t.Errorf("someday before Done: %q", got)
	}
	if got, _ := run("Prose\n## Someday\n- [ ] A", "unsomeday", "", 2); got != "# To do\nProse\n- [ ] A\n## Someday" {
		t.Errorf("back to a list with no To do heading: %q", got)
	}
}

// todoPath is the rig's TODO.md.
func (r *rig) todoPath() string { return filepath.Join(r.dir, homeDir, todoFile) }

// writeList writes the rig's TODO.md as the agent would.
func (r *rig) writeList(t *testing.T, data string) {
	t.Helper()
	if err := os.WriteFile(r.todoPath(), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// readList is the rig's TODO.md.
func (r *rig) readList(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(r.todoPath())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// todoEvents counts the TodoChanged events published.
func (r *rig) todoEvents() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if e.TodoChanged {
			n++
		}
	}
	return n
}

// change sends a change of the item listed at line index of list.
func (r *rig) change(t *testing.T, list model.TodoList, index int, op, value string) model.TodoOutcome {
	t.Helper()
	c := model.TodoChange{Version: list.Version, Index: index, Op: op, Value: value}
	for _, e := range list.Entries {
		if e.Index == index {
			c.Line = e.Line
		}
	}
	out, err := r.s.ChangeTodo(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// list is the rig's list.
func (r *rig) list(t *testing.T) model.TodoList {
	t.Helper()
	l, err := r.s.TodoList()
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// A change finds its line where it moved; two equal lines as near are
// refused; a line changed meanwhile is found by its note; a line gone is
// refused with the list as it is now.
func TestTodoGuard(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Call Ivy\n- [ ] Rake (note: todo/rake.md)\n- [ ] Same\n- [ ] Other\n- [ ] Same\n")
	l := r.list(t)
	r.writeList(t, "# To do\n- [ ] New first\n- [ ] Call Ivy\n- [ ] Rake (due 2026-12-20; note: todo/rake.md)\n- [ ] Same\n- [ ] Other\n- [ ] Same\n")
	if out := r.change(t, l, 1, "waiting", "Theo"); out.Changed || !strings.Contains(r.readList(t), "- [ ] Call Ivy (waiting: Theo)\n") {
		t.Errorf("moved line: %+v\n%s", out, r.readList(t))
	}
	if out := r.change(t, l, 2, "tick", ""); out.Changed || !strings.Contains(r.readList(t), "- [x] Rake (due 2026-12-20; note: todo/rake.md; done 2026-12-14)") {
		t.Errorf("found by note: %+v\n%s", out, r.readList(t))
	}
	l = r.list(t)
	before := r.readList(t)
	// "Same" at lines 3 and 5 of the old listing: asked at 4, both as near.
	c := model.TodoChange{Version: "sha256:old", Index: 4, Line: "- [ ] Same", Op: "remove"}
	if out, err := r.s.ChangeTodo(t.Context(), c); err != nil || !out.Changed || r.readList(t) != before {
		t.Errorf("two as near: %+v %v", out, err)
	}
	c = model.TodoChange{Version: l.Version, Index: 1, Line: "- [ ] Gone", Op: "tick"}
	if out, err := r.s.ChangeTodo(t.Context(), c); err != nil || !out.Changed || out.List.Version != l.Version {
		t.Errorf("gone: %+v %v", out, err)
	}
}

// A hand-written line holding a byte that isn't UTF-8 comes back from
// the app mended, as the API sends it; it is still found, at its place
// and after a move.
func TestTodoGuardTakesAMendedLine(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Buy flour at the caf\xe9\n- [ ] Rake the caf\xe9 path\n")
	l := r.list(t)
	mended := func(i int) model.TodoChange {
		return model.TodoChange{Version: l.Version, Index: i, Line: strings.ToValidUTF8(l.Entries[i-1].Line, "\uFFFD")}
	}
	c := mended(1)
	c.Op = "tick"
	if out, err := r.s.ChangeTodo(t.Context(), c); err != nil || out.Changed || !strings.Contains(r.readList(t), "- [x] Buy flour at the caf\xe9 (done") {
		t.Fatalf("at its place: %+v %v\n%s", out, err, r.readList(t))
	}
	c = mended(2) // moved up a line by the tick
	c.Op, c.Value = "waiting", "Theo"
	if out, err := r.s.ChangeTodo(t.Context(), c); err != nil || out.Changed || !strings.Contains(r.readList(t), "- [ ] Rake the caf\xe9 path (waiting: Theo)") {
		t.Errorf("moved: %+v %v\n%s", out, err, r.readList(t))
	}
}

// Two ticks sent from one listing to one of two equal lines tick one:
// the second, finding the line moved, doesn't take its twin.
func TestTodoGuardKeepsTwinsApart(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Water the beans\n- [ ] Water the beans\n")
	l := r.list(t)
	if out := r.change(t, l, 1, "tick", ""); out.Changed {
		t.Fatalf("first: %+v", out)
	}
	if out := r.change(t, l, 1, "tick", ""); !out.Changed {
		t.Errorf("second: %+v", out)
	}
	if got := strings.Count(r.readList(t), "- [ ] Water the beans\n"); got != 1 {
		t.Errorf("open left %d:\n%s", got, r.readList(t))
	}
}

// A write the agent makes between Nushi's read and its write sends the
// change round again on the new read: neither edit is lost. One that
// keeps coming is refused as changed after three tries.
func TestTodoWriteRace(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Call Ivy\n")
	l := r.list(t)
	n := 0
	r.s.todo.hook = func() {
		if n++; n == 1 {
			r.writeList(t, "# To do\n- [ ] Call Ivy\n- [ ] Agent's item\n")
		}
	}
	if out := r.change(t, l, 1, "waiting", "Theo"); out.Changed || n != 2 {
		t.Fatalf("raced: %+v after %d reads", out, n)
	}
	if got := r.readList(t); got != "# To do\n- [ ] Call Ivy (waiting: Theo)\n- [ ] Agent's item\n" {
		t.Errorf("an edit was lost: %q", got)
	}
	r.s.todo.hook = func() {
		n++
		r.writeList(t, "# To do\n- [ ] Call Ivy (waiting: Theo)\n- [ ] Agent's item "+strings.Repeat("!", n)+"\n")
	}
	if out := r.change(t, r.list(t), 1, "waiting", "Rosa"); !out.Changed || strings.Contains(r.readList(t), "Rosa") {
		t.Errorf("an endless race: %+v", out)
	}
}

// Undo puts the exact bytes back for each op, once; a line changed since
// refuses it.
func TestTodoUndo(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	const start = "# To do\r\n- [ ] A (due 2026-12-16; colour: red)\r\n- [ ] B\r\n\r\n## Done\r\n- [x] C (done 2026-12-14)"
	for _, c := range []struct {
		op    string
		index int
	}{{"tick", 1}, {"untick", 5}, {"edit", 1}, {"due", 2}, {"someday", 2}, {"waiting", 1}, {"remove", 1}} {
		r.writeList(t, start)
		out := r.change(t, r.list(t), c.index, c.op, todoOpValue[c.op])
		if out.Undo == "" || r.readList(t) == start {
			t.Fatalf("%s wrote nothing: %+v", c.op, out)
		}
		if u := r.change(t, out.List, 0, "undo", out.Undo); u.Changed || r.readList(t) != start {
			t.Errorf("%s undone: %+v %q", c.op, u, r.readList(t))
		}
		if u := r.change(t, out.List, 0, "undo", out.Undo); !u.Changed {
			t.Errorf("%s undone twice", c.op)
		}
	}
	r.writeList(t, start)
	out := r.change(t, r.list(t), 2, "waiting", "Theo")
	r.writeList(t, strings.Replace(r.readList(t), "(waiting: Theo)", "(waiting: Ivy)", 1))
	if u := r.change(t, out.List, 0, "undo", out.Undo); !u.Changed {
		t.Error("an undo of a line changed since")
	}
}

// The ops of an older app's picks, question and snooze are refused in
// words, nothing written.
func TestRemovedTodoOps(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	const list = "# To do\n- [ ] Call Ivy (today: 2026-12-14)\n"
	r.writeList(t, list)
	l := r.list(t)
	for _, op := range []string{"pick", "today", "not_today", "keep", "not_now", "snooze"} {
		c := model.TodoChange{Version: l.Version, Index: 1, Line: l.Entries[0].Line, Op: op, Value: "3"}
		if _, err := r.s.ChangeTodo(t.Context(), c); !errors.Is(err, errTodoUnknown) || r.readList(t) != list {
			t.Errorf("%s: %v, %q", op, err, r.readList(t))
		}
	}
}

// AddTodo appends at the end of the To do part, from: me today; the same
// text open already is a duplicate, nothing written; bad text is
// refused. Each write publishes TodoChanged once.
func TestAddTodo(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Call Ivy\n\n## Done\n- [x] Rake\n")
	out, err := r.s.AddTodo(t.Context(), "Rake  the\nbeds (soon)")
	if err != nil || out.Duplicate || out.Index != 2 || out.Undo == "" || r.todoEvents() != 1 {
		t.Fatalf("add: %+v %v, %d events", out, err, r.todoEvents())
	}
	if got := r.readList(t); got != "# To do\n- [ ] Call Ivy\n- [ ] Rake the beds (soon) (from: me 2026-12-14)\n\n## Done\n- [x] Rake\n" {
		t.Errorf("list %q", got)
	}
	out, err = r.s.AddTodo(t.Context(), "call  IVY")
	if err != nil || !out.Duplicate || out.Index != 1 || r.todoEvents() != 1 {
		t.Errorf("duplicate: %+v %v", out, err)
	}
	for _, text := range []string{" \n", strings.Repeat("b", 501)} {
		if _, err := r.s.AddTodo(t.Context(), text); err == nil {
			t.Errorf("%q added", text)
		}
	}
	r.change(t, r.list(t), 1, "tick", "")
	if r.todoEvents() != 2 {
		t.Errorf("%d events after a tick", r.todoEvents())
	}
}

// Off, the list answers that it is off; a held home answers its problem
// and writes nothing.
func TestTodoOffAndHeld(t *testing.T) {
	r := newRig(t)
	if _, err := r.s.TodoList(); err == nil {
		t.Error("listed while off")
	}
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Call Ivy\n")
	l := r.list(t)
	r.s.home.Store(&homeIn{path: r.s.homePath(), held: "moving"})
	out := r.change(t, l, 1, "tick", "")
	if out.List.Problem != "moving" || len(out.List.Entries) != 0 || r.readList(t) != "# To do\n- [ ] Call Ivy\n" {
		t.Errorf("held: %+v", out)
	}
}

// A write of Nushi's publishes TodoChanged at once, and its check after
// tells nothing more; a hand edit is told once, at the next check; no
// change tells nothing; the day turning at 04:00 tells once, and writes
// nothing.
func TestTodoChangedEvents(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.writeList(t, "# To do\n- [ ] Call Ivy (today: 2026-12-14)\n")
	r.s.Check(t.Context()) // the first look only keeps what it sees
	r.s.Check(t.Context())
	if n := r.todoEvents(); n != 0 {
		t.Fatalf("%d events with no change", n)
	}
	r.change(t, r.list(t), 1, "waiting", "Theo")
	r.s.Check(t.Context())
	if n := r.todoEvents(); n != 1 {
		t.Errorf("%d events after a write", n)
	}
	r.writeList(t, "# To do\n- [ ] Call Ivy (today: 2026-12-14; waiting: Theo)\n- [ ] Rake\n")
	r.s.Check(t.Context())
	r.s.Check(t.Context())
	if n := r.todoEvents(); n != 2 {
		t.Errorf("%d events after a hand edit", n)
	}
	r.clock.add(18*time.Hour + 59*time.Minute) // 03:59 the next morning: the same day
	r.s.Check(t.Context())
	r.clock.add(time.Minute)
	r.s.Check(t.Context())
	r.s.Check(t.Context())
	if n := r.todoEvents(); n != 3 {
		t.Errorf("%d events after 04:00", n)
	}
	if got := r.readList(t); got != "# To do\n- [ ] Call Ivy (today: 2026-12-14; waiting: Theo)\n- [ ] Rake\n" {
		t.Errorf("the new day wrote the list: %q", got)
	}
}

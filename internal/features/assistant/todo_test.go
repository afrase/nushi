package assistant

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sampleTodo is a TODO.md with open and done items, a note line and an
// item whose brackets are its own words.
const sampleTodo = `# To do
Things for the bakery.
- [ ] Send Rosa the flour numbers (due 2026-12-16; from: chat 2026-12-14)
- [ ] Renew the oven service plan (due 2026-12-31; from: assistant)
- [ ] Book the tasting room (from: chat 2026-12-10)
- [ ] Call the mill (maybe Thursday)
  - [ ] Ask about rye (due 2026-12-18)

## Done
- [x] Send Rosa the flour numbers (done 2026-12-15; note: todo/2026-12-15-send-rosa-the-flour.md)
- [X] Fix the sign (done 2026-12-08)
- [x] Plain done
`

// keysOf is a test's shorthand for an item's keys.
type keysOf = todoKeys

// Items read with their keys split off, their sections from the
// nearest heading; lines that are not items are passed over.
func TestTodoItems(t *testing.T) {
	items := todoItems([]byte(sampleTodo))
	want := []struct {
		text    string
		done    bool
		section string
		keys    todoKeys
	}{
		{"Send Rosa the flour numbers", false, secTodo, keysOf{Due: "2026-12-16", From: "chat 2026-12-14"}},
		{"Renew the oven service plan", false, secTodo, keysOf{Due: "2026-12-31", From: "assistant"}},
		{"Book the tasting room", false, secTodo, keysOf{From: "chat 2026-12-10"}},
		{"Call the mill (maybe Thursday)", false, secTodo, keysOf{}},
		{"Ask about rye", false, secTodo, keysOf{Due: "2026-12-18"}},
		{"Send Rosa the flour numbers", true, secDone, keysOf{Done: "2026-12-15", Note: "todo/2026-12-15-send-rosa-the-flour.md"}},
		{"Fix the sign", true, secDone, keysOf{Done: "2026-12-08"}},
		{"Plain done", true, secDone, keysOf{}},
	}
	if len(items) != len(want) {
		t.Fatalf("%d items: %+v", len(items), items)
	}
	for i, w := range want {
		got := items[i]
		if got.Text != w.text || got.Done != w.done || got.Section != w.section || !keysEqual(got.Keys, w.keys) {
			t.Errorf("item %d: %+v, want %+v", i, got, w)
		}
	}
	if items[0].Index != 2 || items[4].Index != 6 || items[4].Line != "  - [ ] Ask about rye (due 2026-12-18)" {
		t.Errorf("indexes and lines: %d %d %q", items[0].Index, items[4].Index, items[4].Line)
	}
}

// Every key reads, with a colon or without, in any order; a part that
// starts with no key, or a retired one, is kept as written; brackets and
// a text's own " (due" are read as they are meant.
func TestTodoKeys(t *testing.T) {
	for _, c := range []struct {
		line, text string
		keys       todoKeys
	}{
		{"- [ ] All of them (due 2026-12-16; from: me 2026-12-15; project: bakery-site; waiting: Theo; note: todo/a.md; done 2026-12-14)",
			"All of them", keysOf{Due: "2026-12-16", From: "me 2026-12-15", Project: "bakery-site", Waiting: "Theo", Note: "todo/a.md",
				Done: "2026-12-14"}},
		{"- [ ] Colons either way (due: 2026-12-16; waiting Theo)", "Colons either way", keysOf{Due: "2026-12-16", Waiting: "Theo"}},
		{"- [ ] Unknown kept (due 2026-12-16; colour: green; step: rake)", "Unknown kept",
			keysOf{Due: "2026-12-16", unknown: []string{"colour: green", "step: rake"}}},
		{"- [ ] Old keys (today: 2026-12-15; due 2026-12-20; snooze 2026-12-21; asked: 2026-12-11)", "Old keys",
			keysOf{Due: "2026-12-20", unknown: []string{"today: 2026-12-15", "snooze 2026-12-21", "asked: 2026-12-11"}}},
		{"- [ ] Old line (from: assistant)", "Old line", keysOf{From: "assistant"}},
		{"- [ ] Call Theo (waiting: Theo (the oven guy); note: todo/b.md)", "Call Theo",
			keysOf{Waiting: "Theo (the oven guy)", Note: "todo/b.md"}},
		{"- [ ] Rake (step: call Theo (the oven guy))", "Rake", keysOf{unknown: []string{"step: call Theo (the oven guy)"}}},
		{"- [ ] Coupons (from: chat \"Checkout (v2) coupons\" 2026-12-15)", "Coupons", keysOf{From: "chat \"Checkout (v2) coupons\" 2026-12-15"}},
		{"- [ ] Read (draft) notes", "Read (draft) notes", keysOf{}},
		{"- [ ] Due diligence (duet)", "Due diligence (duet)", keysOf{}},
		{"- [ ] Half open (due 2026-12-16", "Half open (due 2026-12-16", keysOf{}},
		{"- [ ] Two (see a) and (due 2026-12-20)", "Two (see a) and", keysOf{Due: "2026-12-20"}},
		{"- [ ] The (due date) talk (see notes)", "The (due date) talk (see notes)", keysOf{}},
		{"- [ ] Call the mill (today after work)", "Call the mill (today after work)", keysOf{}},
		{"- [ ] Fix the oven timer (note the stack trace)", "Fix the oven timer (note the stack trace)", keysOf{}},
		{"- [ ] Pick up rye (from Theo)", "Pick up rye (from Theo)", keysOf{}},
		{"- [ ] Rake (done 2026-12-08)", "Rake", keysOf{Done: "2026-12-08"}},
		{"- [ ] Sow beans (snooze 2026-12-21)", "Sow beans", keysOf{unknown: []string{"snooze 2026-12-21"}}},
		{"- [X] Big box (done 2026-12-08)", "Big box", keysOf{Done: "2026-12-08"}},
		{"- [ ] (due 2026-12-20)", "", keysOf{Due: "2026-12-20"}},
		{"- [ ] 庭の種を注文する (due 2026-12-20)", "庭の種を注文する", keysOf{Due: "2026-12-20"}}, //nolint:gosmopolitan // Japanese text, on purpose
	} {
		items := todoItems([]byte(c.line))
		if len(items) != 1 || items[0].Text != c.text || !keysEqual(items[0].Keys, c.keys) {
			t.Errorf("%q: %+v", c.line, items)
			continue
		}
		if got := items[0].line(); got != c.line {
			t.Errorf("%q written back as %q", c.line, got)
		}
	}
}

// Nushi writes keys in the table's order, unknown ones after, its
// values on one line with no bracket or ";" that could end or split
// the keys; a line it writes reads back the same.
func TestTodoKeysRender(t *testing.T) {
	k := keysOf{Note: "todo/a.md", Due: "2026-12-16", Waiting: "Theo (the oven guy); then rest\nnow", unknown: []string{"colour: green"}}
	want := " (due 2026-12-16; waiting: Theo [the oven guy], then rest now; note: todo/a.md; colour: green)"
	if got := k.render(); got != want {
		t.Errorf("render %q", got)
	}
	_, back, _ := splitKeys("Task" + want)
	if back.Waiting != "Theo [the oven guy], then rest now" || back.Note != "todo/a.md" || len(back.unknown) != 1 {
		t.Errorf("read back %+v", back)
	}
	if (keysOf{}).render() != "" {
		t.Error("no keys rendered something")
	}
	if got := cleanValue("a\u202eb\x00c\td"); got != "abc d" {
		t.Errorf("clean %q", got)
	}
}

// Items in a fenced block are no items, and its headings no sections;
// other headings keep the section; [X] is done.
func TestTodoSections(t *testing.T) {
	data := "- [ ] Before any heading\n" +
		"# To do\n" +
		"### Garden\n" +
		"- [ ] Rake the beds\n" +
		"```\n- [ ] In a fence\n## Done\n```\n" +
		"~~~~\n```\n- [ ] Still fenced\n~~~~\n" +
		"## Someday\n" +
		"- [ ] Repaint the sign\n" +
		"## Done\n" +
		"- [X] Book the flour delivery\n"
	d := parseTodo([]byte(data))
	var got []string
	for _, it := range d.items {
		got = append(got, it.Section+":"+it.Text)
	}
	want := "todo:Before any heading,todo:Rake the beds,someday:Repaint the sign,done:Book the flour delivery"
	if strings.Join(got, ",") != want {
		t.Errorf("items %q", got)
	}
	if d.heads[secTodo] != 1 || d.heads[secSomeday] != 12 || d.heads[secDone] != 14 {
		t.Errorf("heads %v", d.heads)
	}
	if !d.items[3].Done {
		t.Error("[X] is open")
	}
}

// A file reads back byte for byte: line endings, no final newline,
// blank lines and prose kept.
func TestTodoBytes(t *testing.T) {
	for _, data := range []string{
		"", "\n", "# To do", "# To do\r\n- [ ] a\r\n\r\n## Done\r\n", "# To do\n- [ ] a\r\nprose\n\n\n- [x] b",
		"<!-- kept -->\n# To do\n- [ ] 種 (due 2026-12-16)\n", //nolint:gosmopolitan // Japanese text, on purpose
	} {
		d := parseTodo([]byte(data))
		if got := string(d.bytes()); got != data {
			t.Errorf("%q read back as %q", data, got)
		}
	}
	if parseTodo([]byte("a\r\nb\n")).eol != "\r\n" || parseTodo([]byte("a")).eol != "\n" {
		t.Error("the file's line ending")
	}
}

// From values read their kind, title and date.
func TestParseFrom(t *testing.T) {
	for v, want := range map[string]fromKey{
		"me 2026-12-15":                      {kind: "me", date: "2026-12-15"},
		"chat 2026-12-14":                    {kind: "chat", date: "2026-12-14"},
		"assistant":                          {kind: "assistant"},
		"schedule Morning prep 2026-12-10":   {kind: "schedule", title: "Morning prep", date: "2026-12-10"},
		`chat "Checkout coupons" 2026-12-15`: {kind: "chat", title: "Checkout coupons", date: "2026-12-15"},
		"2026-12-01":                         {date: "2026-12-01"},
		"me 2026-1":                          {kind: "me"},
	} {
		if got := parseFrom(v); got != want {
			t.Errorf("%q: %+v", v, got)
		}
	}
}

// AGENTS.md's open items are one short line each, with due, project
// and waiting alone of their keys.
func TestOpenItems(t *testing.T) {
	want := "- Send Rosa the flour numbers (due 2026-12-16)\n" +
		"- Renew the oven service plan (due 2026-12-31)\n" +
		"- Book the tasting room\n" +
		"- Call the mill (maybe Thursday)\n" +
		"- Ask about rye (due 2026-12-18)\n"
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
	p := r.s.parts(monday)
	if string(p.Open) != want {
		t.Errorf("parts' open items %q", p.Open)
	}
	if blockOf(t, string(Build(p)), openHeading) != strings.TrimSpace(want) {
		t.Error("AGENTS.md lacks them")
	}
}

// Someday's items are left out of AGENTS.md; an old snooze: hides
// nothing. Every key but the three is dropped, retired and unknown ones
// too.
func TestOpenItemsLeaveOutSomeday(t *testing.T) {
	list := "# To do\n" +
		"- [ ] Fix the coupon rounding (from: chat 'Checkout coupons' 2026-12-15; project: bakery-site; note: todo/a.md; today: 2026-12-15)\n" +
		"- [ ] Get the oven repair quote (from: me 2026-12-15; waiting: Theo; asked: 2026-12-01; colour: red)\n" +
		"- [ ] Order seed trays (from: assistant 2026-12-10; snooze: 2026-12-21)\n" +
		"- [ ] Water the basil (snooze 2026-12-15; step: fill the can)\n" +
		"\n## Someday\n- [ ] Repaint the shop sign (from: me 2026-11-20)\n"
	want := "- Fix the coupon rounding (project: bakery-site)\n" +
		"- Get the oven repair quote (waiting: Theo)\n" +
		"- Order seed trays\n" +
		"- Water the basil\n"
	if got := string(openItems([]byte(list))); got != want {
		t.Errorf("got\n%s", got)
	}
}

// A long list is cut whole lines at openCap, saying the rest is in the
// list's file.
func TestOpenItemsCutAtTheirCap(t *testing.T) {
	var b strings.Builder
	b.WriteString("# To do\n")
	for i := range 200 {
		fmt.Fprintf(&b, "- [ ] Bake loaf %d for the market (due 2026-12-%02d; from: me 2026-12-01; note: todo/loaf-%d.md)\n", i, 16+i%10, i)
	}
	open := openItems([]byte(b.String()))
	if !strings.HasPrefix(string(open), "- Bake loaf 0 for the market (due 2026-12-16)\n") {
		t.Errorf("starts %q", open[:60])
	}
	block := blockOf(t, string(Build(Parts{Open: open, Today: monday})), openHeading)
	if len(block) > openCap || !strings.HasSuffix(block, "\n(cut here; the rest is in TODO.md)") {
		t.Errorf("%d bytes, ending %q", len(block), block[len(block)-60:])
	}
	for line := range strings.Lines(strings.TrimSuffix(block, "\n(cut here; the rest is in TODO.md)")) {
		if !strings.HasSuffix(strings.TrimSpace(line), ")") {
			t.Errorf("a line cut short: %q", line)
		}
	}
}

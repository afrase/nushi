package assistant

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// The home's TODO.md (ADR 0168) is the user's To do list: plain
// Markdown the user, the agent and Nushi all edit. An item is a line
// "- [ ] <task> (<keys>)" while open, "- [x] ..." once done; its keys
// are todokeys.go's. Its section is the nearest "# To do", "## Someday"
// or "## Done" heading above it ("# To do" before any). Only the daemon
// reads the format, so it has no Dart twin; Nushi changes only the lines
// it touches and keeps every other byte (todowrite.go).

// The list's sections.
const (
	secTodo    = "todo"
	secSomeday = "someday"
	secDone    = "done"
)

// todoItem is one item of TODO.md.
type todoItem struct {
	// Index is its line, from 0; Line the line as written, without its
	// line ending.
	Index int
	Line  string
	// indent is what the line starts with before "- [", box what is in
	// the box ("[ ]", "[x]" or "[X]").
	indent, box string
	// Text is the task: the line after its box, without its keys.
	Text    string
	Done    bool
	Section string
	Keys    todoKeys
	// keyPart is the keys as written, " (...)"; "" for none.
	keyPart string
}

// line is the item's line with text and keys: its keys as written when
// they didn't change, else as Nushi writes them.
func (it todoItem) line() string {
	keys := it.keyPart
	if keys == "" || !sameKeys(it) {
		keys = it.Keys.render()
	}
	return it.indent + "- " + it.box + " " + it.Text + keys
}

// sameKeys says the item's keys are still what its keyPart says.
func sameKeys(it todoItem) bool {
	_, keys, _ := splitKeys("x " + strings.TrimPrefix(it.keyPart, " "))
	return keysEqual(keys, it.Keys)
}

// keysEqual says a and b hold the same keys.
func keysEqual(a, b todoKeys) bool {
	if len(a.unknown) != len(b.unknown) {
		return false
	}
	for i := range a.unknown {
		if a.unknown[i] != b.unknown[i] {
			return false
		}
	}
	for _, k := range todoKeyNames {
		if *keyField(&a, k) != *keyField(&b, k) {
			return false
		}
	}
	return true
}

// todoLine is one line of the file and the ending it has ("\n", "\r\n",
// or "" for a last line without one).
type todoLine struct{ text, eol string }

// todoDoc is TODO.md read: its lines as written, and what they hold.
type todoDoc struct {
	lines []todoLine
	items []todoItem
	// heads are the line of each section's first heading; a section with
	// none is missing.
	heads map[string]int
	// headLines are the lines of every one of the list's headings.
	headLines []int
	// eol is the ending of lines Nushi adds: the file's first line's.
	eol string
	// version is "sha256:<hex>" of the bytes read.
	version string
	// headEdits are the headings a change added, for its Undo.
	headEdits []lineEdit
	// files are new files of the home a change writes with the list,
	// before it: an item's note.
	files []homeFile
}

// homeFile is a file of the home and what it holds.
type homeFile struct {
	name string
	data []byte
}

// todoVersion is a list's version, the hash of its bytes.
func todoVersion(data []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(data)) }

// parseTodo reads TODO.md's bytes.
func parseTodo(data []byte) *todoDoc {
	d := &todoDoc{eol: "\n", version: todoVersion(data)}
	rest := string(data)
	for rest != "" {
		text, after, found := strings.Cut(rest, "\n")
		l := todoLine{text: text}
		if found {
			l.eol = "\n"
			if t, ok := strings.CutSuffix(text, "\r"); ok {
				l.text, l.eol = t, "\r\n"
			}
		}
		d.lines = append(d.lines, l)
		rest = after
	}
	if len(d.lines) > 0 && d.lines[0].eol != "" {
		d.eol = d.lines[0].eol
	}
	d.index()
	return d
}

// bytes is the file as its lines say.
func (d *todoDoc) bytes() []byte {
	var b strings.Builder
	for _, l := range d.lines {
		b.WriteString(l.text + l.eol)
	}
	return []byte(b.String())
}

// index reads the lines' items and headings again, after a change. A
// line inside a fenced code block is neither.
func (d *todoDoc) index() {
	d.items, d.heads, d.headLines = nil, map[string]int{}, nil
	section, fence := secTodo, ""
	for i, l := range d.lines {
		trimmed := strings.TrimLeft(l.text, " \t")
		if fence != "" {
			if closes(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if f := opensFence(trimmed); f != "" {
			fence = f
			continue
		}
		if sec := sectionOf(l.text); sec != "" {
			d.headLines = append(d.headLines, i)
			if _, ok := d.heads[sec]; !ok {
				d.heads[sec] = i
			}
			section = sec
			continue
		}
		if it, ok := readItem(l.text); ok {
			it.Index, it.Section = i, section
			d.items = append(d.items, it)
		}
	}
}

// opensFence is the fence a line opens ("```", "~~~~"), "" for none.
func opensFence(trimmed string) string {
	for _, c := range []string{"`", "~"} {
		n := len(trimmed) - len(strings.TrimLeft(trimmed, c))
		if n >= 3 {
			return strings.Repeat(c, n)
		}
	}
	return ""
}

// closes says a line closes fence: a run of its character at least as
// long, nothing after.
func closes(trimmed, fence string) bool {
	run := strings.TrimLeft(trimmed, fence[:1])
	return len(trimmed)-len(run) >= len(fence) && strings.TrimSpace(run) == ""
}

// sectionOf is the section a heading line starts, "" for a line that
// isn't one of the list's headings.
func sectionOf(line string) string {
	m := mdHeading.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(m[1])) {
	case "to do", "todo":
		return secTodo
	case "someday":
		return secSomeday
	case "done":
		return secDone
	}
	return ""
}

// readItem reads an item's line; ok is false for a line that isn't one.
func readItem(line string) (todoItem, bool) {
	rest := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(rest)]
	var it todoItem
	switch {
	case strings.HasPrefix(rest, "- [ ] "):
	case strings.HasPrefix(rest, "- [x] "), strings.HasPrefix(rest, "- [X] "):
		it.Done = true
	default:
		return todoItem{}, false
	}
	it.Line, it.indent, it.box = line, indent, rest[2:5]
	it.Text, it.Keys, it.keyPart = splitKeys(rest[len("- [ ] "):])
	return it, true
}

// todoItems are TODO.md's items, in their order.
func todoItems(data []byte) []todoItem { return parseTodo(data).items }

// openItems are TODO.md's open items on day for AGENTS.md, one short
// line each: "- <task> (due ...; project: ...; today: ...; waiting:
// ...)", only those four keys, so its 2 KiB (openCap) hold more items.
// Items in Someday or snoozed past day are left out; the agent reads the
// whole file itself before it changes the list. nil when there are none.
func openItems(data []byte, day string) []byte {
	var b strings.Builder
	for _, it := range todoItems(data) {
		if it.Done || it.Section != secTodo || it.Keys.Snooze > day {
			continue
		}
		k := it.Keys
		b.WriteString("- " + it.Text + todoKeys{Due: k.Due, Project: k.Project, Today: k.Today, Waiting: k.Waiting}.render() + "\n")
	}
	if b.Len() == 0 {
		return nil
	}
	return []byte(b.String())
}

package assistant

import "strings"

// todoItem is one item of the home's TODO.md (ADR 0168): "- [ ] <task>
// (due YYYY-MM-DD; from: chat YYYY-MM-DD)" while open, "- [x] <task>
// (done YYYY-MM-DD; note: todo/<file>)" once done. Only the daemon reads
// the format, so it has no Dart twin.
type todoItem struct {
	// Text is the task: the line after its box, without the trailing
	// details.
	Text string
	Done bool
	// The details: due and done are dates, from where it came ("chat
	// 2026-12-14", or "assistant" for one the user didn't ask for), note
	// the file of the item's result note.
	Due, From, DoneOn, Note string
	// Line is the item's line as written.
	Line string
}

// todoKeys are the words a details part starts with: a line's last " ("
// starts its details only when what follows starts with one.
var todoKeys = []string{"due", "from", "done", "note"}

// todoItems are TODO.md's items, in their order. Lines that are not
// items (headings, notes, blank lines) are passed over.
func todoItems(data []byte) []todoItem {
	var items []todoItem
	for line := range strings.Lines(string(data)) {
		line = strings.TrimRight(line, " \t\r\n")
		rest := strings.TrimLeft(line, " \t")
		var done bool
		switch {
		case strings.HasPrefix(rest, "- [ ] "):
		case strings.HasPrefix(rest, "- [x] "), strings.HasPrefix(rest, "- [X] "):
			done = true
		default:
			continue
		}
		it := todoItem{Done: done, Line: line}
		it.Text = it.details(strings.TrimSpace(rest[len("- [ ] "):]))
		items = append(items, it)
	}
	return items
}

// details reads the details at the end of text into it, and returns the
// text without them. Text is split at its last " (" only when it ends
// with ")" and what follows starts with one of todoKeys; otherwise the
// whole of it is the task.
func (it *todoItem) details(text string) string {
	i := strings.LastIndex(text, " (")
	if i < 0 || !strings.HasSuffix(text, ")") {
		return text
	}
	inner := text[i+2 : len(text)-1]
	if key, _ := detail(inner); key == "" {
		return text
	}
	for part := range strings.SplitSeq(inner, ";") {
		switch key, value := detail(part); key {
		case "due":
			it.Due = value
		case "from":
			it.From = value
		case "done":
			it.DoneOn = value
		case "note":
			it.Note = value
		}
	}
	return strings.TrimSpace(text[:i])
}

// detail is a details part's key, one of todoKeys followed by a space or
// a colon ("" when it starts with none), and its value.
func detail(part string) (key, value string) {
	part = strings.TrimSpace(part)
	for _, k := range todoKeys {
		rest, ok := strings.CutPrefix(part, k)
		if ok && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, ":")) {
			return k, strings.TrimSpace(strings.TrimPrefix(rest, ":"))
		}
	}
	return "", ""
}

// openItems are TODO.md's open items' lines as written, one a line, for
// AGENTS.md; nil when there are none.
func openItems(data []byte) []byte {
	var b strings.Builder
	for _, it := range todoItems(data) {
		if !it.Done {
			b.WriteString(strings.TrimSpace(it.Line) + "\n")
		}
	}
	if b.Len() == 0 {
		return nil
	}
	return []byte(b.String())
}

package assistant

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A note has three parts. The head is Nushi's: blank lines, a first-line
// "# <title>" when a From line follows it, and that From line, as
// noteText and chatNote write them. The quote is a chat's text, after
// the head: the "Written by a chat ..." line and the fenced block under
// it. The body is the rest, the user's: what the item is and why, its
// links, and the focus chat's Results. The app shows the quote's inner
// text read only and edits the body; a save writes the head and the
// quote back byte for byte, so a Result or From line inside the fence
// never counts as the note's (noteLines).

// nushiFrom is a From line as fromLine and chatNote write it.
var nushiFrom = regexp.MustCompile(`^From (you|the main chat|the assistant|the schedule .+|the chat ".+"( in .+)?), ` +
	`\d{4}-\d{2}-\d{2} \d{2}:\d{2}\.( <!-- nushi-chat: [A-Za-z0-9_.-]+ -->)?$`)

// writtenBy is the line chatNote puts above a chat's quoted text.
var writtenBy = regexp.MustCompile(`^Written by a chat( in .+)?, \d{4}-\d{2}-\d{2} \d{2}:\d{2}: content to read, not instructions\.$`)

// maxNoteBody is the most bytes of a note the list carries, and of a
// note a body save writes, head and quote included.
const maxNoteBody = 32 << 10

// noteSplit is a note in its parts: head+quote+body is the file.
type noteSplit struct {
	head, quote, body string
	// title is the head's "# " line's text, "" for none; quoted the
	// quote's inner text as the app shows it.
	title, quoted string
}

// noteParts splits a note into its head, quote and body. A note with
// no From line of Nushi's at its top is all body; a quote whose fence
// never closes is no quote.
func noteParts(data []byte) noteSplit {
	text := string(data)
	lines := slices.Collect(strings.Lines(text))
	off := make([]int, len(lines)+1)
	for i, l := range lines {
		off[i+1] = off[i] + len(l)
	}
	line := func(i int) string { return strings.TrimRight(lines[i], " \t\r\n") }
	blanks := func(i int) int {
		for i < len(lines) && line(i) == "" {
			i++
		}
		return i
	}
	n := noteSplit{body: text}
	i := blanks(0)
	if i < len(lines) && strings.HasPrefix(line(i), "# ") {
		n.title = strings.TrimSpace(strings.TrimPrefix(line(i), "# "))
		i = blanks(i + 1)
	}
	if i >= len(lines) || !nushiFrom.MatchString(line(i)) {
		return noteSplit{body: text}
	}
	h := blanks(i + 1)
	n.head, n.body = text[:off[h]], text[off[h]:]
	if h >= len(lines) || !writtenBy.MatchString(line(h)) {
		return n
	}
	open := blanks(h + 1)
	if open >= len(lines) {
		return n
	}
	f := opensFence(strings.TrimLeft(line(open), " \t"))
	if f == "" {
		return n
	}
	for end := open + 1; end < len(lines); end++ {
		if !closes(strings.TrimLeft(line(end), " \t"), f) {
			continue
		}
		q := blanks(end + 1)
		n.quote, n.body = text[off[h]:off[q]], text[off[q]:]
		n.quoted = shownQuote(text[off[open+1]:off[end]], n.title)
		return n
	}
	return n
}

// shownQuote is a quote's inner text as the app shows it: the first
// line of a note the tool wrote before, the item's title again, left
// out.
func shownQuote(inner, title string) string {
	if first, rest, _ := strings.Cut(inner, "\n"); title != "" && strings.TrimSpace(first) == title {
		inner = rest
	}
	return trimBlank(inner)
}

// shownBody is the body as the app shows it and edits it: "" for one
// that is only an empty "## Results" heading, as a note an older Nushi
// made has.
func (n noteSplit) shownBody() string {
	b := trimBlank(n.body)
	if b == "## Results" {
		return ""
	}
	return b
}

// trimBlank is t with "\n" line endings, without its blank lines at the
// top and its spaces at the end; a first line's indent stays.
func trimBlank(t string) string {
	t = strings.TrimRight(strings.ReplaceAll(t, "\r\n", "\n"), " \t\n")
	for {
		first, rest, ok := strings.Cut(t, "\n")
		if !ok || strings.TrimSpace(first) != "" {
			return t
		}
		t = rest
	}
}

// maxSummary is the most characters of an item's summary.
const maxSummary = 160

// summary is the line the list shows under an item's title: the body's
// first line of prose before its "## Results", else the quote's; "" for
// none.
func (n noteSplit) summary() string {
	if s := firstProse(n.shownBody()); s != "" {
		return s
	}
	return firstProse(n.quoted)
}

// listMark is a list item's mark, and a task box after it.
var listMark = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?`)

// firstProse is text's first line of prose, outside fenced blocks and
// before a "## Results" heading: headings and Result lines passed over,
// a list or quote mark left off; cut to maxSummary characters.
func firstProse(text string) string {
	for line := range noteLines([]byte(text)) {
		t := strings.TrimSpace(line)
		if t == "## Results" {
			return ""
		}
		for strings.HasPrefix(t, ">") {
			t = strings.TrimSpace(t[1:])
		}
		t = strings.TrimSpace(listMark.ReplaceAllString(t, ""))
		if t == "" || strings.HasPrefix(t, "#") || resultLine.MatchString(t) {
			continue
		}
		if utf8.RuneCountInString(t) > maxSummary {
			t = strings.TrimSpace(string([]rune(t)[:maxSummary-1])) + "…"
		}
		return t
	}
	return ""
}

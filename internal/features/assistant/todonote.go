package assistant

import (
	"os"
	"regexp"
	"strings"

	"github.com/afrase/nushi/internal/regularfile"
)

// An item's note is a Markdown file in the home's todo/ folder, named on
// its line ("note: todo/2026-12-15-send-rosa-sourdough-order.md"): the
// item, where it came from on a line Nushi writes, and the results its
// focus chat wrote, "Result YYYY-MM-DD: <text>" lines, newest first.

// todoNotesDir is the folder of the items' notes.
const todoNotesDir = "todo"

// validNote says name is a note's name Nushi reads: one file in todo/
// ending .md, no dot file.
func validNote(name string) bool {
	file, ok := strings.CutPrefix(name, todoNotesDir+"/")
	return ok && file != "" && !strings.ContainsAny(file, `/\`) && !strings.HasPrefix(file, ".") && strings.HasSuffix(file, ".md")
}

// readNote is the note file name, at most maxHomeFile of it; never
// through a link.
func readNote(root *os.Root, name string) ([]byte, error) {
	return regularfile.ReadIn(root, name, maxHomeFile)
}

// resultLine is a Result line: its date, an optional time, and its text.
var resultLine = regexp.MustCompile(`^Result (\d{4}-\d{2}-\d{2})(?: \d{2}:\d{2})?: (.+)$`)

// newestResult is a note's newest Result line's date and text: the first
// such line outside fenced blocks, anywhere in the file, so one an agent
// wrote at the top still counts; "" for none. A Result inside a fence
// is quoted text, never the item's.
func newestResult(data []byte) (on, text string) {
	for line := range noteLines(data) {
		if m := resultLine.FindStringSubmatch(line); len(m) == 3 && isDate(m[1]) {
			return m[1], strings.TrimSpace(m[2])
		}
	}
	return "", ""
}

// chatMark is the mark Nushi puts on a note's From line for the chat an
// item came from.
var chatMark = regexp.MustCompile(`<!-- nushi-chat: ([A-Za-z0-9_.-]+) -->`)

// noteChat is the chat a note's From line names, "" for none: only a
// line Nushi writes ("From ..."), outside fenced blocks, counts.
func noteChat(data []byte) string {
	for line := range noteLines(data) {
		if !strings.HasPrefix(line, "From ") {
			continue
		}
		if m := chatMark.FindStringSubmatch(line); len(m) == 2 {
			return m[1]
		}
		return ""
	}
	return ""
}

// noteLines yields a note's lines outside fenced blocks, their endings
// and trailing spaces trimmed.
func noteLines(data []byte) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		fence := ""
		for line := range strings.Lines(string(data)) {
			line = strings.TrimRight(line, " \t\r\n")
			trimmed := strings.TrimLeft(line, " \t")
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
			if !yield(line) {
				return
			}
		}
	}
}

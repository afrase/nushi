package assistant

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/regularfile"
)

// An item's note is a Markdown file in the home's todo/ folder, named on
// its line ("note: todo/2026-12-15-send-rosa-sourdough-order.md"): the
// item's title and where it came from on lines Nushi writes, a chat's
// text quoted when a chat added it, then the item's body, the user's
// Markdown, under which its focus chat writes "Result YYYY-MM-DD:
// <text>" lines, newest first, under "## Results" (todoparts.go).

// todoNotesDir is the folder of the items' notes.
const todoNotesDir = "todo"

// noteOutside refuses to open or write an item's notes that its note:
// puts anywhere but a note file of todo/ (validNote), in words the app
// shows.
const noteOutside = "These notes aren't a .md file directly in todo/. Open them in Files."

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

// chatMark is the mark Nushi puts at the end of a note's From line for
// the chat an item came from; one earlier in the line is the title's.
var chatMark = regexp.MustCompile(`<!-- nushi-chat: ([A-Za-z0-9_.-]+) -->$`)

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

// maxSlugWords are the words of an item's text its note's name takes.
const maxSlugWords = 4

// noteSlug is a note's name from an item's text: its first four words of
// ASCII letters and digits, lower case, joined by "-"; "item" for none.
func noteSlug(text string) string {
	var words []string
	var word strings.Builder
	end := func() {
		if word.Len() > 0 && len(words) < maxSlugWords {
			words = append(words, word.String())
		}
		word.Reset()
	}
	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			word.WriteRune(r)
			continue
		}
		end()
	}
	end()
	if len(words) == 0 {
		return "item"
	}
	return strings.Join(words, "-")
}

// noteName is a new note's name for an item made on day: todo/<day>-
// <slug>.md, with "-2", "-3" and on when taken says the name is.
func noteName(text, day string, taken func(string) bool) string {
	base := todoNotesDir + "/" + day + "-" + noteSlug(text)
	name := base + ".md"
	for n := 2; taken(name); n++ {
		name = base + "-" + strconv.Itoa(n) + ".md"
	}
	return name
}

// fromLine is a note's From line for an item's from key, made at, as
// "From you, 2026-12-15 09:12." reads.
func fromLine(from string, at time.Time) string {
	f := parseFrom(from)
	who := "From the main chat"
	switch {
	case f.kind == "me":
		who = "From you"
	case f.kind == "assistant":
		who = "From the assistant"
	case f.kind == "schedule" && f.title != "":
		who = "From the schedule " + f.title
	case f.kind == "chat" && f.title != "":
		who = `From the chat "` + f.title + `"`
	}
	return who + ", " + at.Format("2006-01-02 15:04") + "."
}

// noteText is a new note's text for an item: its text as the title and
// its From line. The focus chat adds "## Results" with its first Result.
func noteText(it todoItem, at time.Time) string {
	return "# " + it.Text + "\n\n" + fromLine(it.Keys.From, at) + "\n"
}

// todoNote is the note of the item ref names, made when it has none: the
// note file is written and note: put on the item's line in one guarded
// write. A note: outside todo/ (one an agent wrote) is refused, never
// pointed elsewhere. A focus chat opens on it.
func (s *Service) todoNote(ref todoRef) (string, todoWrite, error) {
	note := ""
	w, err := s.writeTodo(func(d *todoDoc, day string) ([]lineEdit, string, bool) {
		it, ok := d.locate(ref, false)
		if !ok {
			it, ok = d.locate(ref, true)
		}
		if !ok {
			return nil, "", true
		}
		switch note = it.Keys.Note; {
		case validNote(note):
			return nil, "", false
		case note != "":
			return nil, noteOutside, false
		}
		edits, made, refused := s.newNote(d, it, day, "")
		note = made
		return edits, refused, false
	}, false)
	if err != nil || w.refused != "" || w.changed {
		return "", w, err
	}
	return note, w, nil
}

// newNote gives item it of d, read on day, a new note with body under
// its head: the file goes with the list's write, and note: onto its
// line. note is its name; refused says why it can't be made.
func (s *Service) newNote(d *todoDoc, it todoItem, day, body string) (edits []lineEdit, note, refused string) {
	root, err := s.openHome()
	if err != nil {
		return nil, "", err.Error()
	}
	defer root.Close() //nolint:errcheck // read-only
	note = noteName(it.Text, day, func(name string) bool {
		_, err := root.Lstat(name)
		return !errors.Is(err, fs.ErrNotExist)
	})
	d.files = append(d.files, homeFile{name: note, data: []byte(withBody(noteText(it, s.now().In(s.zone())), body))})
	return rewrite(d, it, func(it *todoItem) { it.Keys.Note = note }), note, ""
}

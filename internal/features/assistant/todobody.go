package assistant

import (
	"fmt"
	"strings"

	"github.com/afrase/nushi/internal/model"
)

// The To do page's body op saves an item's body, the user's Markdown,
// into its note: the note's head and quote are written back as they
// are, so a chat's quoted text stays quoted. A note made for it is
// written with note: on its line in one guarded write. A save names the
// note's version as listed, and one that changed since (the agent or a
// focus chat wrote it) is refused, so it replaces only text the user
// has seen. It is not kept for the list's Undo: the page keeps the text,
// and the home's history the note.

// A body save's refusals, in words the app shows.
const (
	bodyDreaming = "The consolidation is running. Save again when it ends."
	bodyChanged  = "These notes changed since you opened them."
)

// errBodyLong refuses a save whose note would pass maxNoteBody.
var errBodyLong = fmt.Errorf("Notes are at most %d KiB.", maxNoteBody>>10) //nolint:revive // shown as it is

// writeTodoBody saves body as the notes of the item ref names, its note
// read at version as listed ("" for an item listed with none). While
// the dream runs it is refused (dreamRuns).
func (s *Service) writeTodoBody(ref todoRef, version, body string) (todoWrite, error) {
	if len(body) > maxNoteBody {
		return todoWrite{refused: errBodyLong.Error()}, nil
	}
	body = trimBlank(strings.ToValidUTF8(body, ""))
	w, wrote, err := s.writeNoteBody(ref, version, body)
	if err != nil || w.refused != "" || w.changed {
		return w, err
	}
	if wrote {
		s.publish(model.Event{TodoChanged: true})
		return w, nil
	}
	if body == "" {
		return todoWrite{}, nil // no note, and nothing to keep in one
	}
	return s.writeTodo(func(d *todoDoc, day string) ([]lineEdit, string, bool) {
		if s.dreamRuns() {
			return nil, bodyDreaming, false // began since writeNoteBody looked
		}
		it, ok := d.locate(ref, false)
		switch {
		case !ok || it.Keys.Note != "":
			return nil, "", true // gone, or given a note meanwhile
		case it.Done:
			return nil, isDone, false
		}
		edits, _, refused := s.newNote(d, it, day, body)
		if refused == "" && len(d.files[len(d.files)-1].data) > maxNoteBody {
			refused = errBodyLong.Error()
		}
		return edits, refused, false
	}, false)
}

// dreamRuns tells whether the dream runs, for a write of Nushi's into
// the home (a list change, a body save, the Offers switch), called with
// homeMu held: the dream sets dreaming before it commits the home as
// "Before dream" under homeMu, so a write that finds it unset lands
// before that commit, and one that finds it set would land in the
// dream's commit, where an Undo of the dream would take it back.
func (s *Service) dreamRuns() bool {
	return s.undo.dreaming.Load() || s.current().DreamInProgress
}

// writeNoteBody saves body into the note of the item ref names when it
// has a note: name, under the flow-back's lock and the home's, its
// newest Result taken into the flow-back's memory so the user's typing
// is not told to the main chat as the focus chat's. wrote is false, with
// nothing done, when the item has no note: yet.
func (s *Service) writeNoteBody(ref todoRef, version, body string) (w todoWrite, wrote bool, err error) {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if s.dreamRuns() {
		return todoWrite{refused: bodyDreaming}, false, nil
	}
	data, err := s.readHome(todoFile)
	if err != nil {
		return todoWrite{}, false, err
	}
	it, ok := parseTodo(data).locate(ref, false)
	switch note := it.Keys.Note; {
	case !ok:
		return todoWrite{changed: true}, false, nil
	case it.Done:
		return todoWrite{refused: isDone}, false, nil
	case note == "":
		return todoWrite{}, false, nil
	case !validNote(note):
		return todoWrite{refused: noteOutside}, false, nil
	}
	old, err := s.readHome(it.Keys.Note)
	if err != nil {
		return todoWrite{}, false, err
	}
	now := ""
	if old != nil {
		now = todoVersion(old)
	}
	if now != version {
		return todoWrite{refused: bodyChanged}, false, nil
	}
	var out string
	switch {
	case old == nil && body == "":
		return todoWrite{}, false, nil // no note, and nothing to keep in one
	case old == nil:
		out = withBody(noteText(it, s.now().In(s.zone())), body)
	default:
		n := noteParts(old)
		out = withBody(n.head+n.quote, body)
	}
	if len(out) > maxNoteBody {
		return todoWrite{refused: errBodyLong.Error()}, false, nil // the list would show it as too long
	}
	if err := s.writeHomeLocked(it.Keys.Note, []byte(out)); err != nil {
		return todoWrite{}, false, fmt.Errorf("writing %s: %w", it.Keys.Note, err)
	}
	if seen, ok := s.focus.seen[it.Keys.Note]; ok {
		seen.resultOn, seen.result = newestResult([]byte(out))
		s.focus.seen[it.Keys.Note] = seen
	}
	return todoWrite{}, true, nil
}

// withBody is a note's head and quote with body under them, a blank
// line between; head and quote are kept byte for byte.
func withBody(top, body string) string {
	if body == "" {
		return top
	}
	switch {
	case top == "", strings.HasSuffix(top, "\n\n"), strings.HasSuffix(top, "\n\r\n"):
	case strings.HasSuffix(top, "\n"):
		top += "\n"
	default:
		top += "\n\n"
	}
	return top + body + "\n"
}

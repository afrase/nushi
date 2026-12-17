package assistant

import (
	"cmp"
	"log/slog"
	"path"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// Flow-back: what a focus chat did with its item reaches the main chat.
// The service keeps, per note, the item as it was when its focus chat
// opened, or the daemon found it open, or it last flowed back (in
// memory: a result written while no daemon ran is not told, the row's
// detail still shows it); the memory goes as its focus chat closes.
// After a daemon start the memory of a focus chat kept open starts when
// the worker takes the chat's first status (refocus): a result written
// between the start and then is taken as the start and never told
// either. That window is accepted: it is short, and the row's detail
// shows the result. At each of the focus chat's turn ends, and at each
// check while it is open, the item and its note are read again; a new
// Result line, a tick, a new waiting, or the item gone gives the main
// chat a notice (the app's alone), a line in today's chat/ file (for
// the dream and searches) and a hidden tag before its next prompt (for
// its agent).
// The focus chat's own talk never goes to chat/.
//
// The assistant's own chat and its dream write the list too: what they
// change is theirs, never told as the focus chat's. As one of their
// turns starts, what changed until then flows back; the checks tell
// nothing while it runs; as it ends, the item's line as it stands is
// taken in untold (sawOwnTurn), its note's results left to tell. So an
// edit by hand to that line while such a turn runs is taken in as the
// turn's. A focus chat whose turn still runs then keeps its item's
// memory as it was: what it does is told at its own turn's end, and
// what the other wrote on that line before is told with it, as the
// focus chat's.

// focusMemory is the items as the flow-back last saw them, by note,
// under mu, which one flow-back holds through so two never tell the same
// change.
type focusMemory struct {
	mu   sync.Mutex
	seen map[string]focusSeen
}

// focusSeen is an item and its note's newest result as last seen.
type focusSeen struct {
	text, waiting    string
	there, done      bool
	resultOn, result string
}

// seenOf is the item of note as it stands (found false: gone), with its
// note's newest result; its text from the note's title when it is gone.
func (s *Service) seenOf(note string, it todoItem, found bool) focusSeen {
	f := focusSeen{text: it.Text, waiting: it.Keys.Waiting, there: found, done: it.Done}
	root, err := s.openHome()
	if err != nil {
		return f
	}
	defer root.Close() //nolint:errcheck // read-only
	data, err := readNote(root, note)
	if err != nil {
		return f
	}
	f.resultOn, f.result = newestResult(data)
	if f.text == "" {
		f.text = cleanTitle(markdownTitle(string(data)))
	}
	return f
}

// watchFocus starts the flow-back's memory of note as a focus chat opens
// on it: afresh for a new or brought back one (fresh), so what changed
// while none was open on it is never told as its work; for the one open,
// only when it has none, so what changed since its last flow-back is
// still told.
func (s *Service) watchFocus(note string, it todoItem, found, fresh bool) {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	if _, ok := s.focus.seen[note]; ok && !fresh {
		return
	}
	if s.focus.seen == nil {
		s.focus.seen = map[string]focusSeen{}
	}
	s.focus.seen[note] = s.seenOf(note, it, found)
}

// refocus follows the chat's focus chat as its status moves it from note
// was to note now ("" for none), on the worker: was's memory goes with
// its chat, and now's starts when it has none, as after a daemon start
// that finds the focus chat kept open.
func (s *Service) refocus(was, now string) {
	if was != "" {
		s.focus.mu.Lock()
		delete(s.focus.seen, was)
		s.focus.mu.Unlock()
	}
	if now == "" {
		return
	}
	it, found, err := s.itemOfNote(now)
	if err != nil {
		slog.Warn("a focus chat's item wasn't read; its results won't flow back", "err", err)
		return
	}
	s.watchFocus(now, it, found, false)
}

// sawOwnWrite takes what Nushi's own write (a change on the page, an
// Undo) did to the items it touched into the flow-back's memory, so a
// tick on the page isn't told as the focus chat's. Only the lines that
// write changed are taken, and only the parts of them it changed: what
// the focus chat or an editor wrote meanwhile is still told.
func (s *Service) sawOwnWrite(edits []lineEdit) {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	for _, e := range edits {
		was, wasThere := editItem(e.before, e.hasBefore)
		now, nowThere := editItem(e.after, e.hasAfter)
		for note, seen := range s.focus.seen {
			b, a := wasThere && was.Keys.Note == note, nowThere && now.Keys.Note == note
			if b || a {
				s.focus.seen[note] = seen.took(was, b, now, a)
			}
		}
	}
}

// editItem is the item a line of an edit holds, when it has the line
// and it is one.
func editItem(line string, has bool) (todoItem, bool) {
	if !has {
		return todoItem{}, false
	}
	return readItem(line)
}

// took is f with what a write changed from was to now (each there or
// not) taken in; what it left alone stays as last seen.
func (f focusSeen) took(was todoItem, wasThere bool, now todoItem, nowThere bool) focusSeen {
	switch {
	case !nowThere:
		f.there = false
		return f
	case !wasThere:
		f.there, f.text, f.done, f.waiting = true, now.Text, now.Done, now.Keys.Waiting
		return f
	}
	if was.Text != now.Text {
		f.text = now.Text
	}
	if was.Done != now.Done {
		f.done = now.Done
	}
	if was.Keys.Waiting != now.Keys.Waiting {
		f.waiting = now.Keys.Waiting
	}
	return f
}

// flowBack tells the main chat what the focus chat on note did since it
// was last seen, if anything.
func (s *Service) flowBack(note string) {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	s.flowBackLocked(note)
}

// flowBackAll flows back every item the flow-back remembers, before a
// turn of the assistant's own chat or a dream starts writing the list.
func (s *Service) flowBackAll() {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	for note := range s.focus.seen {
		s.flowBackLocked(note)
	}
}

// sawOwnTurn takes what a turn of the assistant's own chat or a dream
// did to each remembered item's line into the flow-back's memory,
// untold: its text, tick and waiting as they stand, or it gone. Its
// note's results stay as last seen, so a Result line is still told.
// The item of busy, the note of a focus chat running a turn as the
// other's ended ("" for none), is left for that turn's own end to tell.
func (s *Service) sawOwnTurn(busy string) {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	for note, was := range s.focus.seen {
		if note == busy {
			continue
		}
		it, found, err := s.itemOfNote(note)
		if err != nil {
			continue
		}
		was.there, was.done, was.waiting = found, it.Done, it.Keys.Waiting
		if found {
			was.text = it.Text
		}
		s.focus.seen[note] = was
	}
}

// flowBackLocked is flowBack under focus.mu.
func (s *Service) flowBackLocked(note string) {
	was, ok := s.focus.seen[note]
	if !ok {
		return // not opened since the daemon started: nothing to tell from
	}
	it, found, err := s.itemOfNote(note)
	if err != nil {
		return
	}
	now := s.seenOf(note, it, found)
	s.focus.seen[note] = now
	status, text := flowWords(was, now)
	if text == "" {
		return
	}
	chat := s.current().Chat
	if err := s.chats.AddTodoNotice(chat, status, text, note); err != nil {
		slog.Warn("a focus chat's result wasn't shown in the main chat", "err", err)
	}
	at := s.now().In(s.zone())
	s.homeMu.Lock()
	err = s.appendHomeLocked(path.Join(chatDir, at.Format(time.DateOnly)+".md"), "## "+at.Format("15:04")+" To do\n"+text+"\n\n")
	s.homeMu.Unlock()
	if err != nil {
		slog.Warn("a focus chat's result wasn't written to chat/", "err", err)
	}
	if err := s.chats.NoteTodoResult(chat, note); err != nil {
		slog.Warn("the main chat's agent won't hear of a focus chat's result", "err", err)
	}
	slog.Info("focus chat flowed back", "status", status)
}

// flowWords is the notice for what changed from was to now: its status
// and text, the first line by case, then the new result; "" when
// nothing to tell changed.
func flowWords(was, now focusSeen) (status, text string) {
	result := now.result != "" && (now.result != was.result || now.resultOn != was.resultOn)
	switch {
	case !now.there && (was.there || result):
		name := cmp.Or(was.text, now.text)
		status, text = model.NoticeTodoResult, "Removed from the list: "+name
		if result {
			text = "Result for a removed item: " + name
		}
	case !now.there:
		return "", ""
	case now.done && !was.done:
		status, text = model.NoticeTodoDone, "Done in its focus chat: "+now.text
	case now.waiting != "" && now.waiting != was.waiting:
		status, text = model.NoticeTodoWaiting, "Waiting on "+now.waiting+": "+now.text
	case result:
		status, text = model.NoticeTodoResult, "Result for "+now.text
	default:
		return "", ""
	}
	if result {
		text += "\nResult: " + now.result
	}
	return status, text
}

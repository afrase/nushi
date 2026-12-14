package assistant

import (
	"log/slog"
	"path"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// Flow-back: what a focus chat did with its item reaches the main chat.
// The service keeps, per note, the item as it was when its focus chat
// opened or last flowed back (in memory: a result written while no
// daemon ran is not told, the row's detail still shows it). At each of
// the focus chat's turn ends, and at each check while it is open, the
// item and its note are read again; a new Result line, a tick, a new
// waiting or step, or the item gone gives the main chat a notice (the
// app's alone), a line in today's chat/ file (for the dream and
// searches) and a hidden tag before its next prompt (for its agent).
// The focus chat's own talk never goes to chat/.

// focusMemory is the items as the flow-back last saw them, by note,
// under mu, which one flow-back holds through so two never tell the same
// change.
type focusMemory struct {
	mu   sync.Mutex
	seen map[string]focusSeen
}

// focusSeen is an item and its note's newest result as last seen.
type focusSeen struct {
	text, waiting, step string
	there, done         bool
	resultOn, result    string
}

// seenOf is the item of note as it stands (found false: gone), with its
// note's newest result; its text from the note's title when it is gone.
func (s *Service) seenOf(note string, it todoItem, found bool) focusSeen {
	f := focusSeen{text: it.Text, waiting: it.Keys.Waiting, step: it.Keys.Step, there: found, done: it.Done}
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
// on it, unless it has one: what changed since its last flow-back is
// still told.
func (s *Service) watchFocus(note string, it todoItem, found bool) {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	if _, ok := s.focus.seen[note]; ok {
		return
	}
	if s.focus.seen == nil {
		s.focus.seen = map[string]focusSeen{}
	}
	s.focus.seen[note] = s.seenOf(note, it, found)
}

// sawOwnWrite takes the list's lines as Nushi just wrote them (the page's
// change) into the flow-back's memory, so a tick on the page isn't told
// as the focus chat's; results stay as they were seen.
func (s *Service) sawOwnWrite() {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
	for note, was := range s.focus.seen {
		it, found, err := s.itemOfNote(note)
		if err != nil {
			return
		}
		now := s.seenOf(note, it, found)
		now.resultOn, now.result = was.resultOn, was.result
		s.focus.seen[note] = now
	}
}

// flowBack tells the main chat what the focus chat on note did since it
// was last seen, if anything.
func (s *Service) flowBack(note string) {
	s.focus.mu.Lock()
	defer s.focus.mu.Unlock()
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
		status, text = model.NoticeTodoResult, "Result for a removed item: "+now.text
		if was.text != "" {
			text = "Result for a removed item: " + was.text
		}
	case !now.there:
		return "", ""
	case now.done && !was.done:
		status, text = model.NoticeTodoDone, "Done in its own chat: "+now.text
	case now.waiting != "" && now.waiting != was.waiting:
		status, text = model.NoticeTodoWaiting, "Waiting on "+now.waiting+": "+now.text
	case now.step != "" && now.step != was.step:
		status, text = model.NoticeTodoResult, "Next step for "+now.text+": "+now.step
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

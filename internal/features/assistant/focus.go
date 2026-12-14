package assistant

import (
	"context"
	"errors"
	"log/slog"

	"github.com/afrase/nushi/internal/model"
)

// A focus chat (ADR 0168's amendment for To do) is a side chat of the
// assistant's chat on one item of TODO.md: a fresh session in the home,
// in the side chat's slot, one at a time. Do it and Open on an item give
// its focus chat: the one open, its archived one brought back, or a new
// one, which reads the item's note (made now when it has none). What it
// writes back (a Result line in the note, a tick, waiting or a new step)
// flows back to the main chat (flowback.go). The chats open and keep it;
// this side picks which.

// Refusals of a focus chat, in words the app shows.
var (
	errFocusGone  = errors.New("That item and its chat are gone.")                      //nolint:revive // shown as it is
	errOtherFocus = errors.New("Another side chat is open. Close it first.")            //nolint:revive // shown as it is
	errFocusHeld  = errors.New("The assistant's home is moving.")                       //nolint:revive // shown as it is
	errFocusNote  = errors.New("That isn't one of the list's notes.")                   //nolint:revive // shown as it is
	errFocusLine  = errors.New("Name the item by its line, or by its note to open it.") //nolint:revive // shown as it is
)

// OpenTodoFocus gives the item ask names its focus chat beside the
// assistant's chat: the one open (nothing is sent to it), else its
// newest archived one brought back, else a fresh one (Picked when an
// archived one was there but couldn't come back). With Do, an open item
// is then started on (the chats' PromptTodo), unless a chat made it. An item named by its line
// gets its note first, made now when it has none, in one guarded write;
// one that can't be found as listed answers Changed with the list as it
// is. homeMu is never held across the chats.
func (s *Service) OpenTodoFocus(ctx context.Context, ask model.TodoFocusAsk) (model.TodoFocus, error) {
	st := s.current()
	if !st.On {
		return model.TodoFocus{}, errTodoOff
	}
	note := ask.Note
	switch {
	case ask.Line != "":
		n, w, err := s.todoNote(s.refFor(ask.Version, ask.Index, ask.Line))
		switch {
		case errors.Is(err, errHeld):
			return model.TodoFocus{}, errFocusHeld
		case err != nil:
			return model.TodoFocus{}, err
		case w.refused != "":
			return model.TodoFocus{}, errors.New(w.refused)
		case w.changed:
			list, err := s.TodoList()
			return model.TodoFocus{Changed: true, List: list}, err
		}
		note = n
	case note == "":
		return model.TodoFocus{}, errFocusLine
	case !validNote(note):
		return model.TodoFocus{}, errFocusNote
	}
	it, found, err := s.itemOfNote(note)
	if err != nil {
		return model.TodoFocus{}, err
	}
	id, todo, err := s.chats.SideNow(ctx, st.Chat)
	switch {
	case err != nil:
		return model.TodoFocus{}, err
	case id != "" && todo != note:
		return model.TodoFocus{}, errOtherFocus
	case id != "":
		s.watchFocus(note, it, found, false)
		return s.focusAnswer(model.TodoFocus{ChatID: id})
	}
	out := model.TodoFocus{}
	if was := s.chats.ArchivedFocus(st.Chat)[note]; was != "" {
		if out.ChatID, err = s.chats.RestoreSide(ctx, was); err != nil {
			slog.Info("focus chat not brought back, a fresh one instead", "err", err)
			out.ChatID, out.Picked = "", true
		}
	}
	if out.ChatID == "" {
		if !found {
			return model.TodoFocus{}, errFocusGone
		}
		if out.ChatID, err = s.chats.OpenFocus(ctx, st.Chat, note, it.Text); err != nil {
			return model.TodoFocus{}, err
		}
	}
	s.watchFocus(note, it, found, true)
	if ask.Do && found && !it.Done && !s.chatMade(note, it) {
		if err := s.chats.PromptTodo(ctx, out.ChatID, note, it.Text); err != nil {
			return model.TodoFocus{}, err
		}
	}
	return s.focusAnswer(out)
}

// chatMade says a chat's todo_add made item it of note: its from key or
// its note's From line says so. Its text and note are that chat's, read
// as content, so Do it never starts the assistant's focus chat on them,
// which runs in the main chat's mode with its tools: the person reads
// it first and says what to do.
func (s *Service) chatMade(note string, it todoItem) bool {
	if f := parseFrom(it.Keys.From); f.kind == "chat" && f.title != "" { // "chat <day>" alone is the main chat
		return true
	}
	root, err := s.openHome()
	if err != nil {
		return true // can't be told: sends nothing
	}
	defer root.Close() //nolint:errcheck // read-only
	data, err := readNote(root, note)
	return err != nil || noteChat(data) != ""
}

// focusAnswer is out with the list as it stands.
func (s *Service) focusAnswer(out model.TodoFocus) (model.TodoFocus, error) {
	list, err := s.TodoList()
	if err != nil {
		return model.TodoFocus{}, err
	}
	out.List = list
	return out, nil
}

// itemOfNote is the list's item whose note is note, the first when the
// file holds two; found is false when none does. A held home is
// errFocusHeld.
func (s *Service) itemOfNote(note string) (it todoItem, found bool, err error) {
	data, err := s.readHome(todoFile)
	switch {
	case errors.Is(err, errHeld):
		return todoItem{}, false, errFocusHeld
	case err != nil:
		return todoItem{}, false, err
	}
	for _, it := range parseTodo(data).items {
		if it.Keys.Note == note {
			return it, true, nil
		}
	}
	return todoItem{}, false, nil
}

// followFocus keeps what an event of the chat's focus chat says: whether
// it runs a turn, and at a turn's end, what it wrote back flows to the
// main chat (flowBack), on the worker.
func (s *Service) followFocus(e model.Event) {
	w := s.watch.Load()
	if w.focus == "" || e.ChatID != w.focus || e.Status == nil {
		return
	}
	busy, note := e.Status.Busy, w.focusNote
	s.see(func(w *watch) {
		if w.focus == e.ChatID {
			w.focusBusy = busy
		}
	})
	if e.Status.Ended != model.NotEnded {
		s.work.add(func() { s.flowBack(note) })
	}
}

// focusFlows is the home's check that flows back what the open focus
// chat wrote meanwhile: an edit made between its turns, or by hand.
func (s *Service) focusFlows(context.Context) {
	if note := s.watch.Load().focusNote; note != "" {
		s.flowBack(note)
	}
}

func init() { //nolint:gochecknoinits // adds the focus chat's check to the home's checks through onCheck, the seam assistant.go keeps for it
	onCheck = append(onCheck, func(ctx context.Context, s *Service) { s.focusFlows(ctx) })
}

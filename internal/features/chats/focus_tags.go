package chats

import (
	"errors"
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// What a focus chat and the assistant's main chat hear of a To do item
// are bare tags (ADR 0084's amendment), never words of Nushi's:
//
//   - The user's first message in a focus chat goes after
//     <nushi-todo note="todo/..."/> (focusNotesLocked), worked out from
//     its items, so it holds after a restart too.
//   - A result a focus chat wrote goes to the main chat as
//     <nushi-todo-result note="todo/..."/> before the next prompt, once a
//     note (NoteTodoResult), in memory as the edited files' notes are: a
//     restart forgets what wasn't told yet.
//
// The notice the main chat shows of it (AddTodoNotice) is the app's
// alone: kept in the chat's copy, never sent to the agent.

// todoNote and todoResultNote are the tags for an item's note.
func todoNote(note string) string       { return note1("todo", note) }
func todoResultNote(note string) string { return note1("todo-result", note) }

// note1 is note's tag of name for an item's note.
func note1(name, n string) string { return note(name, "note", n) }

// focusNotesLocked is a focus chat's note for the prompt starting now:
// its item's tag before the user's first message; nil for every other
// prompt and for a plain side chat.
func (c *chat) focusNotesLocked() *notes {
	if c.record.Todo == "" {
		return nil
	}
	var users []model.Item
	for _, it := range c.items {
		if it.Kind == model.UserMessage && it.Parent == "" {
			users = append(users, it)
		}
	}
	if len(users) != 1 {
		return nil
	}
	return &notes{focus: c.record.Todo}
}

// NoteTodoResult tells the assistant's main chat chatID, before its next
// prompt, that a focus chat wrote a result to note: once a note until
// then. The chat isn't woken.
func (s *Service) NoteTodoResult(chatID, note string) error {
	c, err := s.find(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.record.Assistant || c.parent != nil {
		return ErrNotAssistant
	}
	if noteName(note) && !slices.Contains(c.todoResults, note) {
		c.todoResults = append(c.todoResults, note)
	}
	return nil
}

// AddTodoNotice adds what a focus chat did with its item to the
// assistant's chat, after its last item: a notice of status (a
// model.NoticeTodo* one) saying text, with one option, Open, whose ID is
// the item's note. As AddRunOffer's, it is kept in the chat's copy,
// never sent to the agent (nor in the home's day files), and neither
// reopens nor wakes the chat or marks it unread.
func (s *Service) AddTodoNotice(chatID, status, text, note string) error {
	if text == "" || note == "" || !slices.Contains([]string{model.NoticeTodoDone, model.NoticeTodoWaiting, model.NoticeTodoResult}, status) {
		return errors.New("a To do notice needs its kind, its text and its item's note")
	}
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case !c.record.Assistant:
		return ErrNotAssistant
	case c.halting:
		return errors.New("the chat is being deleted")
	}
	c.itemsBackLocked()
	c.addLocked(model.Item{Kind: model.Notice, Status: status, Text: text, Options: []model.Option{{ID: note, Name: "Open"}}})
	return nil
}

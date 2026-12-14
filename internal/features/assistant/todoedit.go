package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
)

// The To do page's changes, each to one item (or a pick of some), and
// its adds.

// maxTodoText is the most characters an item's text takes.
const maxTodoText = 500

// The errors, in words the app shows.
var (
	errTodoOff     = errors.New("The assistant is off.")                          //nolint:revive // shown as it is
	errTodoEmpty   = errors.New("Write what the item is.")                        //nolint:revive // shown as it is
	errTodoLong    = fmt.Errorf("An item is at most %d characters.", maxTodoText) //nolint:revive // shown as it is
	errTodoUnknown = errors.New("That is not a change the list knows.")           //nolint:revive // shown as it is
)

// A change's refusals, in words the app shows.
const (
	todayFull     = "Today holds three. Take one off first."
	nothingToPick = "Nothing else to pick."
	notADay       = "That is not a date."
	notLater      = "Snooze it to a day after today."
	isDone        = "It's done already."
	isOpen        = "It's open already."
	inSomeday     = "It's in Someday already."
	notInSomeday  = "It's not in Someday."
)

// todoOp changes item it of a list read on day by value: its line's
// edits, or why it was refused.
type todoOp func(d *todoDoc, it todoItem, value, day string) ([]lineEdit, string)

// todoOps are the changes to one item, by the ChangeTodo op naming them.
var todoOps = map[string]todoOp{
	"tick":      opTick,
	"untick":    opUntick,
	"edit":      opEdit,
	"due":       opDue,
	"snooze":    opSnooze,
	"someday":   opSomeday,
	"unsomeday": opUnsomeday,
	"waiting":   opWaiting,
	"today":     opToday,
	"not_today": opNotToday,
	"keep":      opKeep,
	"remove":    opRemove,
}

// answers are the ops that answer the day's stale question when sent
// with question; not_now answers it always.
var answers = map[string]bool{"keep": true, "someday": true, "remove": true, "not_now": true}

// ChangeTodo changes one item of the list, found as todoRef's locate
// finds it, or picks, or steps a change back. A held home answers the
// list with its problem; a refusal answers the list as it is now.
func (s *Service) ChangeTodo(_ context.Context, c model.TodoChange) (model.TodoOutcome, error) {
	if !s.current().On {
		return model.TodoOutcome{}, errTodoOff
	}
	var w todoWrite
	var err error
	switch c.Op {
	case "undo":
		w, err = s.undoTodo(c.Value)
	case "pick":
		w, err = s.pickTodo(c.Value)
	case "not_now":
	default:
		op, ok := todoOps[c.Op]
		if !ok {
			return model.TodoOutcome{}, errTodoUnknown
		}
		ref := todoRef{version: c.Version, index: c.Index, line: c.Line}
		w, err = s.writeTodo(func(d *todoDoc, day string) ([]lineEdit, string, bool) {
			it, ok := d.locate(ref, c.Op == "untick")
			if !ok {
				return nil, "", true
			}
			edits, refused := op(d, it, c.Value, day)
			return edits, refused, false
		}, true)
	}
	return s.todoOutcome(w, err, answers[c.Op] && (c.Question || c.Op == "not_now"))
}

// todoOutcome is a write's answer with the list as it stands after, the
// day's question marked answered when answered says so and the write
// went through. A held home is no error: the list says why.
func (s *Service) todoOutcome(w todoWrite, err error, answered bool) (model.TodoOutcome, error) {
	held := errors.Is(err, errHeld)
	if err != nil && !held {
		return model.TodoOutcome{}, err
	}
	if err == nil && w.refused == "" && !w.changed {
		s.sawOwnWrite()
	}
	if err == nil && answered && w.refused == "" && !w.changed {
		day := s.todoDay()
		if err := s.update(func(st *state) { st.TodoAsked = day }); err != nil {
			return model.TodoOutcome{}, err
		}
	}
	list, lerr := s.TodoList()
	if lerr != nil {
		return model.TodoOutcome{}, lerr
	}
	if held {
		return model.TodoOutcome{List: list}, nil
	}
	return model.TodoOutcome{List: list, Index: w.to, Undo: w.undo, Changed: w.changed, Refused: w.refused}, nil
}

// AddTodo adds an item the user typed at the end of the list's To do
// part, from: me today. An open item with the same text (case and spaces
// aside) is answered as a duplicate, nothing written.
func (s *Service) AddTodo(_ context.Context, text string) (model.TodoOutcome, error) {
	if !s.current().On {
		return model.TodoOutcome{}, errTodoOff
	}
	text, err := todoText(text)
	if err != nil {
		return model.TodoOutcome{}, err
	}
	dup := -1
	w, err := s.writeTodo(func(d *todoDoc, day string) ([]lineEdit, string, bool) {
		dup = -1
		for _, it := range d.items {
			if !it.Done && sameText(it.Text, text) {
				dup = it.Index
				return nil, "", false
			}
		}
		it := todoItem{box: "[ ]", Text: text, Keys: todoKeys{From: "me " + day}}
		it.Text = safeText(it)
		return []lineEdit{d.add(d.endOf(secTodo), it.line())}, "", false
	}, true)
	out, err := s.todoOutcome(w, err, false)
	if err == nil && dup >= 0 {
		out.Index, out.Duplicate = dup, true
	}
	return out, err
}

// todoText is a text the user wrote for an item, on one line, or why it
// can't be one.
func todoText(text string) (string, error) {
	text = oneLine(text)
	switch {
	case text == "":
		return "", errTodoEmpty
	case utf8.RuneCountInString(text) > maxTodoText:
		return "", errTodoLong
	}
	return text, nil
}

// sameText says two items' texts are the same, case and spaces aside.
func sameText(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// safeText is it's text as its line can carry it: a text whose own end
// would read as keys gets square brackets.
func safeText(it todoItem) string {
	if back, ok := readItem(it.line()); ok && back.Text == it.Text {
		return it.Text
	}
	return strings.NewReplacer("(", "[", ")", "]").Replace(it.Text)
}

// rewrite is it with fn applied, written back in place.
func rewrite(d *todoDoc, it todoItem, fn func(*todoItem)) []lineEdit {
	fn(&it)
	return []lineEdit{d.replace(it.Index, it.line())}
}

func opTick(d *todoDoc, it todoItem, _, day string) ([]lineEdit, string) {
	if it.Done {
		return nil, isDone
	}
	it.box, it.Done, it.Keys.Done = "[x]", true, day
	return []lineEdit{d.move(it.Index, it.line(), func() int { return d.ensureHead(secDone) + 1 })}, ""
}

func opUntick(d *todoDoc, it todoItem, _, _ string) ([]lineEdit, string) {
	if !it.Done {
		return nil, isOpen
	}
	it.box, it.Done, it.Keys.Done = "[ ]", false, ""
	return []lineEdit{d.move(it.Index, it.line(), func() int { return d.endOf(secTodo) })}, ""
}

func opEdit(d *todoDoc, it todoItem, value, _ string) ([]lineEdit, string) {
	text, err := todoText(value)
	if err != nil {
		return nil, err.Error()
	}
	return rewrite(d, it, func(it *todoItem) { it.Text = text; it.Text = safeText(*it) }), ""
}

func opDue(d *todoDoc, it todoItem, value, _ string) ([]lineEdit, string) {
	if value != "" && !isDate(value) {
		return nil, notADay
	}
	return rewrite(d, it, func(it *todoItem) { it.Keys.Due = value }), ""
}

func opSnooze(d *todoDoc, it todoItem, value, day string) ([]lineEdit, string) {
	switch {
	case it.Done:
		return nil, isDone
	case !isDate(value) || value <= day:
		return nil, notLater
	}
	return rewrite(d, it, func(it *todoItem) { it.Keys.Snooze, it.Keys.Today = value, "" }), ""
}

func opSomeday(d *todoDoc, it todoItem, _, _ string) ([]lineEdit, string) {
	switch {
	case it.Done:
		return nil, isDone
	case it.Section == secSomeday:
		return nil, inSomeday
	}
	it.Keys.Snooze, it.Keys.Today = "", ""
	return []lineEdit{d.move(it.Index, it.line(), func() int { return d.endOf(secSomeday) })}, ""
}

func opUnsomeday(d *todoDoc, it todoItem, _, _ string) ([]lineEdit, string) {
	if it.Section != secSomeday {
		return nil, notInSomeday
	}
	return []lineEdit{d.move(it.Index, it.line(), func() int { return d.endOf(secTodo) })}, ""
}

func opWaiting(d *todoDoc, it todoItem, value, _ string) ([]lineEdit, string) {
	return rewrite(d, it, func(it *todoItem) { it.Keys.Waiting = cleanValue(value) }), ""
}

// opToday makes it one of the day's three: a snooze is dropped, and an
// item in Someday comes back to the list.
func opToday(d *todoDoc, it todoItem, _, day string) ([]lineEdit, string) {
	if it.Done {
		return nil, isDone
	}
	if len(todayPicks(d, day)) >= 3 {
		return nil, todayFull
	}
	it.Keys.Today, it.Keys.Snooze = day, ""
	if it.Section == secSomeday {
		return []lineEdit{d.move(it.Index, it.line(), func() int { return d.endOf(secTodo) })}, ""
	}
	return []lineEdit{d.replace(it.Index, it.line())}, ""
}

func opNotToday(d *todoDoc, it todoItem, _, _ string) ([]lineEdit, string) {
	return rewrite(d, it, func(it *todoItem) { it.Keys.Today = "" }), ""
}

func opKeep(d *todoDoc, it todoItem, _, day string) ([]lineEdit, string) {
	return rewrite(d, it, func(it *todoItem) { it.Keys.Asked = day }), ""
}

func opRemove(d *todoDoc, it todoItem, _, _ string) ([]lineEdit, string) {
	return []lineEdit{d.removeAt(it.Index)}, ""
}

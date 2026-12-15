package api

import (
	"context"
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// fakeTodo is a To do list that records what it is asked.
type fakeTodo struct {
	list    model.TodoList
	out     model.TodoOutcome
	err     error
	added   []string
	changes []model.TodoChange
}

func (f *fakeTodo) TodoList() (model.TodoList, error) { return f.list, f.err }

func (f *fakeTodo) AddTodo(_ context.Context, text string) (model.TodoOutcome, error) {
	f.added = append(f.added, text)
	return f.out, f.err
}

func (f *fakeTodo) ChangeTodo(_ context.Context, c model.TodoChange) (model.TodoOutcome, error) {
	f.changes = append(f.changes, c)
	return f.out, f.err
}

// The three calls answer what the service does, every field of an entry
// included; a change reaches it whole.
func TestTodoCalls(t *testing.T) {
	list := model.TodoList{Version: "sha256:ab", Day: "2026-12-15", Entries: []model.TodoEntry{{
		Index: 1, Line: "- [ ] Send Rosa the sourdough order numbers (due 2026-12-16)", Text: "Send Rosa the sourdough order numbers",
		Group: model.TodoNext, Due: "2026-12-16", From: "me 2026-12-14", Project: "bakery-site",
		Waiting: "Theo", Note: "todo/a.md", DoneOn: "2026-12-14", Someday: true, Overdue: true,
		FromChat: "chat-b7", FromTitle: "Checkout coupons", ProjectFolder: "/work/bakery-site",
		ProjectWhy: "why", Summary: "Six trays", Body: "Six trays.\n\n## Results", Quote: "From the chat", BodyVersion: "sha256:cd", BodyLong: true,
	}}}
	f := &fakeTodo{list: list, out: model.TodoOutcome{List: list, Index: 4, Undo: "u1", Duplicate: true, Changed: true, Refused: "no"}}
	s := &server{Services{AssistantTodo: f}}
	ctx := t.Context()
	got, err := s.ListTodo(ctx, connect.NewRequest(&nushiv1.ListTodoRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	e := got.Msg.GetEntries()[0]
	if got.Msg.GetVersion() != "sha256:ab" || got.Msg.GetDay() != "2026-12-15" || e.GetIndex() != 1 || e.GetGroup() != "next" ||
		e.GetDoneOn() != "2026-12-14" || !e.GetSomeday() || !e.GetOverdue() || e.GetFromChat() != "chat-b7" ||
		e.GetProjectFolder() != "/work/bakery-site" || e.GetProjectWhy() != "why" || e.GetWaiting() != "Theo" || e.GetFromTitle() != "Checkout coupons" ||
		e.GetSummary() != "Six trays" || e.GetBody() != "Six trays.\n\n## Results" || e.GetQuote() != "From the chat" || e.GetBodyVersion() != "sha256:cd" ||
		!e.GetBodyLong() {
		t.Errorf("entry %v", e)
	}
	add, err := s.AddTodo(ctx, connect.NewRequest(&nushiv1.AddTodoRequest{Text: "Rake the beds"}))
	if err != nil || add.Msg.GetIndex() != 4 || add.Msg.GetUndo() != "u1" || !add.Msg.GetDuplicate() || len(f.added) != 1 || f.added[0] != "Rake the beds" {
		t.Errorf("add %v %v", add, err)
	}
	ch, err := s.ChangeTodo(ctx, connect.NewRequest(&nushiv1.ChangeTodoRequest{Version: "v", Index: 2, Line: "l", Op: "body", Value: "x", BodyVersion: "sha256:cd"}))
	if err != nil || !ch.Msg.GetChanged() || ch.Msg.GetRefused() != "no" || ch.Msg.GetUndo() != "u1" || len(ch.Msg.GetList().GetEntries()) != 1 {
		t.Errorf("change %v %v", ch, err)
	}
	if c := f.changes[0]; c != (model.TodoChange{Version: "v", Index: 2, Line: "l", Op: "body", Value: "x", BodyVersion: "sha256:cd"}) {
		t.Errorf("change sent %+v", c)
	}
}

// Off, the calls answer FailedPrecondition with the service's words; a
// held home is an answer with its problem; a daemon without the list
// answers Unimplemented.
func TestTodoCallsRefused(t *testing.T) {
	ctx := t.Context()
	off := &server{Services{AssistantTodo: &fakeTodo{err: errors.New("The assistant is off.")}}} //nolint:revive // the service's words, shown as they are
	_, err := off.ListTodo(ctx, connect.NewRequest(&nushiv1.ListTodoRequest{}))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.HasSuffix(err.Error(), "The assistant is off.") {
		t.Errorf("off: %v", err)
	}
	if _, err := off.ChangeTodo(ctx, connect.NewRequest(&nushiv1.ChangeTodoRequest{})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("off change: %v", err)
	}
	held := &server{Services{AssistantTodo: &fakeTodo{list: model.TodoList{Problem: "moving"}}}}
	if got, err := held.ListTodo(ctx, connect.NewRequest(&nushiv1.ListTodoRequest{})); err != nil || got.Msg.GetProblem() != "moving" {
		t.Errorf("held: %v %v", got, err)
	}
	none := &server{Services{Assistant: &fakeAssistant{}}}
	if _, err := none.ListTodo(ctx, connect.NewRequest(&nushiv1.ListTodoRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("without the service: %v", err)
	}
}

// A paired device is refused each call before the service is asked: the
// phone has no To do page.
func TestTodoCallsFromADevice(t *testing.T) {
	f := &fakeTodo{}
	c := asDevice(t, ForDevices(Services{Assistant: &fakeAssistant{}, AssistantTodo: f}), "d2")
	ctx := t.Context()
	_, e1 := c.ListTodo(ctx, connect.NewRequest(&nushiv1.ListTodoRequest{}))
	_, e2 := c.AddTodo(ctx, connect.NewRequest(&nushiv1.AddTodoRequest{Text: "Rake"}))
	_, e3 := c.ChangeTodo(ctx, connect.NewRequest(&nushiv1.ChangeTodoRequest{Op: "tick"}))
	for i, err := range []error{e1, e2, e3} {
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("call %d from a device: %v", i, err)
		}
	}
	if len(f.added)+len(f.changes) != 0 {
		t.Errorf("a device reached the list: %v %v", f.added, f.changes)
	}
}

// TodoChanged goes out as todo_changed, with no chat.
func TestTodoChangedEvent(t *testing.T) {
	out := toProto(model.Event{TodoChanged: true}, false)
	if !out.GetTodoChanged() || out.GetChatId() != "" {
		t.Errorf("event %v", out)
	}
}

// A hand-written item holding a byte that isn't UTF-8 doesn't fail the
// call: what goes out is mended.
func TestTodoListNotUTF8(t *testing.T) {
	bad := "- [ ] Buy flour at the caf\xe9"
	f := &fakeTodo{list: model.TodoList{Version: "v1", Entries: []model.TodoEntry{{Index: 1, Line: bad, Text: "Buy flour at the caf\xe9"}}}}
	c := client(t, New(Services{AssistantTodo: f}))
	got, err := c.ListTodo(t.Context(), connect.NewRequest(&nushiv1.ListTodoRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if e := got.Msg.GetEntries()[0]; e.GetLine() != "- [ ] Buy flour at the caf\uFFFD" || e.GetText() != "Buy flour at the caf\uFFFD" {
		t.Errorf("entry %v", e)
	}
}

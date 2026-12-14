package api

import (
	"context"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// AssistantTodo is the assistant's To do list (internal/features/
// assistant): the home's TODO.md, listed for the To do page and changed
// one line at a time.
type AssistantTodo interface {
	// TodoList is the list in the page's groups and order; a held home
	// answers its Problem.
	TodoList() (model.TodoList, error)
	// AddTodo adds an item the user typed.
	AddTodo(ctx context.Context, text string) (model.TodoOutcome, error)
	// ChangeTodo changes one item, guarded against edits made since the
	// list was read; or picks, or undoes a change.
	ChangeTodo(ctx context.Context, c model.TodoChange) (model.TodoOutcome, error)
}

// ListTodo lists the assistant's To do list.
func (s *server) ListTodo(ctx context.Context, _ *connect.Request[nushiv1.ListTodoRequest]) (*connect.Response[nushiv1.ListTodoResponse], error) {
	if s.AssistantTodo == nil {
		return nil, errNoAssistant
	}
	l, err := s.AssistantTodo.TodoList()
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(todoListProto(&l)), nil
}

// AddTodo adds an item to the assistant's To do list.
func (s *server) AddTodo(ctx context.Context, req *connect.Request[nushiv1.AddTodoRequest]) (*connect.Response[nushiv1.AddTodoResponse], error) {
	if s.AssistantTodo == nil {
		return nil, errNoAssistant
	}
	out, err := s.AssistantTodo.AddTodo(ctx, req.Msg.GetText())
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.AddTodoResponse{List: todoListProto(&out.List), Index: int32(out.Index),
		Undo: out.Undo, Duplicate: out.Duplicate}), nil
}

// ChangeTodo changes one item of the assistant's To do list.
func (s *server) ChangeTodo(ctx context.Context, req *connect.Request[nushiv1.ChangeTodoRequest]) (*connect.Response[nushiv1.ChangeTodoResponse], error) {
	if s.AssistantTodo == nil {
		return nil, errNoAssistant
	}
	m := req.Msg
	out, err := s.AssistantTodo.ChangeTodo(ctx, model.TodoChange{Version: m.GetVersion(), Index: int(m.GetIndex()), Line: m.GetLine(),
		Op: m.GetOp(), Value: m.GetValue(), Question: m.GetQuestion()})
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.ChangeTodoResponse{List: todoListProto(&out.List), Undo: out.Undo, Changed: out.Changed,
		Refused: out.Refused}), nil
}

// todoListProto is the list for the API.
func todoListProto(l *model.TodoList) *nushiv1.ListTodoResponse {
	out := &nushiv1.ListTodoResponse{Version: l.Version, Day: l.Day, Problem: l.Problem, Entries: make([]*nushiv1.TodoEntry, 0, len(l.Entries))}
	for i := range l.Entries {
		e := &l.Entries[i]
		out.Entries = append(out.Entries, &nushiv1.TodoEntry{Index: int32(e.Index), Line: e.Line, Text: e.Text, Done: e.Done,
			Group: e.Group, Due: e.Due, From: e.From, Project: e.Project, Today: e.Today, Step: e.Step, Waiting: e.Waiting,
			Snooze: e.Snooze, Note: e.Note, Asked: e.Asked, DoneOn: e.DoneOn, Someday: e.Someday, Overdue: e.Overdue,
			Result: e.Result, ResultOn: e.ResultOn, FromChat: e.FromChat, FromTitle: e.FromTitle, ProjectFolder: e.ProjectFolder,
			ProjectWhy: e.ProjectWhy, FocusChat: e.FocusChat, ArchivedFocus: e.ArchivedFocus})
	}
	if q := l.Question; q != nil {
		out.Question = &nushiv1.TodoQuestion{Index: int32(q.Index), Line: q.Line, Text: q.Text, Since: q.Since, Due: q.Due, Words: q.Words}
	}
	return out
}

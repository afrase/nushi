package api

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// fakeFocus opens focus chats as told, recording each ask.
type fakeFocus struct {
	out  model.TodoFocus
	err  error
	asks []model.TodoFocusAsk
}

func (f *fakeFocus) OpenTodoFocus(_ context.Context, ask model.TodoFocusAsk) (model.TodoFocus, error) {
	f.asks = append(f.asks, ask)
	return f.out, f.err
}

// OpenTodoFocus passes the ask whole and answers the chat, the list and
// what it did.
func TestOpenTodoFocus(t *testing.T) {
	list := model.TodoList{Version: "v2", Entries: []model.TodoEntry{{Index: 1, Text: "Rake", Note: "todo/rake.md", FocusChat: "s2", ArchivedFocus: "a1"}}}
	f := &fakeFocus{out: model.TodoFocus{ChatID: "s2", Picked: true, List: list}}
	s := &server{Services{AssistantFocus: f}}
	got, err := s.OpenTodoFocus(t.Context(), connect.NewRequest(&nushiv1.OpenTodoFocusRequest{Version: "v1", Index: 1, Line: "- [ ] Rake", Do: true}))
	if err != nil {
		t.Fatal(err)
	}
	e := got.Msg.GetList().GetEntries()[0]
	if got.Msg.GetChatId() != "s2" || !got.Msg.GetPicked() || got.Msg.GetChanged() || e.GetFocusChat() != "s2" || e.GetArchivedFocus() != "a1" {
		t.Errorf("answer %v", got.Msg)
	}
	if want := (model.TodoFocusAsk{Version: "v1", Index: 1, Line: "- [ ] Rake", Do: true}); f.asks[0] != want {
		t.Errorf("ask %+v", f.asks[0])
	}
}

// Its refusals come with the service's words; without the service it is
// Unimplemented, and a paired device is refused before it is asked.
func TestOpenTodoFocusRefused(t *testing.T) {
	ctx := t.Context()
	gone := &server{Services{AssistantFocus: &fakeFocus{err: errors.New("That item and its chat are gone.")}}} //nolint:revive // the service's words
	if _, err := gone.OpenTodoFocus(ctx, connect.NewRequest(&nushiv1.OpenTodoFocusRequest{Note: "todo/a.md"})); err == nil {
		t.Error("a refusal answered")
	}
	none := &server{Services{Assistant: &fakeAssistant{}}}
	if _, err := none.OpenTodoFocus(ctx, connect.NewRequest(&nushiv1.OpenTodoFocusRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("without the service: %v", err)
	}
	f := &fakeFocus{}
	c := asDevice(t, ForDevices(Services{Assistant: &fakeAssistant{}, AssistantFocus: f}), "d2")
	if _, err := c.OpenTodoFocus(ctx, connect.NewRequest(&nushiv1.OpenTodoFocusRequest{Note: "todo/a.md", Do: true})); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("from a device: %v", err)
	}
	if len(f.asks) != 0 {
		t.Errorf("a device reached it: %v", f.asks)
	}
}

// A focus chat's parts reach the app: its record's item note, its
// status's in the main chat, and a Do it's item text.
func TestFocusChatFields(t *testing.T) {
	if c := chatProto(model.ChatRecord{ID: "s2", Todo: "todo/a.md"}); c.GetTodo() != "todo/a.md" {
		t.Errorf("chat %v", c)
	}
	if st := statusProto(model.Status{Side: "s2", SideTodo: "todo/a.md"}); st.GetSideChat() != "s2" || st.GetSideTodo() != "todo/a.md" {
		t.Errorf("status %v", st)
	}
	if it := itemProto(&model.Item{Kind: model.UserMessage, Todo: "Rake"}, false); it.GetTodo() != "Rake" {
		t.Errorf("item %v", it)
	}
}

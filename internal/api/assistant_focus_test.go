package api

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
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
	got, err := s.OpenTodoFocus(t.Context(), connect.NewRequest(&nushiv1.OpenTodoFocusRequest{Version: "v1", Index: 1, Line: "- [ ] Rake"}))
	if err != nil {
		t.Fatal(err)
	}
	e := got.Msg.GetList().GetEntries()[0]
	if got.Msg.GetChatId() != "s2" || !got.Msg.GetPicked() || got.Msg.GetChanged() || e.GetFocusChat() != "s2" || e.GetArchivedFocus() != "a1" {
		t.Errorf("answer %v", got.Msg)
	}
	if want := (model.TodoFocusAsk{Version: "v1", Index: 1, Line: "- [ ] Rake"}); f.asks[0] != want {
		t.Errorf("ask %+v", f.asks[0])
	}
}

// An older app's Do it flag (field 5, reserved since API 175) is read
// past: the ask opens the focus chat and starts nothing.
func TestOpenTodoFocusIgnoresAnOldDoFlag(t *testing.T) {
	var wire []byte
	wire = protowire.AppendTag(wire, 4, protowire.BytesType)
	wire = protowire.AppendString(wire, "todo/rake.md")
	wire = protowire.AppendTag(wire, 5, protowire.VarintType)
	wire = protowire.AppendVarint(wire, 1)
	req := &nushiv1.OpenTodoFocusRequest{}
	testcheck.NoErr(t, proto.Unmarshal(wire, req))
	f := &fakeFocus{out: model.TodoFocus{ChatID: "s2"}}
	s := &server{Services{AssistantFocus: f}}
	got, err := s.OpenTodoFocus(t.Context(), connect.NewRequest(req))
	testcheck.NoErr(t, err)
	if got.Msg.GetChatId() != "s2" || len(f.asks) != 1 || f.asks[0] != (model.TodoFocusAsk{Note: "todo/rake.md"}) {
		t.Errorf("answer %v, asks %+v", got.Msg, f.asks)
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
	if _, err := c.OpenTodoFocus(ctx, connect.NewRequest(&nushiv1.OpenTodoFocusRequest{Note: "todo/a.md"})); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("from a device: %v", err)
	}
	if len(f.asks) != 0 {
		t.Errorf("a device reached it: %v", f.asks)
	}
}

// A focus chat's parts reach the app: its record's item note and its
// status's in the main chat.
func TestFocusChatFields(t *testing.T) {
	if c := chatProto(model.ChatRecord{ID: "s2", Todo: "todo/a.md"}); c.GetTodo() != "todo/a.md" {
		t.Errorf("chat %v", c)
	}
	if st := statusProto(model.Status{Side: "s2", SideTodo: "todo/a.md"}); st.GetSideChat() != "s2" || st.GetSideTodo() != "todo/a.md" {
		t.Errorf("status %v", st)
	}
}

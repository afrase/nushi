package api

import (
	"context"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// AssistantFocus opens a To do item's focus chat (internal/features/
// assistant): a side chat of the assistant's chat on that item.
type AssistantFocus interface {
	// OpenTodoFocus gives the item its focus chat, open, brought back or
	// fresh; with Do, starts it on the item.
	OpenTodoFocus(ctx context.Context, ask model.TodoFocusAsk) (model.TodoFocus, error)
}

// OpenTodoFocus opens a To do item's focus chat.
func (s *server) OpenTodoFocus(ctx context.Context, req *connect.Request[nushiv1.OpenTodoFocusRequest]) (*connect.Response[nushiv1.OpenTodoFocusResponse], error) {
	if s.AssistantFocus == nil {
		return nil, errNoAssistant
	}
	m := req.Msg
	f, err := s.AssistantFocus.OpenTodoFocus(ctx, model.TodoFocusAsk{Version: m.GetVersion(), Index: int(m.GetIndex()), Line: m.GetLine(),
		Note: m.GetNote(), Do: m.GetDo()})
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.OpenTodoFocusResponse{ChatId: f.ChatID, Picked: f.Picked, Changed: f.Changed,
		List: todoListProto(&f.List)}), nil
}

package api

import (
	"context"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/filesave"
	"github.com/afrase/nushi/internal/filewatch"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// WriteChatFile saves a file the user edited in the Mac's preview (ADR
// 0096), where the preview reads it, the paths looked up now. A paired
// device never writes: the call is in macOnly.
func (s *server) WriteChatFile(_ context.Context, req *connect.Request[nushiv1.WriteChatFileRequest]) (*connect.Response[nushiv1.WriteChatFileResponse], error) {
	m := req.Msg
	roots, err := s.Chats.Roots(m.ChatId)
	if err != nil {
		return nil, notFound(err)
	}
	path, err := filewatch.Place(roots, m.Path)
	if err != nil {
		return nil, refused(err)
	}
	r, err := saves.Save(path, m.Data, m.BaseSha256, m.MustNotExist)
	switch {
	case err != nil:
		return nil, refused(err)
	case !r.Saved:
		return connect.NewResponse(&nushiv1.WriteChatFileResponse{Result: &nushiv1.WriteChatFileResponse_Stale_{
			Stale: &nushiv1.WriteChatFileResponse_Stale{Sha256: r.Sum, Data: r.Data, Missing: r.Missing}}}), nil
	}
	s.Chats.UserEdited(m.ChatId, r.Path)
	return connect.NewResponse(&nushiv1.WriteChatFileResponse{Result: &nushiv1.WriteChatFileResponse_Saved_{
		Saved: &nushiv1.WriteChatFileResponse_Saved{Sha256: r.Sum}}}), nil
}

// saves is the daemon's one Saver: a file's saves take turns.
var saves filesave.Saver

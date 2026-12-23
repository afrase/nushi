package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/filesave"
	"github.com/afrase/nushi/internal/filewatch"
	"github.com/afrase/nushi/internal/folderlist"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// WatchChatFile sends a file, any the user can read (filewatch.Place, as
// the agent's show tool has it), and again each time it changes: the
// preview pane, while it's open.
func (s *server) WatchChatFile(ctx context.Context, req *connect.Request[nushiv1.WatchChatFileRequest], stream *connect.ServerStream[nushiv1.WatchChatFileResponse]) error {
	roots, err := s.Chats.Roots(req.Msg.ChatId)
	if err != nil {
		return notFound(err)
	}
	path, err := filewatch.Place(roots, req.Msg.Path)
	if err != nil {
		return refused(err)
	}
	var sendErr error
	err = filewatch.Watch(ctx, path, time.Second, func(f filewatch.File) error {
		msg := &nushiv1.WatchChatFileResponse{Path: f.Path, Data: f.Data, Size: f.Size,
			TooLarge: f.TooLarge, Missing: f.Missing}
		if f.Data != nil {
			msg.Sha256, msg.Editable = filesave.Sum(f.Data), filesave.Editable(f.Size, f.Links, f.Mode, f.Mine)
			msg.ReadOnly = !filesave.Writable(f.Mode, f.Mine)
		}
		sendErr = stream.Send(msg)
		return sendErr
	})
	if err == nil || sendErr != nil {
		return err
	}
	// A read that failed.
	return refused(err)
}

// maxFindFiles is how many paths FindChatFiles takes at once.
const maxFindFiles = 200

// FindChatFiles says which of the paths an agent's message names are
// files the preview opens: the app links only those.
func (s *server) FindChatFiles(_ context.Context, req *connect.Request[nushiv1.FindChatFilesRequest]) (*connect.Response[nushiv1.FindChatFilesResponse], error) {
	if len(req.Msg.Paths) > maxFindFiles {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%d paths, %d at most", len(req.Msg.Paths), maxFindFiles))
	}
	roots, err := s.Chats.Roots(req.Msg.ChatId)
	if err != nil {
		return nil, notFound(err)
	}
	found := []string{}
	for _, p := range req.Msg.Paths {
		if path, err := filewatch.Place(roots, p); err == nil && filewatch.Exists(path) {
			found = append(found, p)
		}
	}
	return connect.NewResponse(&nushiv1.FindChatFilesResponse{Found: found}), nil
}

// WatchChatFolder lists a folder inside a chat's folder for the Files
// pane, and again each time it changes (folderlist.Watch). The path is a
// client's, the phone's too: folderlist.Clean checks it, and os.Root
// keeps every read inside the chat's folder.
func (s *server) WatchChatFolder(ctx context.Context, req *connect.Request[nushiv1.WatchChatFolderRequest], stream *connect.ServerStream[nushiv1.WatchChatFolderResponse]) error {
	rel, err := folderlist.Clean(req.Msg.Path)
	if err != nil {
		return invalid(err)
	}
	roots, err := s.Chats.Roots(req.Msg.ChatId)
	if err != nil {
		return notFound(err)
	}
	o := folderlist.Options{Ignored: req.Msg.Ignored}
	var sendErr error
	err = folderlist.Watch(ctx, roots[0], rel, o, time.Second, func(l folderlist.Listing) error {
		sendErr = stream.Send(&nushiv1.WatchChatFolderResponse{Folders: []*nushiv1.FolderListing{folderListing(l)}})
		return sendErr
	})
	switch {
	case err == nil || sendErr != nil:
		return err
	case errors.Is(err, folderlist.ErrFolder):
		return connect.NewError(connect.CodePermissionDenied, err)
	}
	return refused(errors.New("the folder can't be read")) // its error names the path
}

func folderListing(l folderlist.Listing) *nushiv1.FolderListing {
	p := &nushiv1.FolderListing{Path: l.Path, More: int32(l.More), Missing: l.Missing}
	for _, e := range l.Entries {
		p.Entries = append(p.Entries, &nushiv1.FolderEntry{Name: e.Name, Kind: string(e.Kind), Size: e.Size,
			ModifiedMs: e.Modified.UnixMilli(), Ignored: e.Ignored, Linked: e.Linked})
	}
	return p
}

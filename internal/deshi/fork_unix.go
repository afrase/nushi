//go:build unix

package deshi

import (
	"context"
	"errors"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// errForkPoint is why a chat doesn't fork at an item.
var errForkPoint = errors.New("that step isn't done yet, or is no longer in the chat")

func (a *Agent) CanFork() bool { return true }

// ForkSession makes a chat of all that is finished in another, or of all up
// to an item with the whole step it is of (Harness.ForkAt), and opens it. The
// other chat may be open here, in another Agent or not at all, and may work.
// The new one tells its history when LoadSession asks for it.
//
//nolint:contextcheck // its events are read until it is closed, past this request
func (a *Agent) ForkSession(ctx context.Context, req *acp.ForkSessionRequest) (*acp.ForkSessionResponse, error) {
	id := string(req.SessionID)
	from, at := a.host.opened(id), int64(0)
	var chat *harness.Session
	if from != nil {
		chat = from.chat
	} else {
		var err error
		if chat, err = a.lib.Open(ctx, id); err != nil {
			return nil, a.notOpened(id, err)
		}
		defer chat.Close(context.WithoutCancel(ctx)) //nolint:errcheck // nothing runs in it
	}
	if item := model.ForkAfter(req.Meta); item != "" {
		if from != nil {
			from.show.Lock()
			at = from.view.at[item]
			from.show.Unlock()
		}
		if at == 0 {
			return nil, errForkPoint
		}
	}
	made, err := chat.Fork(ctx, at, req.Cwd)
	if errors.Is(err, harness.ErrPoint) {
		return nil, errForkPoint
	}
	if err != nil {
		return nil, said(err)
	}
	s, err := a.adopt(made, func(s *session) error {
		h, err := s.read(ctx)
		if err == nil {
			s.goOn(h)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	forked := acp.SessionID(s.chat.Info().ID)
	s.serve(forked, a.ask, req.MCPServers)
	s.listCommands(false)
	return &acp.ForkSessionResponse{SessionID: forked, ConfigOptions: asACP(s.options())}, nil
}

// Ask gives the model's answer to a question about the chat. Nothing of it
// comes into the chat and no command runs (chats' Asker).
func (a *Agent) Ask(ctx context.Context, id acp.SessionID, question string) (string, error) {
	s, err := a.session(id)
	if err != nil {
		return "", err
	}
	if s.chat.Options().Model == "" {
		return "", errNoModel
	}
	answer, err := s.chat.Ask(ctx, question)
	if err != nil {
		return "", said(s.unconnected(err))
	}
	return answer.Text, nil
}

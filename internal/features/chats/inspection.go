package chats

import (
	"context"
	"errors"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// Inspector can take a snapshot even while a request is in flight.
type Inspector interface {
	Inspect(context.Context, acp.SessionID, model.InspectionQuery) (model.Inspection, error)
}

// InspectSession never wakes an agent or accepts a session path from a client.
func (s *Service) InspectSession(ctx context.Context, id string, q model.InspectionQuery) (model.Inspection, error) {
	c, err := s.find(id)
	if err != nil {
		return model.Inspection{}, err
	}
	c.mu.Lock()
	inspector, ok := c.agent.(Inspector)
	sid := c.sid
	c.mu.Unlock()
	if !ok {
		return model.Inspection{}, errors.New("this chat has no open session to inspect")
	}
	return inspector.Inspect(ctx, acp.SessionID(sid), q)
}

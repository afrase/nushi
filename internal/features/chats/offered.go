package chats

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// Models are the models a chat of agent offers in folder, each value as
// people read it (shownModel), which StartFrom and PickFor take
// (agents_list); none for an agent with no choice of them. A folder's own
// settings can change the list, so it is that of an awake chat there, else of
// a session opened to ask and deleted again, with no message sent. An agent in
// the daemon's process is always asked: that costs nothing, and its list
// changes under an open chat.
func (s *Service) Models(ctx context.Context, agent, folder string) ([]model.ConfigValue, error) {
	if s.resting.Load() {
		return nil, ErrRestarting
	}
	k, err := s.kindOf(agent)
	if err != nil {
		return nil, err
	}
	values := s.awakeModels(k, folder)
	if len(values) == 0 {
		if values, err = s.askModels(ctx, k, folder); err != nil {
			return nil, fmt.Errorf("%w %s: %w", ErrStart, k.Title, err)
		}
	}
	for i, v := range values {
		values[i].Value = shownModel(v.Value)
	}
	return values, nil
}

// awakeModels are the models an awake chat of k in folder offers; nil when
// none can say. A lone one of an agent whose list comes late may be all it
// had at first.
func (s *Service) awakeModels(k *kind, folder string) []model.ConfigValue {
	if k.inProcess() {
		return nil
	}
	for _, c := range s.openChats() {
		c.mu.Lock()
		var values []model.ConfigValue
		if c.kind == k && c.agent != nil && !c.opening && c.record.Folder == folder {
			values = c.optionLocked(modelCategory).Values
		}
		c.mu.Unlock()
		if len(values) > 1 || len(values) == 1 && !k.LateModels {
			return values
		}
	}
	return nil
}

// askModels opens a session of k in folder for its models and takes it back,
// as a start that is refused: nothing of it is registered, stored or told.
func (s *Service) askModels(ctx context.Context, k *kind, folder string) ([]model.ConfigValue, error) {
	if err := checkFolder(folder); err != nil {
		return nil, err
	}
	c := s.newChat(k)
	c.id, c.unlisted = rand.Text(), true
	told := make(chan struct{}, 1)
	c.optionsTold = told
	o, err := c.openSession(ctx, "", folder, byLoad, forkCut{})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.record = model.ChatRecord{ID: c.id, SessionID: o.sid, Agent: k.Name, Folder: folder, Created: time.Now()}
	s.useLocked(c, o)
	c.mu.Unlock()
	defer s.refuseStart(c, o.sid)
	if k.LateModels {
		late := time.NewTimer(s.timing.lateModels())
		defer late.Stop()
		select {
		case <-told:
		case <-late.C: // what it offers is all it does
		case <-o.agent.Done():
			return nil, withWhy(o.agent, acp.ErrClosed)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.optionLocked(modelCategory).Values, nil
}

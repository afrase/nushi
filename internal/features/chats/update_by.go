package chats

import (
	"context"
	"errors"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// An agent stops another chat's turn, and puts a chat on another model or
// effort (chats_update, ADR 0174), as the user does with Stop and in the
// chat's options. PinOne and SetColor are the rest of that tool.

func stoppedByText(f model.FromChat) string { return "Stopped by " + quoted(f.Title) + "." }

// StopBy stops a chat's running turn for the agent of the chat by, and waits
// for the turn's end as Stop does. The turn's notice says who did it, and a
// chat that waits to hear of the turn is told that it failed, unless it is by.
// A chat with no turn to stop is a model.ChatHeldError.
func (s *Service) StopBy(ctx context.Context, chatID string, by model.FromChat) error {
	c, err := s.listed(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	done, err := c.stopByLocked(by)
	c.mu.Unlock()
	if err != nil || done == nil {
		return err
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
	case <-time.After(s.timing.stopGrace()):
	}
	return stays("it was told to stop, and its agent still works")
}

// stopByLocked tells the agent to stop, and gives the running turn's end; nil
// for a turn of the agent's own, which has ended then.
func (c *chat) stopByLocked(by model.FromChat) (<-chan struct{}, error) {
	runs := !c.started.IsZero()
	switch {
	case c.record.Archived:
		return nil, errArchivedAlready
	case c.halting:
		return nil, errGoing
	case c.sessionOpLocked():
		return nil, c.stillHeldLocked()
	case runs && c.stopped:
		return nil, stays("it is stopping already")
	case !runs && !c.ownTurn && !c.waitsLocked():
		return nil, stays("no turn runs there")
	}
	c.logLocked().Info("turn stopped", "by", by.ID)
	if !runs { // such a stop leaves no notice of its own
		c.noticeLocked(model.NoticeCancelled, stoppedByText(by))
		return nil, c.cancelLocked()
	}
	c.endedBy, c.stoppedBy = by.ID, &by
	return c.done, c.cancelLocked()
}

// PickFor puts a chat on the model and the effort named, each "" to leave it,
// for an agent, and gives what it was on. A sleeping chat wakes for it. They are the
// chat's own picks: unlike the user's (configSet), new chats with its agent
// don't start on them. One the agent doesn't offer is a model.PickError. What
// the chat can't take now is a model.ChatHeldError, and nothing waits for it
// (pending.go), as the caller is told and can ask again. The model can have
// changed when the effort was refused.
func (s *Service) PickFor(ctx context.Context, chatID, modelName, effort string) (model.ChatPicks, error) {
	c, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return model.ChatPicks{}, err
	}
	c.mu.Lock()
	o, worked, before := opened{agent: c.agent, sid: c.sid}, !c.started.IsZero() || c.ownTurn, c.picksNowLocked()
	switch {
	case c.sessionOpLocked():
		err = c.stillHeldLocked()
	case c.agent == nil:
		err = stays("its agent couldn't start")
	}
	c.mu.Unlock()
	if err != nil {
		return model.ChatPicks{}, err
	}
	var was model.ChatPicks
	if modelName != "" {
		if err := c.pickFor(ctx, o, modelCategory, modelName, worked); err != nil {
			return was, err
		}
		was.Model = before.Model
	}
	if effort != "" {
		err = c.pickFor(ctx, o, effortCategory, effort, worked)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if effort != "" && err == nil || c.picksNowLocked().Effort != before.Effort { // a model can bring its own
		was.Effort = before.Effort
	}
	return was, err
}

// picksNowLocked is the model and the effort the chat's session is on.
func (c *chat) picksNowLocked() model.ChatPicks {
	return model.ChatPicks{Model: shownModel(c.optionLocked(modelCategory).Current), Effort: c.optionLocked(effortCategory).Current}
}

// pickFor puts session o on the value of category that name names, and keeps
// it as the chat's pick. worked says a turn ran as it was asked: an agent that
// changes nothing in a turn (Freehand) refuses for that, not for the value.
func (c *chat) pickFor(ctx context.Context, o opened, category, name string, worked bool) error {
	id, value, err := c.pickNamed(ctx, o, category, name)
	c.mu.Lock()
	defer c.mu.Unlock()
	if p, ok := errors.AsType[*model.PickError](err); ok && p.Why == model.PickRefused && (worked || c.worksLocked()) {
		if e, ok := errors.AsType[*acp.Error](p.Err); !ok || e.Code != acp.ErrorCodeInvalidParams {
			return stays("its agent doesn't change that while it works")
		}
	}
	if err != nil {
		return err
	}
	c.saveLocked(func(r *model.ChatRecord) { r.Picks = withPick(r.Picks, id, value) })
	return nil
}

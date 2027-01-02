package chats

import (
	"context"
	"errors"
	"time"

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
		if why := c.holdBesideTurnLocked("it"); why != "" { // chats_list may call it working for that
			return nil, stays("no turn runs there, but " + why)
		}
		return nil, stays("no turn runs there")
	}
	c.logLocked().Info("turn stopped", "by", by.ID)
	if !runs { // such a stop leaves no notice of its own
		c.noticeLocked(model.NoticeCancelled, stoppedByText(by))
		c.endedBy = by.ID // whoever hears of the work it was on is told it failed
		err := c.cancelLocked()
		c.endedBy = ""
		return nil, err
	}
	c.endedBy, c.stoppedBy = by.ID, &by
	return c.done, c.cancelLocked()
}

// PickFor puts a chat on the model and the effort named, each "" to leave it,
// for an agent, and gives what it was on. A sleeping chat wakes for it. They are the
// chat's own picks: unlike the user's (configSet), new chats with its agent
// don't start on them. One the agent doesn't offer is a model.PickError, and what
// keeps the chat from being asked a model.ChatHeldError. One the agent refuses
// because it works waits for that to end, as the user's does (pending.go). The
// model can have changed when the effort was refused.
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
		if was.Later, err = c.pickFor(ctx, o, modelCategory, modelName, worked); err != nil {
			return was, err
		}
		was.Model = before.Model
	}
	if effort != "" {
		var later bool
		later, err = c.pickFor(ctx, o, effortCategory, effort, worked)
		was.Later = was.Later || later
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
// it as the chat's pick. worked says a turn ran as it was asked: later says the
// agent refused for that, so the pick waits.
func (c *chat) pickFor(ctx context.Context, o opened, category, name string, worked bool) (later bool, err error) {
	id, value, err := c.pickNamed(ctx, o, category, askedPick{name: name})
	if p, ok := errors.AsType[*model.PickError](err); ok && p.Why == model.PickRefused &&
		c.waitsOnRefusal(id, pendingChange{value: value, chatOnly: true}, worked, p.Err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	c.picked(id, value)
	return false, nil
}

// picked keeps option id's value, now set, as the chat's own pick, in place of
// one that waited.
func (c *chat) picked(id, value string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.pending[id]; ok {
		delete(c.pending, id)
		c.configChangedLocked()
	}
	c.saveLocked(func(r *model.ChatRecord) { r.Picks = withPick(r.Picks, id, value) })
}

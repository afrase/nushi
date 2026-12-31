package chats

import (
	"context"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// takeBack takes the stopped message itemID out of the agent's history in
// place, where the agent can (TakeBacker; ADR 0044's second amendment of
// 2026-12-09): the session keeps its id and what it runs in the background
// goes on, and the transcript is cut before the message as a rewind cuts
// it, but for the steps of subagents, which run on in sessions of their
// own (claude's subagents keep their own transcripts) and stay. No
// Earlier session, no notice. A message that never got to an agent in the
// daemon's process is taken out of the queue instead. A Rewinder goes back to
// before the message as for a Rewind, also for one steered into a turn, and
// the transcript follows from its history, with the line that undoes it.
// taken false: the message is still in the
// agent's history, and Stop goes on as for an agent without it; gone: the
// message left the chat meanwhile. The chat is busy rewinding meanwhile,
// so no message goes to the agent before its history is cut.
func (c *chat) takeBack(ctx context.Context, itemID string) (taken, gone bool) {
	c.mu.Lock()
	i := c.indexLocked(itemID)
	switch {
	case i < 0:
		_, _, err := c.unqueueLocked(itemID) // where one the agent never had waits (requeueLocked)
		c.tellEndedLocked()
		c.mu.Unlock()
		return err == nil, err != nil
	case c.rewindsInPlace():
		c.mu.Unlock()
		_, err := c.rewindInPlace(ctx, itemID)
		return err == nil, false // logged
	case c.kind.takeBacker == nil || c.agent == nil || c.parent != nil || c.items[i].Steered || c.busyLocked():
		c.mu.Unlock()
		return false, false
	}
	agent, sid, log := c.agent, c.sid, c.logLocked()
	c.beginOpLocked(opRewind)
	c.statusChangedLocked()
	c.mu.Unlock()
	// The agent cuts its history whether or not the caller waits: its
	// answer must reach the chat.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	ok, why, err := c.kind.takeBacker.TakeBack(ctx, agent.Call, sid)
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.endOpLocked() // after the cut: a queued message goes once it's made
	switch {
	case err != nil:
		log.Info("message not taken back in place", "err", err)
		return false, false
	case !ok:
		log.Info("message not taken back in place", "why", why)
		return false, false
	}
	log.Info("message taken back in place", "item", itemID)
	if i = c.indexLocked(itemID); i < 0 { // reloaded meanwhile: the agent's history has it no more either
		return true, false
	}
	c.cutKeepingSubagentsLocked(i)
	return true, false
}

// cutKeepingSubagentsLocked cuts the transcript, and its copy, back to just
// before its item i, a user message the agent took out of its history in
// place: the subagents' steps after it stay, at the end.
func (c *chat) cutKeepingSubagentsLocked(i int) {
	var kept []model.Item
	for _, it := range c.items[i+1:] {
		if it.Parent != "" {
			kept = append(kept, it)
		}
	}
	first := !slices.ContainsFunc(c.items[:i], func(it model.Item) bool { return it.Kind == model.UserMessage })
	c.emitLocked(model.Event{ChatID: c.id, Cut: c.items[i].ID})
	cut := copyCut(c.items[i:])
	related := c.rewoundLocked(c.items[:i])
	c.items = slices.Clip(c.items[:i])
	c.cutCopyLocked(cut)
	for _, it := range kept {
		c.items = append(c.items, it)
		c.emitLocked(model.Event{ChatID: c.id, Item: &it})
	}
	c.copyLocked(true)
	if first {
		c.dropTitleLocked()
	}
	c.saveLocked(func(s *model.ChatRecord) {
		if first { // a chat without messages again
			s.Title, s.GeneratedTitle, s.HasMessages = "", "", false
		}
		s.Pins = pinsIn(s.Pins, c.items) // a message cut takes its pin
		s.RelatedWorktrees = related
	})
}

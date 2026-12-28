package chats

import (
	"context"
	"errors"
	"slices"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// deliverLocked hands the queue to the agent at its chance: while a turn
// runs, into the turn when the agent can be steered; when the chat is
// idle, the first message as the next prompt. A turn the user stopped
// takes nothing more: its end holds the queue (run), and a tool call the
// stop fails would otherwise steer the next message into it.
// An option change that waits goes first (pending.go), and while one
// waits for the turn's end (pendingAtTurnEndLocked) the queue isn't
// steered into it: a message queued after the change goes with it.
func (c *chat) deliverLocked() {
	if c.pendingChanceLocked() {
		return // delivers once the changes are made
	}
	switch {
	case len(c.queue) == 0 || c.steering:
	case c.mayStartLocked():
		c.sendQueuedLocked(0)
		if c.kind.SteerAtOnce {
			c.deliverLocked() // the rest goes into that turn
		}
	case c.held && !c.busyLocked() && c.firstScheduledLocked() >= 0 && c.mayDeliverHeldLocked():
		c.sendQueuedLocked(c.firstScheduledLocked()) // a schedule's goes past a held queue
	case c.mayDeliverLocked() && c.steer && !c.pendingAtTurnEndLocked() && !c.started.IsZero() && !c.stopped && !c.steerFailed && c.steerableLocked() >= 0:
		c.steering = true
		go c.steerQueue(c.agent, acp.SessionID(c.sid))
	}
}

// holdAfterTurnLocked holds the queue as a turn has ended, or lets it go; back is a
// message that another took up, so no turn ran, and held a queue that the
// turn's run leaves held.
//
// A stopped or failed turn holds the queue until the next one ends: one
// the user stopped even when the agent ended it as the stop came. A
// schedule's turn leaves a held queue held, and so does a command the
// agent ran itself (Claude's /compact, /autocompact from the Context
// card), which counts no tokens: it isn't the user going on. Its
// prompt says it is one: an agent on a server that reports no tokens
// (Pi's or Ante's, which answer a zero count) counts none for a
// message either. One that the daemon asks for (compact.go) counts
// them, and is no message all the same. What leaves the queue held leaves
// the user's stop standing too (userStopped).
func (c *chat) holdAfterTurnLocked(end model.TurnEnd, back, held bool, used *acp.Usage) {
	held = held || c.heldBefore && (c.compacting || c.commandTurn && used != nil && noTokens(used))
	c.held = end != model.TurnDone && !back || held
	c.userStopped = end == model.TurnStopped && !back && c.stoppedBy == nil || held && c.userStopped
}

// ownPromptLocked says m, of the queue, is never steered but starts a turn of
// its own: a schedule's, or one of the user's that makes the chat shorter.
// Another chat's goes as text, whatever it says.
func (c *chat) ownPromptLocked(m model.Message) bool {
	if r := c.runs[m.ID]; r != nil {
		return r.scheduled()
	}
	_, compacts := c.compactsLocked(m)
	return compacts
}

// mayStartLocked says the queue's next message may start a turn now: the
// chat is idle, and the queue may go to its agent (mayDeliverLocked).
func (c *chat) mayStartLocked() bool { return !c.busyLocked() && c.mayDeliverLocked() }

// mayDeliverLocked says the queue may go to the chat's agent at all: it
// has one that isn't being stopped, the queue isn't held after a stopped
// or failed turn, and no Send now is on its way, which goes first.
func (c *chat) mayDeliverLocked() bool {
	return !c.held && c.mayDeliverHeldLocked()
}

// mayDeliverHeldLocked is mayDeliverLocked but for a held queue: what a
// schedule's message, never held, goes by.
func (c *chat) mayDeliverHeldLocked() bool {
	return c.agent != nil && !c.stopping && !c.halting && c.sendingNow == 0 && !c.elsewhere
}

// imagesTakenLocked is a queued message as it goes to the agent: without
// its images, said so, when the agent takes none. Whether it does is known
// only once the chat has its agent, so a message queued while the chat
// reopened is checked as it goes, not as it was queued.
func (c *chat) imagesTakenLocked(m model.Message) model.Message {
	if len(m.Images) == 0 || c.canImage {
		return m
	}
	c.noticeLocked(model.NoticeError, "The agent doesn't take images: your queued message went without them.")
	m.Images = nil
	return m
}

// unsteerLocked marks the message id, added as steered, as the prompt of
// the turn it now starts instead.
func (c *chat) unsteerLocked(id string) {
	if i := c.indexLocked(id); i >= 0 {
		c.items[i].Steered = false
		c.publishLocked(c.items[i])
	}
}

// steerQueue hands the queue's messages to the running turn one at a time,
// in order; it is the chat's only steering worker while it runs. A message
// the agent doesn't take because the turn has just ended starts the next
// turn, unless the turn was stopped: then it goes back to the queue. A
// Stop while a message is out ends the hand-off there: the rest waits.
//
//nolint:contextcheck // a queued message is steered in after the request that queued it
func (c *chat) steerQueue(agent Agent, sid acp.SessionID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	over := false // the hand-off is, and what goes next may have begun another
	end := func() {
		if !over {
			c.steering, over = false, true
		}
	}
	defer func() {
		end()
		c.tellEndedLocked() // a turn that ended while a message was out (from_chat.go)
	}()
	// The hand-off stops before what is never steered (ownPromptLocked).
	for c.agent == agent && !c.stopping && !c.halting && !c.stopped && !c.started.IsZero() {
		at := c.steerableLocked()
		if at < 0 {
			break
		}
		m := c.imagesTakenLocked(c.queue[at])
		c.queue = slices.Delete(c.queue, at, at+1)
		r := c.runs[m.ID] // another chat's (steered_run.go)
		delete(c.runs, m.ID)
		c.queueChangedLocked()
		it := c.userItem(&m)
		it.Steered = true
		first := "" // the turn's own message
		if c.turnFrom < len(c.items) {
			first = c.items[c.turnFrom].ID
		}
		blocks := c.markRunLocked(&it, m, r)
		id, sent, done := c.addLocked(it), c.sent, c.done
		ctx, back := context.WithCancel(context.Background())
		c.steered.out, c.steered.back = r, back
		// The agent's updates may come before its answer: not under the lock.
		c.mu.Unlock()
		if c.kind.SteerAtOnce {
			<-sent // the turn's own prompt goes first
		}
		taken, err := agent.Steer(ctx, sid, blocks)
		asked := ctx.Err() != nil // for it back (callBackLocked)
		back()
		c.mu.Lock()
		c.steered.out, c.steered.back = nil, nil
		switch {
		case taken:
			c.steeredLocked(r, done)
			continue
		case c.indexLocked(id) < 0:
			return // taken back (Stop) meanwhile: it is in the box
		case err == nil && c.agent == agent && !c.stopped && c.mayStartLocked():
			c.unsteerLocked(id) // the turn ended meanwhile: this starts the next
			c.startRunLocked(blocks, r)
			return
		}
		c.unsendLocked(id)
		// A steer the agent refused waits, as a queued message does, for
		// the turn's end, and goes as the next prompt: no notice, since
		// it isn't lost, and a prompt the agent can't take says why as its
		// turn fails. The turn's later tool ends don't try again.
		if err != nil && !asked {
			c.steerFailed = true
			c.logLocked().Warn("steer failed: the message waits for the turn's end", "err", err)
		}
		if len(c.queue) > 0 && c.queue[0].ID == first { // it is back too (requeueLocked), and was sent before m
			at++
		}
		if c.requeueRunLocked(m.ID, r) {
			c.queue = slices.Insert(c.queue, min(at, len(c.queue)), m)
			c.queueChangedLocked()
		}
		if asked || !c.busyLocked() { // the turn ended meanwhile: the queue, a message sent since among it, goes as the next prompt unless it is held
			end()
			c.deliverLocked()
		}
		return
	}
	// The turn ended while a message was out: its end found this worker
	// running and delivered nothing, so the rest goes as the next prompt.
	// Not in the defer: the failed hand-off above puts its message back,
	// and that waits for the next chance.
	end()
	if !c.busyLocked() {
		c.deliverLocked()
	}
}

// unsendLocked takes a message the agent never got out of the transcript,
// wherever it is: what came after it stays, and the running turn's first
// item (turnFrom) stays its first, an item gone before it counted.
func (c *chat) unsendLocked(id string) {
	if i := c.indexLocked(id); i >= 0 {
		c.dropCopyLocked(c.items[i])
		c.items = slices.Delete(c.items, i, i+1)
		if i < c.turnFrom {
			c.turnFrom--
		}
		c.emitLocked(model.Event{ChatID: c.id, Dropped: id})
		c.unpinGoneLocked()
	}
}

// Unqueue takes a message out of the chat's queue and returns it, before
// the agent gets it.
func (s *Service) Unqueue(chatID, id string) (model.Message, error) {
	c, err := s.lookup(chatID) // a side chat's too
	if err != nil {
		return model.Message{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m, _, err := c.unqueueLocked(id)
	if err == nil {
		c.tellEndedLocked() // the chat may have settled with it gone (from_chat.go)
	}
	return m, err
}

// unqueueLocked takes message id out of the queue: it and where it was.
func (c *chat) unqueueLocked(id string) (model.Message, int, error) {
	i := slices.IndexFunc(c.queue, func(m model.Message) bool { return m.ID == id })
	if i < 0 {
		return model.Message{}, 0, errors.New("the agent has it already")
	}
	m := c.queue[i]
	c.queue = slices.Delete(c.queue, i, i+1)
	c.unqueuedLocked(id)
	c.queueChangedLocked()
	return m, i, nil
}

// SendQueuedNow sends a message of the chat's queue at once, as Prompt's
// SendNow does (the running turn stops first), in one call: if the send
// fails or ctx ends first (the app went while the agent wound its turn
// down), the message goes back to its place in the queue, so no failure
// loses it. Another chat's message goes as that chat's still, its mark
// and note kept (ADR 0170); a schedule's goes as the user's.
func (s *Service) SendQueuedNow(ctx context.Context, chatID, id string) error {
	c, m, at, r, err := s.takeToSend(chatID, id)
	if err != nil {
		return err
	}
	return s.sendTaken(ctx, c, m, at, r)
}

// takeToSend takes a message out of the chat's queue for SendQueuedNow,
// with its run when another chat sent it, and counts it as a Send now on
// its way (sendingNow) in the same hold: till sendTaken has sent it, the
// chat isn't quiet, so a restart can't begin (Rest) and refuse it into a
// queue that dies with the daemon, and the queue starts nothing ahead of
// it.
func (s *Service) takeToSend(chatID, id string) (*chat, model.Message, int, *promptRun, error) {
	c, err := s.lookup(chatID) // a side chat's too
	if err != nil {
		return nil, model.Message{}, 0, nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.runs[id]
	if r != nil && !r.scheduled() {
		delete(c.runs, id) // kept, not finished: it goes now
	} else {
		r = nil
	}
	m, at, err := c.unqueueLocked(id)
	if err == nil {
		c.sendingNow++
	}
	return c, m, at, r, err
}

// sendTaken sends m, which takeToSend took from the queue's place at, as
// r's when it has one, and ends its count: the queue goes on, with m
// back in its place if it didn't go.
func (s *Service) sendTaken(ctx context.Context, c *chat, m model.Message, at int, r *promptRun) error {
	send := m
	send.ID = "" // a new message, as the box's
	var err error
	if r != nil {
		_, err = s.promptAs(ctx, c.id, send, SendNow, r)
	} else {
		err = s.Prompt(ctx, c.id, send, SendNow)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sendingNow--
	if err != nil {
		c.queue = slices.Insert(c.queue, min(at, len(c.queue)), m)
		if r != nil {
			if c.runs == nil {
				c.runs = map[string]*promptRun{}
			}
			c.runs[m.ID] = r
		}
		c.queueChangedLocked()
	}
	if !c.busyLocked() {
		c.deliverLocked()
	}
	return err
}

func (c *chat) queueChangedLocked() {
	q := slices.Clone(c.queue)
	c.emitLocked(model.Event{ChatID: c.id, Queue: &q})
}

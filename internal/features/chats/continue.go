package chats

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// errNoContinue refuses a Continue without a message to an agent that needs
// one: the app sends it "Continue." instead.
var errNoContinue = errors.New("the agent goes on only with a message")

// Continue goes on after the chat's last turn, which failed or was cut off,
// with no new message (Continuer). A last message that never got into the
// agent's history is sent again instead, where it is.
func (s *Service) Continue(ctx context.Context, chatID string) error {
	c, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := s.refusesLocked(c); err != nil {
		return err
	}
	switch {
	case !c.kind.Continues:
		return errNoContinue
	case c.busyLocked() || c.ownTurn:
		return errors.New(c.stillLocked())
	case c.agent == nil:
		return errors.New("the agent isn't running")
	case c.elsewhere:
		return errors.New("another program is working in the chat")
	}
	if c.unsent != "" && c.indexLocked(c.unsent) >= 0 {
		failed := ""
		if last := c.items[len(c.items)-1]; last.Status == model.NoticeTurnFailed {
			failed = last.ID
		}
		c.againLocked(c.unsent, failed)
		return nil
	}
	c.startLocked(nil)
	c.turnFrom = len(c.items) // what the agent does next
	return nil
}

// neverBegan says the agent never had what a turn was to start with: err is
// the turn's, and went says that it was handed over.
func neverBegan(err error, went bool) bool {
	_, unsent := errors.AsType[Unsent](err)
	return !went || unsent
}

// unsentLocked keeps the turn's message as unsent when the turn never began.
func (c *chat) unsentLocked(never bool) {
	c.unsent = ""
	if never {
		if it := c.turnMessageLocked(); it != nil {
			c.unsent = it.ID
			if c.rewindsInPlace() {
				it.Rewindable = false // its history has no such message
				c.publishLocked(*it)
			}
		}
	}
}

// turnMessageLocked is the message that the turn began with. A turn without
// one (a compaction, a Continue) has nil, also when a message steered into it
// is the first of its items: that one is steerQueue's.
func (c *chat) turnMessageLocked() *model.Item {
	if c.turnFrom < len(c.items) && c.items[c.turnFrom].Kind == model.UserMessage && !c.items[c.turnFrom].Steered {
		return &c.items[c.turnFrom]
	}
	return nil
}

// takenByOtherLocked takes the message of a turn that didn't begin back to
// the front of the queue when err says another program works in the
// session. It goes once that one is done, which is looked at while it
// waits; a notice says so, once. A schedule's run, or another chat's
// message, fails instead: who sent it waits for its end.
func (c *chat) takenByOtherLocked(err error) bool {
	in, ok := errors.AsType[InUse](err)
	if !ok {
		return false
	}
	free, ok := c.agent.(Freer)
	if !ok {
		return false
	}
	if !c.requeueLocked() {
		return false
	}
	program, command := in.InUse()
	text := program + " is working in this chat. Your message goes once it is done."
	if command != "" {
		text = fmt.Sprintf("%s left a command running in this chat (%s). Your message goes once it has ended.", program, command)
	}
	if n := len(c.items); n == 0 || c.items[n-1].Text != text {
		c.noticeLocked(model.NoticeAgent, text)
	}
	c.elsewhere = true
	agent, sid := c.agent, acp.SessionID(c.sid)
	if !c.svc.later(func() { c.waitFree(c.svc.ctx, agent, free, sid) }) {
		c.elsewhere = false
	}
	return true
}

// requeueLocked takes the message of the turn that ended, which the agent
// never had, back to the front of the queue. A run's stays, as who sent it
// waits for its end, and so does one whose images can't be read back.
func (c *chat) requeueLocked() bool {
	own := c.turnMessageLocked()
	if c.turnRun != nil || own == nil {
		return false
	}
	it := *own
	m := messageOf(it)
	m.ID = it.ID
	var err error
	if m.Images, err = c.imagesWithBytes(m.Images); err != nil {
		c.logLocked().Warn("a message the agent never had not queued again", "err", err)
		return false
	}
	c.unsendLocked(it.ID)
	c.queue = slices.Insert(c.queue, 0, m)
	c.queueChangedLocked()
	return true
}

// stoppedUnsentLocked says a Stop ended the turn before the agent had its
// message (err): it is no failure, and the message waits in the held queue,
// as one steered into a stopped turn does (steerQueue).
func (c *chat) stoppedUnsentLocked(err error) bool {
	if _, unsent := errors.AsType[Unsent](err); !unsent || !c.stopped {
		return false
	}
	c.requeueLocked()
	return true
}

// waitFree delivers the queue once no other program works in the session.
// It gives up when the chat lets go of agent, or nothing waits.
func (c *chat) waitFree(ctx context.Context, agent Agent, free Freer, sid acp.SessionID) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(c.svc.timing.freePoll()):
		}
		c.mu.Lock()
		waits := c.agent == agent && len(c.queue) > 0
		c.mu.Unlock()
		if waits {
			if _, busy := errors.AsType[InUse](free.Free(ctx, sid)); busy {
				continue
			}
		}
		c.mu.Lock()
		c.elsewhere = false
		c.deliverLocked()
		c.mu.Unlock()
		return
	}
}

package chats

import (
	"context"
	"errors"
	"slices"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// The limits of the account an agent is signed in to are no chat's, but
// only a chat's agent can say them (ADR 0183). What it says by itself goes
// to the meter at once; and the meter asks an awake chat's agent for them
// (LimitsFromChat), or a process of the agent's own (LimitsAlone).

// limitsInLocked takes the account's limits an update's _meta carries.
func (c *chat) limitsInLocked(meta Meta) {
	if u := c.kind.usageReader; u != nil && len(meta) > 0 {
		if r, ok := u.Limits(meta); ok {
			c.applyLocked(model.LimitsTold{Report: r})
		}
	}
}

// limitsToldLocked passes on what the agent said of its account's limits.
func (c *chat) limitsToldLocked(r model.LimitsReport) {
	if m := c.svc.meter; m != nil {
		r.Agent, r.Since = c.kind.Name, c.agentBegan
		m.Limits(r)
	}
}

// LimitsAgents are the agents that can be asked for their account's limits
// and are installed, in the app's order.
func (s *Service) LimitsAgents() []string {
	var out []string
	for _, k := range s.kinds {
		if k.limitsAsker != nil && k.ready() == nil {
			out = append(out, k.Name)
		}
	}
	return out
}

// limitsTries is how many chats' agents are asked before their word is
// taken that there is nothing to say.
const limitsTries = 3

// errNotFree says a chat's agent can't be asked now.
var errNotFree = errors.New("the agent isn't free to be asked")

// LimitsFromChat returns what asks one of agent's chats for the account's
// limits, or nil when none is awake and free: no chat is woken for it, and
// none held up. awake says one is, if only at work. The one whose agent
// started last is asked, as it has the latest login, and its word counts
// when that is that nobody is signed in: an older one may go on with the
// login before. One project's chats can have an API key of their own and no
// limits, and a chat may go to sleep meanwhile, so then the next is asked.
func (s *Service) LimitsFromChat(agent string) (ask func(context.Context) (model.LimitsReport, error), awake bool) {
	type found struct {
		c     *chat
		began time.Time
	}
	var free []found
	for _, c := range s.openChats() {
		if c.kind.Name != agent {
			continue
		}
		c.mu.Lock()
		awake = awake || c.agent != nil
		if c.freeForLimitsLocked() {
			free = append(free, found{c, c.agentBegan})
		}
		c.mu.Unlock()
	}
	if len(free) == 0 {
		return nil, awake
	}
	slices.SortFunc(free, func(a, b found) int { return b.began.Compare(a.began) })
	free = free[:min(len(free), limitsTries)]
	return func(ctx context.Context) (model.LimitsReport, error) {
		refused, failed := model.LimitsReport{}, errNotFree
		for _, f := range free {
			switch r, err := f.c.askLimits(ctx); {
			case errors.Is(err, errNotFree), errors.Is(err, acp.ErrClosed):
				failed = err
			case err != nil: // the account's service failed: it would again
				return r, err
			case r.State == model.LimitsRead, r.State == model.LimitsSignedOut:
				return r, nil
			case refused.State == model.LimitsUnread:
				refused = r
			}
		}
		if refused.State != model.LimitsUnread {
			return refused, nil
		}
		return refused, failed
	}, true
}

// freeForLimitsLocked says the chat's agent can be asked for its account's
// limits: it is up, and between turns unless it answers beside them.
func (c *chat) freeForLimitsLocked() bool {
	return c.kind.limitsAsker != nil && c.agent != nil && c.parent == nil && !c.opening && !c.reapplying && !c.stopping && !c.halting &&
		(c.kind.LimitsInTurn || !c.worksLocked() && !c.waitsLocked())
}

// askLimits asks the chat's agent for its account's limits. It leaves no
// trace in the chat, which may go to sleep as if nobody had asked.
func (c *chat) askLimits(ctx context.Context) (model.LimitsReport, error) {
	c.mu.Lock()
	free, agent, sid, began := c.freeForLimitsLocked(), c.agent, c.sid, c.agentBegan
	c.mu.Unlock()
	if !free {
		return model.LimitsReport{}, errNotFree
	}
	r, err := c.kind.limitsAsker.AccountLimits(ctx, agent.Call, sid)
	if e, ok := errors.AsType[*acp.Error](err); ok && e.Code == acp.ErrorCodeMethodNotFound {
		r, err = model.LimitsReport{State: model.LimitsUnsupported}, nil // an older adapter
	}
	r.Agent, r.Since = c.kind.Name, began
	return r, err
}

// LimitsAlone returns what asks a process of agent's own, started for that
// alone, or nil for an agent that only a chat's process can speak for.
func (s *Service) LimitsAlone(agent string) func(context.Context) (model.LimitsReport, error) {
	k, err := s.kindOf(agent)
	if err != nil || k.limitsLoner == nil || k.Run == nil {
		return nil
	}
	return func(ctx context.Context) (model.LimitsReport, error) {
		run, err := k.Run()
		if err != nil {
			return model.LimitsReport{}, err
		}
		began := time.Now()
		r, err := k.limitsLoner.LimitsAlone(ctx, run)
		r.Agent, r.Since = k.Name, began
		return r, err
	}
}

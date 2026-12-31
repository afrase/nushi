package chats

import "github.com/afrase/nushi/internal/model"

// The limits of the account an agent is signed in to are no chat's, but
// only a chat's agent can say them (ADR 0183). What it says by itself goes
// to the meter at once.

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

package chats

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// Meter takes what each turn used and the account limits agents report
// (internal/features/usage, ADR 0136). Neither call may wait: they are made
// under the chat's lock.
type Meter interface {
	Turn(model.TurnUsage)
	Limits(agent string, limits []model.Limit)
}

// Prices shares the public model catalog across agents. RefreshPrices
// may read the disk or network. Estimate uses only a snapshot in memory
// under the chat lock. It must respect the user's current opt-out.
type Prices interface {
	RefreshPrices(ctx context.Context)
	Estimate(model string, input, output, cacheRead, cacheWrite int64) (usd float64, ok bool)
}

// UsePrices sets the shared catalog at startup, before Run.
func (s *Service) UsePrices(p Prices) { s.prices = p }

// beginUsageLocked leaves the last amounts on display. Only a cost
// reported for this turn, including zero, rules out a new estimate.
func (c *chat) beginUsageLocked() {
	c.turnReported, c.turnEstimate = false, nil
	if p := c.svc.prices; p != nil && !c.kind.PricesRequests {
		c.svc.later(func() { p.RefreshPrices(c.svc.ctx) })
	}
}

// usageTold is what a usage report says, and its _meta: what the session
// had cost before the turn (a bridge of Nushi's), the model, and the
// account's limits.
func (k *kind) usageTold(u *acp.UsageUpdate) model.UsageTold {
	e := model.UsageTold{Used: int64(u.Used), Size: int64(u.Size)} //nolint:gosec // token counts, far below the limits
	if u.Cost != nil {
		e.Costed, e.Cost, e.Currency = true, u.Cost.Amount, u.Cost.Currency
	}
	if cost, ok := model.SpentBefore(u.Meta); ok {
		e.Before = &cost
	}
	if k.usageReader != nil && len(u.Meta) > 0 {
		e.Model, e.Limits = k.usageReader.UsageModel(u.Meta), k.usageReader.Limits(u.Meta)
	}
	return e
}

// usageToldLocked takes a usage report; the account's limits go to the
// meter at once.
func (c *chat) usageToldLocked(e model.UsageTold) {
	// Between turns the agent's items have settled. During one of
	// Nushi's, which ends with the prompt's answer, a model call's.
	c.copyLocked(c.started.IsZero())
	c.usage.Used, c.usage.Size = e.Used, e.Size
	if c.kind.PricesRequests {
		c.usage.Estimate, c.turnEstimate = e.Estimate, e.TurnEstimate
	}
	if e.Costed {
		c.usage.Cost, c.usage.Currency = e.Cost, e.Currency
		c.costed = true
		c.turnReported = !c.kind.PricesRequests || e.TurnReported
	}
	if e.Before != nil {
		c.spentBefore = e.Before
	}
	if e.Model != "" {
		c.usageModel = e.Model
	}
	if len(e.Limits) > 0 && c.svc.meter != nil {
		now := time.Now()
		for i := range e.Limits {
			e.Limits[i].Seen = now
		}
		c.svc.meter.Limits(c.kind.Name, e.Limits)
	}
	c.usageChangedLocked()
}

// turnUsageLocked keeps the last turn's tokens.
func (c *chat) turnUsageLocked(input, output, cacheRead, cacheWrite int64) {
	c.usage.Input, c.usage.Output, c.usage.CachedRead, c.usage.CachedWrite = input, output, cacheRead, cacheWrite
	// These are already normalized: cache reads and writes are not in
	// input, and reasoning is part of output. Price only this turn.
	if p := c.svc.prices; p != nil && !c.kind.PricesRequests && !c.turnReported {
		if usd, ok := p.Estimate(c.modelLocked(), input, output, cacheRead, cacheWrite); ok {
			c.turnEstimate = &usd
			c.usage.Estimate = model.AddEstimate(c.usage.Estimate, usd)
		}
	}
	c.usageChangedLocked()
}

// meterLocked tells the meter a turn ended: its tokens, from the prompt's
// answer (nil when there's none: a turn of the agent's own, or the end of
// a held turn's work), and the session's cost as the agent last reported
// it. A side chat's turns count toward its chat.
func (c *chat) meterLocked(end model.UsageEnd, u *acp.Usage) {
	estimate := c.turnEstimate
	c.turnEstimate = nil
	m := c.svc.meter
	if m == nil {
		return
	}
	t := model.TurnUsage{At: time.Now(), Chat: c.id, Meter: c.id, From: c.costFrom, Began: c.record.Created, Agent: c.kind.Name,
		Model: c.modelLocked(), Folder: c.record.ProjectFolder(), End: end, Total: c.usage.Cost, Currency: c.usage.Currency, Costed: c.costed, Before: c.spentBefore, Estimate: estimate}
	if c.parent != nil {
		t.Chat, t.Side, t.Folder = c.parent.id, true, c.project
	}
	// A context-only update can still carry forward the last reported
	// session total. Don't present it as a zero price for new tokens.
	if c.kind.PricesRequests || u != nil && !noTokens(u) {
		t.Costed = c.turnReported
	}
	if u != nil {
		t.Input, t.Output = int64(u.InputTokens), int64(u.OutputTokens) //nolint:gosec // token counts, far below the limits
		t.CacheRead, t.CacheWrite = tokens(u.CachedReadTokens), tokens(u.CachedWriteTokens)
	}
	m.Turn(t)
}

// modelLocked is the model the chat's turns run on: what the agent's usage
// last named, else the chat's model option's value; "" when neither says.
func (c *chat) modelLocked() string {
	if c.usageModel != "" {
		return c.usageModel
	}
	for _, o := range c.config {
		if o.Category == "model" {
			return o.Current
		}
	}
	return ""
}

// promptUsage is a turn's tokens from the prompt's answer, or, of a turn
// that failed, from its error (failedUsage); nil when neither says. Its input is without the cache's tokens, whoever
// the agent: one whose input takes them in (HarnessInfo.CacheInInput,
// Ante) has them taken out, so the chat and the Usage page count input
// and output with the cache apart, and never the cache twice (ADR 0136).
// An input that couldn't hold its cache is left as it is: the same rule
// as the database's repair of the rows kept before.
func (k *kind) promptUsage(resp *acp.PromptResponse, err error) *acp.Usage {
	said := failedUsage(err)
	if err == nil && resp != nil {
		said = resp.Usage
	}
	if said == nil || !k.CacheInInput {
		return said
	}
	u := *said
	var cache uint64
	for _, n := range []*uint64{u.CachedReadTokens, u.CachedWriteTokens} {
		if n != nil {
			cache += *n
		}
	}
	if cache > 0 && u.InputTokens >= cache {
		u.InputTokens -= cache
	}
	return &u
}

// failedUsage is the tokens a failed turn used, from its error's
// data.usage, where codex-acp-go puts them: ACP has no place for them, as
// a prompt that fails has no answer. nil when the error says none.
func failedUsage(err error) *acp.Usage {
	e, ok := errors.AsType[*acp.Error](err)
	if !ok {
		return nil
	}
	var d struct {
		Usage *acp.Usage `json:"usage"`
	}
	if json.Unmarshal(e.Data, &d) != nil {
		return nil
	}
	return d.Usage
}

package chats

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// The model and the effort a new chat is asked to start on
// (StartOptions.Model and Effort; chat_new, ADR 0170's amendment of
// 2026-12-22). Nushi knows what an agent offers only once a session of it
// is open, so they are looked up there, before the chat is registered
// (chat.unlisted): one the agent doesn't offer or take ends the start with
// a model.PickError, and nobody ever saw the chat. Unlike a remembered
// pick (applyPicks), one asked for is never dropped for another.

// The categories ACP gives the model's and the effort's options, whose
// ids differ by agent ("effort", "thinking", "reasoning_effort").
const (
	modelCategory  = "model"
	effortCategory = "thought_level"
)

// lateModels is how long a start waits for the models of an agent whose
// list may come after its session opens (model.HarnessInfo.LateModels).
const lateModels = 6 * time.Second

// shownModel is a model option's value as people read it: Ante's joins
// the provider and the model with a unit separator, shown as a slash.
func shownModel(value string) string { return strings.ReplaceAll(value, "\x1f", "/") }

// categoryIndex is the index of the first option of category in opts, or
// -1.
func categoryIndex(opts []model.ConfigOption, category string) int {
	return slices.IndexFunc(opts, func(o model.ConfigOption) bool { return o.Category == category })
}

// optionLocked is the chat's option of category, a copy; its ID is ""
// when the agent has none.
func (c *chat) optionLocked(category string) model.ConfigOption {
	i := categoryIndex(c.config, category)
	if i < 0 {
		return model.ConfigOption{}
	}
	o := c.config[i]
	o.Values = slices.Clone(o.Values)
	return o
}

// named are the values name names: the one that is name exactly, else
// those that are it in any case, as the agent has them or as shown
// (shownModel), else those shown under that name. More than one is an
// ambiguous name; part of a name names nothing.
func named(values []model.ConfigValue, name string) []model.ConfigValue {
	var byValue, byName []model.ConfigValue
	add := func(to []model.ConfigValue, v model.ConfigValue) []model.ConfigValue {
		if slices.ContainsFunc(to, func(have model.ConfigValue) bool { return have.Value == v.Value }) {
			return to // listed twice, in two groups
		}
		return append(to, v)
	}
	for _, v := range values {
		switch {
		case v.Value == name:
			return []model.ConfigValue{v}
		case strings.EqualFold(v.Value, name), strings.EqualFold(shownModel(v.Value), name):
			byValue = add(byValue, v)
		case strings.EqualFold(strings.TrimSpace(v.Name), name):
			byName = add(byName, v)
		}
	}
	if len(byValue) > 0 {
		return byValue
	}
	return byName
}

// askedPick pairs a model or effort with its matching rule. Drafts require
// an exact match on ConfigValue.Value. Other callers use named (ADR 0170).
type askedPick struct {
	name  string
	exact bool
}

// in returns matching choices. An exact value needs only one match, even
// when the agent lists it in several groups.
func (p askedPick) in(values []model.ConfigValue) []model.ConfigValue {
	if !p.exact {
		return named(values, p.name)
	}
	i := slices.IndexFunc(values, func(v model.ConfigValue) bool { return v.Value == p.name })
	if i < 0 {
		return nil
	}
	return values[i : i+1]
}

// initialModel mirrors pickAsked and applyPicks. Leave ambiguous names and
// stale picks unset so the usual validation can reject or drop them.
func (c *chat) initialModel(values []model.ConfigValue) string {
	c.mu.Lock()
	asked, saved := c.askedModel, c.record.Picks[modelPick]
	c.mu.Unlock()
	if asked.name != "" {
		if found := asked.in(values); len(found) == 1 {
			return found[0].Value
		}
	} else if slices.ContainsFunc(values, func(v model.ConfigValue) bool { return v.Value == saved }) {
		return saved
	}
	return ""
}

// pickAsked puts session o, just opened, on the model and then the effort
// opts asks for, and returns picks, the remembered ones, with those in
// their place, for reapply. With an effort alone the remembered model goes
// first, as the levels are the model's. An agent left with no model, which needs
// one picked, is a model.PickError too.
func (c *chat) pickAsked(ctx context.Context, o opened, opts StartOptions, picks map[string]string) (map[string]string, error) {
	picks = maps.Clone(picks)
	if opts.Model != "" {
		id, value, err := c.pickNamed(ctx, o, modelCategory, askedPick{opts.Model, opts.Draft})
		if err != nil {
			return nil, err
		}
		picks = withPick(picks, id, value)
	} else if opts.Draft {
		if err := c.restoreDraftModel(ctx, o, opts.Effort, picks); err != nil {
			return nil, err
		}
	} else {
		c.mu.Lock()
		id := c.optionLocked(modelCategory).ID
		c.mu.Unlock()
		if value, ok := picks[id]; ok {
			if err := c.awaitPick(ctx, o.agent, modelCategory, askedPick{name: value}); err != nil {
				return nil, err
			}
			_, _ = c.applyPicks(ctx, o.agent, o.sid, map[string]string{id: value}) // logged there; the picks below fail too
		}
	}
	c.mu.Lock()
	none, offered := c.noModelLocked(), c.optionLocked(modelCategory).Values
	c.mu.Unlock()
	if none {
		return nil, &model.PickError{Why: model.PickNeeded, Offered: offered}
	}
	if opts.Effort != "" {
		id, value, err := c.pickNamed(ctx, o, effortCategory, askedPick{opts.Effort, opts.Draft})
		if err != nil {
			return nil, err
		}
		picks = withPick(picks, id, value)
	}
	return picks, nil
}

// pickNamed applies a single matching choice and returns its option ID and
// value. A missing, ambiguous or refused choice yields a *model.PickError.
// For PickRefused, the caller also gets the ID and value it tried to set.
// Cancellation and agent exit are separate errors.
func (c *chat) pickNamed(ctx context.Context, o opened, category string, asked askedPick) (id, value string, err error) {
	if category == modelCategory {
		if err := c.awaitPick(ctx, o.agent, modelCategory, asked); err != nil {
			return "", "", err
		}
	}
	c.mu.Lock()
	opt, on := c.optionLocked(category), c.optionLocked(modelCategory).Current
	c.mu.Unlock()
	refused := func(why model.PickWhy, offered []model.ConfigValue, err error) error {
		if asked.exact {
			return c.draftRefused(category, why, err)
		}
		e := &model.PickError{Effort: category == effortCategory, Why: why, Model: shownModel(on), Err: err}
		for _, v := range offered {
			v.Value = shownModel(v.Value)
			e.Offered = append(e.Offered, v)
		}
		return e
	}
	found := asked.in(opt.Values)
	switch {
	case len(opt.Values) == 0:
		return "", "", refused(model.PickNoOption, nil, nil)
	case len(found) == 0:
		return "", "", refused(model.PickNotOffered, opt.Values, nil)
	case len(found) > 1:
		return "", "", refused(model.PickAmbiguous, found, nil)
	}
	value = found[0].Value
	if opt.Current == value {
		return opt.ID, value, nil
	}
	if err := c.setConfig(ctx, o.agent, o.sid, opt.ID, value); err != nil {
		if ctx.Err() != nil || errors.Is(err, acp.ErrClosed) {
			return "", "", withWhy(o.agent, err)
		}
		return opt.ID, value, refused(model.PickRefused, opt.Values, err)
	}
	c.mu.Lock()
	now := c.currentLocked(opt.ID)
	c.mu.Unlock()
	if now != value {
		return opt.ID, value, refused(model.PickRefused, opt.Values, errors.New("it stayed on "+shownModel(now)))
	}
	return opt.ID, value, nil
}

// awaitPick gives agents with late model lists up to lateModels to offer
// a match in category. A display name alone cannot end the wait for a draft's raw value.
// After the timeout the caller uses the current list. Cancellation or agent
// exit ends the wait with an error.
func (c *chat) awaitPick(ctx context.Context, agent Agent, category string, asked askedPick) error {
	if !c.kind.LateModels {
		return nil
	}
	told := make(chan struct{}, 1)
	c.mu.Lock()
	c.optionsTold = told
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.optionsTold = nil
		c.mu.Unlock()
	}()
	late := time.NewTimer(c.svc.timing.lateModels())
	defer late.Stop()
	for {
		c.mu.Lock()
		offered := len(asked.in(c.optionLocked(category).Values)) > 0
		c.mu.Unlock()
		if offered {
			return nil
		}
		select {
		case <-told:
		case <-late.C:
			return nil
		case <-agent.Done():
			return withWhy(agent, acp.ErrClosed)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// refuseStart takes back a start whose model or effort didn't go on: the
// agent stops, then its session goes from its history, if it deletes
// sessions, as Unstart has it. The chat was never registered, stored or
// told of.
//
//nolint:contextcheck // the session is deleted after the request that started it
func (s *Service) refuseStart(c *chat, sid string) {
	c.disconnect()
	s.mu.Lock()
	keeps := c.kind.deletes != nil && !*c.kind.deletes
	s.mu.Unlock()
	if !keeps {
		s.later(func() { s.discard(c, []string{sid}) })
	}
}

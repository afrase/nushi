package chats

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// A desktop draft can outlive the list of models and effort levels the user
// saw. StartOn keeps the chat unlisted until the session confirms each
// explicit choice, even if another option now uses that value as its name.

// errDraftStart indicates an invalid combination of StartOptions.
var errDraftStart = errors.New("draft start requires Check and disallows Worktree, Assistant and StartedBy")

// checkDraftFolder requires an existing folder and runs the caller's trust
// check before StartOn opens a session.
func checkDraftFolder(folder string, opts StartOptions) error {
	if opts.Check == nil || opts.Worktree || opts.Assistant || opts.StartedBy != "" {
		return errDraftStart
	}
	if err := checkFolder(folder); err != nil {
		return fmt.Errorf("%w: %w", ErrDraftFolder, err)
	}
	return opts.Check(folder)
}

// restoreDraftModel puts a draft that names no model on the remembered one
// before effort, which depends on it. A late list can arrive with the model
// option itself, so the wait goes by modelPick until the agent has one. An
// effort with no remembered model waits for its own list instead.
func (c *chat) restoreDraftModel(ctx context.Context, o opened, effort string, picks map[string]string) error {
	c.mu.Lock()
	id := cmp.Or(c.optionLocked(modelCategory).ID, modelPick)
	c.mu.Unlock()
	saved := picks[id]
	if saved == "" {
		if effort == "" {
			return nil
		}
		return c.awaitPick(ctx, o.agent, effortCategory, askedPick{effort, true})
	}
	if err := c.awaitPick(ctx, o.agent, modelCategory, askedPick{saved, true}); err != nil {
		return err
	}
	if _, closed := c.applyPicks(ctx, o.agent, o.sid, map[string]string{id: saved}); closed != nil {
		return withWhy(o.agent, closed)
	}
	return nil
}

// cutShort returns cancellation or the agent's exit in place of err. Either
// can cause what looks like a refusal, as applyPicks only logs its errors.
func cutShort(ctx context.Context, agent Agent, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	select {
	case <-agent.Done():
		return withWhy(agent, acp.ErrClosed)
	default:
		return err
	}
}

// checkDraftPicks verifies the session before StartOn lists the chat.
// Restoring the mode or another setting can change the model or effort, or
// what the agent offers. closed is restore's.
func (c *chat) checkDraftPicks(ctx context.Context, o opened, opts StartOptions, closed error) error {
	if closed != nil {
		return withWhy(o.agent, closed)
	}
	if err := cutShort(ctx, o.agent, nil); err != nil {
		return err
	}
	c.mu.Lock()
	none, on, effort := c.noModelLocked(), c.optionLocked(modelCategory), c.optionLocked(effortCategory)
	c.mu.Unlock()
	if err := c.checkDraftPick(on, modelCategory, opts.Model); err != nil {
		return err
	}
	if none {
		return c.draftRefused(modelCategory, model.PickNeeded, nil)
	}
	return c.checkDraftPick(effort, effortCategory, opts.Effort)
}

// checkDraftPick verifies that opt, the session's option of category, both
// offers the explicit raw value and is on it. The chat then keeps the value as
// its pick, which restore drops if the agent stopped offering it for a while.
func (c *chat) checkDraftPick(opt model.ConfigOption, category, value string) error {
	what := "model"
	if category == effortCategory {
		what = "effort"
	}
	switch {
	case value == "":
		return nil
	case len(opt.Values) == 0:
		return c.draftRefused(category, model.PickNoOption, nil)
	case len(askedPick{value, true}.in(opt.Values)) == 0:
		return c.draftRefused(category, model.PickNotOffered, nil)
	case opt.Current != value:
		return c.draftRefused(category, model.PickRefused, fmt.Errorf("restoring settings changed the %s to %q", what, shownModel(opt.Current)))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveLocked(func(r *model.ChatRecord) { r.Picks = withPick(r.Picks, opt.ID, value) })
	return nil
}

// draftRefused returns the current raw values so the caller can retry.
// The agent may have changed its options while handling the request.
func (c *chat) draftRefused(category string, why model.PickWhy, err error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &model.PickError{Effort: category == effortCategory, Why: why, Model: c.optionLocked(modelCategory).Current,
		Offered: c.optionLocked(category).Values, Err: err}
}

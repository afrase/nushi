package chats

import (
	"cmp"
	"errors"
	"slices"
	"strconv"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// A change to one of a chat's options that the chat can't take now waits
// for it, rather than being refused (ADR 0060, amended 2026-12-17): an
// option the agent refused while a turn ran (Freehand's model and effort,
// whatever another agent won't change mid-turn), one pressed while a step
// runs on the session (a reopen, a move), and Ultracode, which restarts the
// agent, while a turn, a background task or a side chat runs. An option
// the agent changes mid-turn changes at once, as ever. Each option has at
// most one waiting value: the option's Pending, which every window and the
// phone see in the chat's options. Pressed again it is replaced, and the
// option's current value cancels it. It is put on the session as soon as
// the chat can take it, before the next queued message (deliverLocked), a
// Stop's end included; one that fails then says why in a notice, once. It
// lives in the daemon's memory: it outlasts a sleep and a reopen, which
// end in its chance, and is gone with a daemon restart, which ends the
// turn it waited on too.

// pendingChange is the value that waits for an option. chatOnly says another
// chat's agent, or the chat's own, asked for it (chats_update): it is that
// chat's pick alone, not what new chats start on.
type pendingChange struct {
	value    string
	chatOnly bool
}

// configShownLocked is the chat's options as clients see them: each with
// the change that waits for it.
func (c *chat) configShownLocked() []model.ConfigOption {
	out := slices.Clone(c.config)
	for i := range out {
		out[i].Pending = c.pending[out[i].ID].value
	}
	return out
}

// currentLocked is option id's value now; "" when the chat has no such
// option.
func (c *chat) currentLocked(id string) string {
	if i := configIndex(c.config, id); i >= 0 {
		return c.config[i].Current
	}
	return ""
}

// waitLocked makes to the change that waits for option id, logging why
// it waits, and tries it at once in case the chat has become free.
func (c *chat) waitLocked(id string, to pendingChange, why error) {
	if c.pending == nil {
		c.pending = map[string]pendingChange{}
	}
	c.pending[id] = to
	c.logLocked().Info("option change waits", "option", id, "value", to.value, "why", why)
	c.configChangedLocked()
	c.pendingChanceLocked()
}

// rewaited takes a press of option id while a change of it waits: the
// option's current value cancels the wait, another value replaces it. It
// says whether there was one.
func (c *chat) rewaited(id, value string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	waiting, ok := c.pending[id]
	switch {
	case !ok:
		return false
	case value == waiting.value:
		c.pending[id] = pendingChange{value: value} // an agent's is the user's too now
	case value == c.currentLocked(id):
		delete(c.pending, id)
		c.logLocked().Info("option change dropped", "option", id)
		c.configChangedLocked()
	default:
		c.pending[id] = pendingChange{value: value}
		c.logLocked().Info("option change waits", "option", id, "value", value, "why", "replaced")
		c.configChangedLocked()
	}
	return true
}

// waitsOnRefusal makes option id's change wait, and says so,
// when the agent refused it (err) while it works: a turn of the user's or
// its own, running as it was pressed (worked) or still. A turn that ended
// as the refusal came leaves the change to its chance, which comes at
// once. A value it has no such option or value for (invalid params) and
// an agent that ended are refused as ever.
func (c *chat) waitsOnRefusal(id string, to pendingChange, worked bool, err error) bool {
	if e, ok := errors.AsType[*acp.Error](err); ok && e.Code == acp.ErrorCodeInvalidParams || errors.Is(err, acp.ErrClosed) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if configIndex(c.config, id) < 0 || c.agent == nil || !worked && c.op != opTurn && c.op != opApply && !c.ownTurn {
		return false
	}
	c.waitLocked(id, to, err)
	return true
}

// agentFreeLocked says the chat's agent can take an option change now:
// it runs, and no turn or step on its session does.
func (c *chat) agentFreeLocked() bool {
	return c.agent != nil && !c.busyLocked() && !c.ownTurn && !c.stopping && c.closedLocked() == nil
}

// restartFreeLocked says the chat's agent may be restarted for Ultracode
// now: stopping it loses nothing (quietLocked, but for the queue, which
// waits for it), with no side chat open.
func (c *chat) restartFreeLocked() bool {
	return c.parent == nil && c.canSleepLocked() == nil && len(c.sides) == 0 &&
		!c.busyLocked() && c.started.IsZero() && !c.ownTurn && !c.answeringLocked() && !c.steering && c.sendingNow == 0 &&
		!c.waitsLocked() && len(c.probes) == 0 && len(c.backgroundWorkLocked()) == 0
}

// pendingAtTurnEndLocked says a waiting change goes as the running turn
// ends, so the queue isn't steered into the turn: a message queued after
// it runs with it. An Ultracode that waits for more than the turn (a
// background task, a side chat, a hidden prompt) leaves the queue to
// steer, as it would go after the turn on the old setting anyway. So does
// a question of an agent that takes a message at once: the turn waits for
// the user, and a message of theirs is what ends the wait.
func (c *chat) pendingAtTurnEndLocked() bool {
	if c.kind.SteerAtOnce && len(c.questions) > 0 {
		return false
	}
	for id := range c.pending {
		if id != ultracodeID {
			return true
		}
	}
	_, ok := c.pending[ultracodeID]
	return ok && len(c.sides) == 0 && !c.answeringLocked() && len(c.probes) == 0 && len(c.backgroundWorkLocked()) == 0
}

// pendingChanceLocked puts the waiting changes the chat can take now on
// it: the agent's options (the model first, as applyPicks has it), then
// Ultracode. A chat with no agent running keeps Ultracode at once, for
// its next open. Applying is an op of its own (opApply), so a message
// sent meanwhile waits in the queue, which goes once it has ended. It
// says whether changes are being applied.
func (c *chat) pendingChanceLocked() bool {
	if c.applying || len(c.pending) == 0 {
		return c.applying
	}
	if v, ok := c.pending[ultracodeID]; ok && c.agent == nil && !c.busyLocked() && !c.opening {
		delete(c.pending, ultracodeID)
		c.storeUltracodeLocked(v.value == "true", false)
	}
	var ids []string
	if c.agentFreeLocked() {
		for id := range c.pending {
			if id != ultracodeID {
				ids = append(ids, id)
			}
		}
		rank := func(id string) int {
			if i := configIndex(c.config, id); i >= 0 && c.config[i].Category != "model" {
				return i
			}
			return -1
		}
		slices.SortFunc(ids, func(a, b string) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a, b)) })
	}
	if _, ok := c.pending[ultracodeID]; ok && c.agent != nil && c.restartFreeLocked() {
		ids = append(ids, ultracodeID)
	}
	if len(ids) == 0 {
		return false
	}
	c.applying = true
	c.beginOpLocked(opApply)
	if !c.svc.later(func() { c.svc.applyPending(c, ids) }) { // the service is closing
		c.applying, c.op = false, opNone
		close(c.woke)
		c.woke = nil
		return false
	}
	c.statusChangedLocked()
	return true
}

// applyPending puts the waiting changes ids on the chat's session in
// order, each still waiting as it comes (a cancel drops it, a replace
// changes it), then ends the op, which hands the queue its chance. A
// failure is the chat's notice; the option shows its real value again.
//
//nolint:contextcheck // the changes outlive the press that made them wait
func (s *Service) applyPending(c *chat, ids []string) {
	for _, id := range ids {
		c.mu.Lock()
		to, ok := c.pending[id]
		c.mu.Unlock()
		if !ok {
			continue
		}
		var err error
		if id == ultracodeID {
			err = s.applyUltracode(c, to.value == "true")
		} else {
			err = s.applyOption(c, id, to)
		}
		c.mu.Lock()
		if c.pending[id] == to {
			delete(c.pending, id)
		}
		if err != nil {
			c.logLocked().Warn("a waiting option change failed", "option", id, "value", to.value, "err", err)
			c.noticeLocked(model.NoticeError, c.changeWordsLocked(id, to.value)+": "+ErrorWords(err))
		} else {
			c.logLocked().Info("a waiting option change made", "option", id, "value", to.value)
		}
		c.configChangedLocked()
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.applying = false
	if c.op == opApply {
		c.endOpLocked() // its status, then the queue's chance
		return
	}
	c.deliverLocked()
}

// applyOption makes the change to option id on the chat's session, as a press
// does once the chat takes it.
func (s *Service) applyOption(c *chat, id string, to pendingChange) error {
	c.mu.Lock()
	agent, sid, same := c.agent, c.sid, c.currentLocked(id) == to.value
	c.mu.Unlock()
	switch {
	case agent == nil:
		return errors.New("the agent isn't running")
	case same:
		return nil
	}
	if err := c.setConfig(s.ctx, agent, sid, id, to.value); err != nil {
		return err
	}
	if to.chatOnly {
		c.picked(id, to.value)
		return nil
	}
	return s.configSet(c, id, to.value)
}

// applyUltracode turns the chat's Ultracode on or off and opens its
// session again on a new agent, as Reload does: the op goes on as the
// reload, so the queue still waits for it, and nothing (a message, a
// sleep) comes between the stop and the reopen.
func (s *Service) applyUltracode(c *chat, on bool) error {
	c.mu.Lock()
	if c.ultracode.Load() == on {
		c.mu.Unlock()
		return nil
	}
	running := c.agent != nil
	c.storeUltracodeLocked(on, running)
	if !running {
		c.mu.Unlock()
		return nil
	}
	c.beginOpLocked(opReload) // in opApply's place
	c.mcpChanged, c.reopenFailed = false, false
	c.statusChangedLocked()
	c.mu.Unlock()
	if err := s.reloadBegun(c); err != nil {
		return err
	}
	return s.awake(s.ctx, c)
}

// changeWordsLocked says which change of option id failed, for its
// notice: "Effort didn't change to High", "Ultracode didn't turn on".
func (c *chat) changeWordsLocked(id, value string) string {
	i := configIndex(c.config, id)
	if i < 0 {
		return "The option " + strconv.Quote(id) + " didn't change"
	}
	o := c.config[i]
	if o.Type == "boolean" {
		if value == "true" {
			return o.Name + " didn't turn on"
		}
		return o.Name + " didn't turn off"
	}
	name := value
	if j := slices.IndexFunc(o.Values, func(v model.ConfigValue) bool { return v.Value == value }); j >= 0 {
		name = o.Values[j].Name
	}
	return o.Name + " didn't change to " + name
}

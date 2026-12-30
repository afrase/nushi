// This file tells a chat that asked (chat_send's notify, ADR 0170) how the
// turn its message went into ended: the note <nushi-chat-ended id="…"
// title="…" end="done"/> alone, sent as a message is, at the hop of the turn
// that sent the message.
//
// It goes once the chat has settled after the turn. What the turn left
// running in the background is part of its work: a subagent, a workflow or a
// command known to end (model.Item.TaskLimit) is waited for, with the turn of
// the agent's own that answers it and what that one starts. A command that
// may never end is not: the note goes at once and says how many run
// (background="2"), and once more, when they have ended and the agent has
// answered. That second one is the last. Nothing holds the chat awake for it
// or keeps it over a restart, and it is forgotten where the user ends the work.

package chats

import (
	"log/slog"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

const (
	// limitGrace is how long past its limit a command is still taken to
	// end by itself: its agent's clock and word come a little after.
	limitGrace = time.Minute
	// lingerFor is how long the rest of a turn's commands may run on after
	// one ended, with nothing more ending, before the chat told once hears
	// of that end: beside a server, the rest never does. Long enough for
	// checks that run side by side to be told of together.
	lingerFor = 30 * time.Minute
)

// endedTurn is a turn another chat asked to be told of: the chat to tell,
// the hop and budget of its turn that sent the message, and how the turn, or
// the agent's last one on its work, ended (model.ChatEndedDone or Failed).
type endedTurn struct {
	to     string
	hop    int
	budget *model.ChatBudget
	end    string

	// work is the calls whose background tasks the turn started, and the
	// agent's own turns on those: the ended ones go as the chat settles. A
	// failed turn has none, as nothing after it is waited for.
	work []string
	// told says the chat was told once, with commands of work running, and
	// moved when one last ended by itself or the agent's own turn on them
	// did, since then.
	told  bool
	moved time.Time
}

// launchedLocked is the calls since item from that started a background
// task.
func (c *chat) launchedLocked(from int) []string {
	var out []string
	for _, it := range c.items[min(from, len(c.items)):] {
		if it.BackgroundCommand != nil || it.Subagent != nil || it.Workflow != nil {
			out = append(out, it.ID)
		}
	}
	return out
}

// turnWorkLocked is the calls of the turn that ends that started a background
// task, looked for only where another chat's message is in it or was on its way.
func (c *chat) turnWorkLocked() []string {
	if (c.turnRun == nil || c.turnRun.scheduled()) && len(c.steered.taken) == 0 && c.steered.out == nil {
		return nil
	}
	return c.launchedLocked(c.turnFrom)
}

// chatRunEndedLocked notes how another chat's message's turn ended: a
// done or failed one, or a reopen that failed before it, is told to its
// sender once the chat settles, when it asked (Notify). A stop, an
// unqueue or the chat closing tells nothing: the user ended it there. When
// an agent did, stopping, archiving or deleting the chat (endedBy), the user may not
// know, so the sender is told that it failed, unless it is the one that did.
func (c *chat) chatRunEndedLocked(r *model.ChatRun, e model.ScheduledEnd, reopenFailed bool) {
	if !r.Notify || r.From.Ended != "" || !c.svc.chatMessagesOn() {
		return
	}
	t := &endedTurn{to: r.From.ID, hop: max(r.Hop-1, 0), budget: r.Budget}
	switch {
	case e.End == model.TurnDone:
		t.end, t.work = model.ChatEndedDone, slices.Clone(c.steered.work)
	case e.End == model.TurnFailed, reopenFailed:
		t.end = model.ChatEndedFailed
	case c.endedBy != "" && c.endedBy != r.From.ID && !e.Unqueued:
		t.end = model.ChatEndedFailed
	default:
		return
	}
	c.ended = append(c.ended, t)
}

// settledLocked says nothing more follows the chat's last turn: no turn
// or own turn runs, nothing is queued, nobody is asked, and no subagent
// or workflow runs on in the background, whose end would start an own
// turn. A background command is each ended turn's own to wait for (dueLocked).
func (c *chat) settledLocked() bool {
	return c.quietBesidesBackgroundLocked() && !slices.ContainsFunc(c.items, func(it model.Item) bool {
		return it.Subagent != nil && it.Subagent.State == model.RunRunning || it.Workflow.Runs()
	})
}

// runningOfLocked is the calls of work whose background commands run, whether
// one of them is known to end, and whether one that doesn't run ended by itself.
func (c *chat) runningOfLocked(work []string) (running []string, ends, ended bool) {
	for _, id := range work {
		it := c.itemLocked(id)
		if it == nil || it.BackgroundCommand == nil {
			continue
		}
		switch sh := it.BackgroundCommand; {
		case sh.State == model.RunRunning, sh.State == model.RunStarted && c.liveTaskLocked(sh.ID):
			running = append(running, id)
			ends = ends || it.TaskLimit > 0 && time.Since(sh.Started) < it.TaskLimit+limitGrace
		case sh.State == model.RunDone, sh.State == model.RunFailed:
			ended = true
		}
	}
	return running, ends, ended
}

// tellEndedLocked tells each chat that asked of a turn here how it went, once
// the chat has settled and what the turn left running lets it (dueLocked).
func (c *chat) tellEndedLocked() {
	if len(c.ended) == 0 || !c.settledLocked() {
		return
	}
	var due, wait []*endedTurn
	for _, e := range c.ended {
		switch tell, keep := c.dueLocked(e); {
		case tell:
			due = append(due, e)
		case keep:
			wait = append(wait, e)
		}
	}
	c.ended = wait
	c.tellLocked(due)
}

// dueLocked says whether e's chat is told now, in a settled chat, and else
// whether e still waits. Its work then is the commands that still run.
func (c *chat) dueLocked(e *endedTurn) (tell, keep bool) {
	running, ends, ended := c.runningOfLocked(e.work)
	e.work = running
	if ended {
		e.moved = time.Now()
	}
	switch {
	case e.end != model.ChatEndedDone:
		return true, false
	case !e.told:
		return !ends, true
	case len(running) == 0: // with nothing that ended by itself, the user stopped them or their end is unknown
		return !e.moved.IsZero(), false
	}
	return !ends && !e.moved.IsZero() && time.Since(e.moved) >= lingerFor, true
}

// tellAllLocked tells every chat that still waits, settled or not: nothing
// more comes of the chat.
func (c *chat) tellAllLocked() {
	due := c.ended
	c.ended = nil
	for _, e := range due {
		e.work = nil
	}
	c.tellLocked(due)
}

// tellLocked tells the chats of due, in the background, each once however
// much of it is second words. Each counts in telling till the chat told holds
// it, so a restart can't begin in between (holdsRestartLocked) and refuse it.
func (c *chat) tellLocked(due []*endedTurn) {
	from, s := model.FromChat{ID: c.id, Title: c.nameLocked()}, c.svc
	for _, e := range due {
		if e.told && slices.ContainsFunc(due, func(o *endedTurn) bool { return !o.told && o.to == e.to }) {
			continue // it hears of the chat now
		}
		f := from
		f.Ended, f.Background = e.end, len(e.work)
		again := c.tellAgainLocked(e)
		c.telling++
		if !s.later(func() { s.tellEnded(c, e, f, again) }) {
			c.telling-- // the service is closing: nothing is told
		}
	}
}

// tellAgainLocked keeps e, about to be told for the first time with commands
// of it running, to be told once more: nil when nothing is left to tell. A chat
// waits for one such word at a time, on all it asked for here.
func (c *chat) tellAgainLocked(e *endedTurn) *endedTurn {
	if e.told || e.end != model.ChatEndedDone || len(e.work) == 0 {
		return nil
	}
	again := &endedTurn{to: e.to, hop: e.hop, budget: e.budget, end: e.end, work: e.work, told: true}
	if i := slices.IndexFunc(c.ended, func(o *endedTurn) bool { return o.told && o.to == e.to }); i >= 0 {
		again.work, again.moved = slices.Concat(c.ended[i].work, e.work), c.ended[i].moved
		c.ended = slices.Delete(c.ended, i, i+1)
	}
	c.ended = append(c.ended, again)
	return again
}

// tellEnded sends e's chat the ended turn's label f, for c. A chat that
// takes no message now (stopped, archived, the setting off) isn't told, nor
// again later.
//
//nolint:contextcheck // runs on the service's life, after the turn that ended
func (s *Service) tellEnded(c *chat, e *endedTurn, f model.FromChat, again *endedTurn) {
	_, err := s.PromptFrom(s.ctx, e.to, model.ChatRun{From: f, Hop: e.hop, Budget: e.budget}, "")
	c.mu.Lock()
	c.telling-- // told: the chat told holds its turn or queue now
	if err != nil && again != nil {
		c.ended = slices.DeleteFunc(c.ended, func(o *endedTurn) bool { return o == again })
	}
	c.mu.Unlock()
	if err != nil {
		slog.Info("ended turn not told", "chat", e.to, "from", f.ID, "err", err)
	}
}

// wentOnLocked takes the end of the agent's own turn for the ended turns
// whose work it was on: what it started is theirs too, and how it ended is how
// they did. A stop of the user's ends them there, and one of an agent's is
// a failure to all but that agent's chat, as for a message's own turn. With
// NotEnded a prompt of Nushi's goes on in its place.
func (c *chat) wentOnLocked(end model.TurnEnd) {
	if len(c.ended) == 0 {
		return
	}
	launched := c.launchedLocked(c.ownBegan)
	c.ended = slices.DeleteFunc(c.ended, func(e *endedTurn) bool {
		if !c.ownOnLocked(e) {
			return false
		}
		e.work, e.moved = slices.Concat(e.work, launched), time.Now()
		switch end {
		case model.TurnDone:
			e.end = model.ChatEndedDone
		case model.TurnFailed:
			e.end = model.ChatEndedFailed
		case model.TurnStopped:
			e.end = model.ChatEndedFailed
			return c.endedBy == "" || c.endedBy == e.to
		case model.NotEnded: // as the prompt's turn does
		}
		return false
	})
}

// ownOnLocked says the agent's own turn is on e's work: it answers the end of
// one of its tasks, or, with no end before it (a Monitor's event), one of its
// commands runs and nothing else does that could have begun the turn.
func (c *chat) ownOnLocked(e *endedTurn) bool {
	if len(c.ownOn) > 0 {
		return slices.ContainsFunc(c.ownOn, func(id string) bool { return slices.Contains(e.work, id) })
	}
	running, _, _ := c.runningOfLocked(e.work)
	launched := c.launchedLocked(c.ownBegan)
	return len(running) > 0 && !slices.ContainsFunc(c.backgroundWorkLocked(), func(w runningWork) bool {
		return w.at < 0 || !slices.Contains(running, c.items[w.at].ID) && !slices.Contains(launched, c.items[w.at].ID)
	})
}

// workStoppedLocked forgets the background task call the user stops for the
// chats told once: they hear no more of it, nor at all with nothing left.
func (c *chat) workStoppedLocked(call string) {
	c.ended = slices.DeleteFunc(c.ended, func(e *endedTurn) bool {
		if !e.told || !slices.Contains(e.work, call) {
			return false
		}
		e.work = slices.DeleteFunc(slices.Clone(e.work), func(id string) bool { return id == call })
		return len(e.work) == 0
	})
}

// workCutLocked ends the ended turns whose work goes with the agent that
// leaves: failed, as nobody will say how it went. The user who archives or
// deletes the chat ended it there, and one who puts it to sleep knows
// (stopped, with no agent's chat behind it): only a chat not told at all yet
// hears of a sleep.
func (c *chat) workCutLocked(stopped bool) {
	c.ended = slices.DeleteFunc(c.ended, func(e *endedTurn) bool {
		running, _, _ := c.runningOfLocked(e.work)
		if len(running) == 0 && !slices.ContainsFunc(c.answering.calls, func(id string) bool { return slices.Contains(e.work, id) }) {
			return false
		}
		e.work, e.end = nil, model.ChatEndedFailed
		switch {
		case !stopped:
			return false
		case c.endedBy != "":
			return e.to == c.endedBy
		}
		return e.told || c.halting || c.record.Archived
	})
}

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
// (background="2"), and once more when all of the turn's have ended and the
// agent has answered, however long that takes: beside a server that runs on,
// never. Nothing holds the chat awake for that second one or keeps it over a
// restart, and it is forgotten where the user ends the work.

package chats

import (
	"log/slog"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// limitGrace is how long past its limit a command is still taken to end by
// itself: its agent's clock and word come a little after.
const limitGrace = time.Minute

// endedTurn is a turn another chat asked to be told of: the chat to tell,
// the hop and budget of its turn that sent the message, and how the turn went
// (model.ChatEndedDone or Failed): failed too once a turn of the agent's own on
// its work did, whatever the later ones say.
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
	// went that since then one ended by itself, or a turn on them failed or was
	// the last: without, the user stopped them all.
	told, went bool
	// on says the agent's own turn that runs is on work (beginsOnLocked).
	on bool
}

// endedWord is a note on its way to the chat that asked: of which ended turn,
// and what it says.
type endedWord struct {
	of    *endedTurn
	label model.FromChat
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

// asks says the run is another chat's message that asked to be told how its
// turn ends. A note of such an end asks nothing.
func (r *promptRun) asks() bool {
	return r != nil && r.from != nil && r.from.Notify && r.from.From.Ended == ""
}

// turnAskedLocked says another chat is to be told of the turn that runs.
func (c *chat) turnAskedLocked() bool {
	return c.svc.chatMessagesOn() && (c.turnRun.asks() || c.steered.out.asks() || slices.ContainsFunc(c.steered.taken, (*promptRun).asks))
}

// turnWorkLocked is the calls of the turn that runs, or ends, that started a
// background task, looked for only where another chat is to be told of it.
func (c *chat) turnWorkLocked() []string {
	if !c.turnAskedLocked() {
		return nil
	}
	return c.launchedLocked(c.turnFrom)
}

// awaitedLocked says another chat waits to hear of the background task call
// started: it is an ended turn's work, or will be that of the turn that runs.
func (c *chat) awaitedLocked(call string) bool {
	on := false
	for _, e := range c.ended {
		if slices.Contains(e.work, call) {
			return true
		}
		on = on || e.on
	}
	if c.ownTurn {
		return on && slices.Contains(c.launchedLocked(c.ownBegan), call)
	}
	return !c.started.IsZero() && slices.Contains(c.turnWorkLocked(), call)
}

// chatRunEndedLocked notes how another chat's message's turn ended: a
// done or failed one, or a reopen that failed before it, is told to its
// sender once the chat settles, when it asked (Notify). A stop, an
// unqueue or the chat closing tells nothing: the user ended it there. When
// an agent did, stopping, archiving or deleting the chat (endedBy), the user may not
// know, so the sender is told that it failed, unless it is the one that did.
func (c *chat) chatRunEndedLocked(r *model.ChatRun, e model.ScheduledEnd, reopenFailed bool) {
	if !(&promptRun{from: r}).asks() || !c.svc.chatMessagesOn() {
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
	c.awaitAnswerLocked()
	if len(c.ended) == 0 || !c.settledLocked() {
		return
	}
	var due, wait []*endedTurn
	for _, e := range c.ended {
		tell, keep := c.dueLocked(e)
		if tell {
			due = append(due, e)
		}
		if keep {
			wait = append(wait, e)
		}
	}
	all := c.ended
	c.ended = wait
	c.tellLocked(due, all)
	for _, e := range due {
		e.told, e.went = true, false
	}
}

// runsFor is how many commands run of the work of those of ended that the chat
// to asked for: one can be the work of two, answered together.
func runsFor(ended []*endedTurn, to string) int {
	calls := map[string]bool{}
	for _, e := range ended {
		if e.to == to {
			for _, call := range e.work {
				calls[call] = true
			}
		}
	}
	return len(calls)
}

// dueLocked says whether e's chat is told now, in a settled chat, and whether
// e waits on: to be told, or, told with commands running, to be told once more
// when none does, however long that takes. Its work then is the commands that
// still run.
func (c *chat) dueLocked(e *endedTurn) (tell, keep bool) {
	running, ends, ended := c.runningOfLocked(e.work)
	e.work, e.went = running, e.went || ended
	if !e.told {
		return !ends, ends || len(running) > 0
	}
	return len(running) == 0 && e.went, len(running) > 0
}

// tellAllLocked tells every chat that still waits, settled or not: nothing
// more comes of the chat.
func (c *chat) tellAllLocked() {
	due := c.ended
	c.ended = nil
	c.tellLocked(due, nil)
}

// tellLocked puts the notes of due on their way, each saying how many commands
// run of all that chat asked for here (all). A second one that would only repeat
// another to the same chat isn't sent; one with another end is. Each
// counts in telling till the chat told holds it, so a restart can't begin in
// between (holdsRestartLocked) and refuse it.
//
// A chat's notes go one after another, in order: the second of an ended turn
// can be due while the first is on its way.
func (c *chat) tellLocked(due, all []*endedTurn) {
	for i, e := range due {
		if e.told && slices.ContainsFunc(due, func(o *endedTurn) bool {
			return o != e && o.to == e.to && o.end == e.end && (!o.told || slices.Index(due, o) > i)
		}) {
			continue
		}
		w := endedWord{of: e, label: model.FromChat{ID: c.id, Title: c.nameLocked(), Ended: e.end, Background: runsFor(all, e.to)}}
		if c.words == nil {
			c.words = map[string][]endedWord{}
		}
		c.words[e.to] = append(c.words[e.to], w)
		c.telling++
		if len(c.words[e.to]) == 1 && !c.svc.later(func() { c.svc.sendWords(c, e.to) }) {
			c.telling-- // the service is closing: nothing is told
			delete(c.words, e.to)
		}
	}
}

// sendWords sends the chat to the notes on their way to it from c, in order. A
// chat that takes no message now (stopped, archived, the setting off) isn't
// told, nor again later of that turn.
//
//nolint:contextcheck // runs on the service's life, after the turn that ended
func (s *Service) sendWords(c *chat, to string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.words[to]) > 0 {
		w := c.words[to][0]
		c.mu.Unlock()
		_, err := s.PromptFrom(s.ctx, to, model.ChatRun{From: w.label, Hop: w.of.hop, Budget: w.of.budget}, "")
		c.mu.Lock()
		c.telling-- // told: the chat told holds its turn or queue now
		c.words[to] = c.words[to][1:]
		if err != nil {
			slog.Info("ended turn not told", "chat", to, "from", c.id, "err", err)
			c.ended = slices.DeleteFunc(c.ended, func(e *endedTurn) bool { return e == w.of })
			was := len(c.words[to])
			c.words[to] = slices.DeleteFunc(c.words[to], func(o endedWord) bool { return o.of == w.of })
			c.telling -= was - len(c.words[to])
		}
	}
	delete(c.words, to)
}

// dropEndedLocked forgets every ended turn still to be told, and the notes
// behind the one being sent, which the chat told has or refuses.
func (c *chat) dropEndedLocked() {
	c.ended = nil
	for to, words := range c.words {
		c.telling -= len(words) - 1
		c.words[to] = words[:1]
	}
}

// watchedEndLocked waits for the answer to a background command of an agent in
// the daemon's own process, as call has it now, if it ended and another chat
// waits to hear of it: a turn on it can begin just after, or after the one that
// runs, and the chat would read as settled in between. Claude's are waited for
// in any chat (answering.go).
func (c *chat) watchedEndLocked(call model.Item) {
	it := c.itemLocked(call.ID)
	if c.kind.inProcess() && call.BackgroundCommand != nil && it != nil && it.BackgroundCommand != nil &&
		it.BackgroundCommand.State == model.RunRunning && c.awaitedLocked(call.ID) {
		c.taskEndedLocked(call.ID, call.BackgroundCommand.State)
	}
}

// watchesLocked is the calls whose watches run: a line of one starts a turn of
// the agent's own (model.Item.TaskEvents).
func (c *chat) watchesLocked() []string {
	var out []string
	for _, w := range c.backgroundWorkLocked() {
		if w.at >= 0 && c.items[w.at].TaskEvents {
			out = append(out, c.items[w.at].ID)
		}
	}
	return out
}

// beginsOnLocked notes, as a turn of the agent's own begins, which ended
// turns' work it is on, while what it is on still runs: that of the tasks whose
// ends it answers. With no end before it, a watch's line began it, and which
// one's nobody says: it is on the work of the chat that asked for every watch
// that runs, or else on nobody's.
func (c *chat) beginsOnLocked() {
	calls, asked := c.answering.calls, func(string) bool { return true }
	if len(calls) == 0 {
		calls = c.watchesLocked()
		asked = func(to string) bool {
			return !slices.ContainsFunc(calls, func(call string) bool {
				return !slices.ContainsFunc(c.ended, func(e *endedTurn) bool { return e.to == to && slices.Contains(e.work, call) })
			})
		}
	}
	for _, e := range c.ended {
		e.on = slices.ContainsFunc(calls, func(call string) bool { return slices.Contains(e.work, call) }) && asked(e.to)
	}
}

// wentOnLocked takes the end of the agent's own turn for the ended turns
// whose work it was on: what it started is theirs too, and if it failed so did
// they, told of it with the rest. A stop of the user's ends them there, and
// one of an agent's is a failure to all but that agent's chat, as for a
// message's own turn. With NotEnded a prompt of Nushi's goes on in its place.
func (c *chat) wentOnLocked(end model.TurnEnd) {
	if len(c.ended) == 0 {
		return
	}
	var launched []string
	if c.agent != nil { // else they went with it
		launched = c.launchedLocked(c.ownBegan)
	}
	failed := end == model.TurnFailed || end == model.TurnStopped
	c.ended = slices.DeleteFunc(c.ended, func(e *endedTurn) bool {
		if !e.on {
			return false
		}
		e.on, e.work = false, slices.Concat(e.work, launched)
		if failed {
			e.end = model.ChatEndedFailed
		}
		if running, _, _ := c.runningOfLocked(e.work); failed || len(running) == 0 { // also those the agent stopped
			e.went = true
		}
		return end == model.TurnStopped && (c.endedBy == "" || c.endedBy == e.to)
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
		e.work, e.end, e.went = nil, model.ChatEndedFailed, true
		switch {
		case !stopped:
			return false
		case c.endedBy != "":
			return e.to == c.endedBy
		}
		return e.told || c.halting || c.record.Archived
	})
}

// This file holds a chat as working between the end of one of its agent's
// background tasks and the agent's answer to it.
//
// When a background command or subagent of Claude's ends by itself
// (completed or failed), claude hands its result to the model and runs a
// turn of its own on it: it says it runs a few milliseconds after the end,
// and the turn's first text or tool call follows seconds later, once the
// model starts answering. The chat sees that turn only from its first step
// (guessOwnTurnLocked), so without this hold it reads as quiet in between,
// and an update restart or a sleep that comes then stops the agent with the
// result delivered but unanswered: a resumed claude doesn't run that turn,
// and the result waits for the user's next message
// (docs/facts/claude.md). A stopped task gets no such turn and holds
// nothing. The hold ends as the next turn starts (the agent's own, or one
// of the user's, which carries the result to the model with it), which
// then holds by itself until its end; or after answerQuiet with nothing
// from the agent, so a task that ends with no answer never keeps the chat
// busy for good.

package chats

import (
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// answerQuiet is how long a task's end holds the chat with nothing from
// the agent after it. Claude Code 2.1.334 said it ran 6 ms after a
// command's end and streamed the turn's first event 2 s later on a fake
// Messages API that paused 2 s (the investigation's race-bash and race-sub
// runs); a real model's first token, thinking included, takes a few
// seconds more. Thirty seconds covers a slow start many times over and is
// still short beside a restart's or a sleep's wait.
const answerQuiet = 30 * time.Second

// answering is a chat's hold while its agent answers ended tasks: the
// calls whose tasks ended live and haven't been answered yet, oldest
// first, and the wait for answerQuiet, by generation (a wait of an
// earlier one finds itself stale).
type answering struct {
	calls []string
	timer *time.Timer
	gen   int
}

// answeringLocked says the chat waits for its agent's answer to a task
// that ended.
func (c *chat) answeringLocked() bool { return len(c.answering.calls) > 0 }

// taskEndedLocked notes that the background task of call (a tool call's
// id) ended as end, live: done or failed holds the chat until the agent's
// next turn starts, or answerQuiet passes. A replay's end, a stop, or an
// end with no agent running holds nothing.
func (c *chat) taskEndedLocked(call string, end model.RunState) {
	if end != model.RunDone && end != model.RunFailed || c.agent == nil || c.replaying || c.sessionOpLocked() {
		return
	}
	if !slices.Contains(c.answering.calls, call) {
		c.answering.calls = append(c.answering.calls, call)
	}
	if c.answering.timer != nil {
		c.answering.timer.Stop()
	}
	c.answering.gen++
	c.answering.timer = nil
	c.awaitAnswerLocked()
	c.logLocked().Info("waiting for the agent's answer to a background task", "call", call)
	c.keepUnfinishedLocked()
}

// awaitAnswerLocked starts the wait for the agent's answer to the ended tasks,
// if none runs. One another chat waits to hear of (ended_turn.go) can end as a
// turn does its last step and get a turn of its own after that one, however long
// the step takes: with such a one, the wait starts as the turn ends.
func (c *chat) awaitAnswerLocked() {
	if !c.answeringLocked() || c.answering.timer != nil ||
		(!c.started.IsZero() || c.ownTurn) && slices.ContainsFunc(c.answering.calls, c.awaitedLocked) {
		return
	}
	gen := c.answering.gen
	c.answering.timer = c.svc.timing.answerAfter(answerQuiet, func() { c.answerQuietPassed(gen) })
}

// answeredLocked ends the hold: a turn started (the agent's own, or the
// user's, which brings the results to the model), the agent stopped, or
// the quiet passed.
func (c *chat) answeredLocked() {
	if c.answering.timer != nil {
		c.answering.timer.Stop()
	}
	had := c.answeringLocked()
	c.answering = answering{gen: c.answering.gen + 1}
	if had {
		c.keepUnfinishedLocked()
	}
}

// answerQuietPassed lets the hold go once answerQuiet has passed with no
// turn: the wait of generation gen, unless a later end began another.
func (c *chat) answerQuietPassed(gen int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.answering.gen || !c.answeringLocked() {
		return
	}
	c.logLocked().Info("no answer to a background task came", "after", answerQuiet)
	c.answeredLocked()
	if c.started.IsZero() && !c.ownTurn { // else the turn's end does
		c.wishedLocked(model.TurnDone)
	}
	c.tellEndedLocked()     // a turn another chat asked to hear of: no answer follows it (ended_turn.go)
	c.pendingChanceLocked() // an Ultracode that waited for the answer (pending.go)
}

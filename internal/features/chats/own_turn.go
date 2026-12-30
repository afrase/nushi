// This file ends the agent's own turn by its quiet, for an agent that sends
// nothing to end one (model.HarnessInfo.OwnTurnQuiet).
//
// An own turn is the agent's work after a background task of its ended,
// outside a turn of Nushi's: it starts with the agent's first step after
// Nushi's turn (guessOwnTurnLocked) and ends with the usage report its
// harness says ends it. opencode 2.4 sends none after one: it reports usage only as
// a prompt ends, and a turn its background subagent or shell wakes ends
// with no word to the client (docs/facts/opencode.md). The stream only goes
// quiet, so for such an agent the turn is over once nothing has come for
// its quiet, no tool call of the agent's own still runs and it waits on no
// answer of the user's. It is a guess, not the agent's word: a model step
// slower than the quiet to start ends the turn early, and its first update
// starts it again, in the same chapter of the transcript.
//
// Codex says when a turn of its runs (TurnTeller): a goal it works on has it
// start turn after turn, and most of one is a wait for the model, with
// nothing to see but that word.

package chats

import (
	"slices"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// guessOwnTurnLocked takes an update for the agent's own work when it is a
// step and comes with no turn of Nushi's running: ACP has no word for such
// a turn. A subagent's steps (parent, or its _meta, names its call) aren't
// the agent's own work, and an update to a call it made before (a late
// result) starts no chapter in the transcript.
func (c *chat) guessOwnTurnLocked(u acp.SessionUpdate, parent string) {
	if !c.busyLocked() && c.started.IsZero() && slices.Contains(stepKinds, u.SessionUpdate) && parent == "" && c.parentLocked(u) == "" {
		c.applyLocked(model.TurnStarted{Shown: u.SessionUpdate != "tool_call_update"})
	}
}

// ownTurnStartedLocked takes the word that a turn of the agent's own runs:
// its work after a turn of the user's is a chapter of its own in the
// transcript, from the first thing of it that shows.
// Told before Nushi's own turn has ended here, it starts as that does
// (goesOnLocked).
func (c *chat) ownTurnStartedLocked(e model.TurnStarted) {
	if !c.started.IsZero() {
		c.ownTold, c.promptTold = true, false
		return
	}
	c.beginOwnTurnLocked()
	if e.Shown && !c.ownNoted && slices.ContainsFunc(c.items, func(it model.Item) bool { return it.Kind == model.UserMessage }) {
		c.ownNoted = true
		c.noticeLocked(model.NoticeOwnTurn, "On its own")
	}
}

// ownTurnEndedLocked takes the word that the agent's own turn, if one runs,
// is done, once its usage is in, and how it went when the agent says so: it
// then ends as a turn of Nushi's does, with its notice and its tokens.
func (c *chat) ownTurnEndedLocked(e model.TurnEnded) {
	c.ownNoted = false
	if e.Went != nil {
		c.ownTold = false
	}
	if !c.ownTurn {
		return
	}
	if w := e.Went; w != nil {
		c.turnUsageLocked(w.Input, w.Output, w.CacheRead, w.CacheWrite)
		if w.Notice == model.NoticeTurnFailed {
			c.addLocked(failedTurn(w.Failure, w.TooLong, w.MendedAt))
		} else {
			c.stopNoticeLocked(w.Notice)
		}
		c.copyLocked(true)
		c.meterLocked(model.UsageOwn, wentUsage(w))
		c.endOwnTurnLocked(w.End, w.Failure)
		return
	}
	c.copyLocked(true) // its items have settled
	c.meterLocked(model.UsageOwn, nil)
	c.endOwnTurnLocked(model.TurnDone, "")
}

// wentUsage is the tokens of a turn of the agent's own as a prompt's answer
// has them.
func wentUsage(w *model.TurnWent) *acp.Usage {
	count := func(n int64) uint64 { return uint64(max(n, 0)) }
	return &acp.Usage{InputTokens: count(w.Input), OutputTokens: count(w.Output),
		CachedReadTokens: new(count(w.CacheRead)), CachedWriteTokens: new(count(w.CacheWrite))}
}

// endOwnTurnLocked ends the agent's own turn, if one runs: with a verdict
// (end, and failure with TurnFailed) as a turn of Nushi's ends, which
// notifies and marks the chat done (turnEndedLocked; ADR 0141), or, with
// NotEnded, only its flags, for a turn something else supersedes.
//
// Only a harness that tells the end (a Transcript, or an agent in the
// daemon's own process) has a verdict to give. Without one, an own turn is
// only guessed from updates after Nushi's turn, a late result among them, and any usage ends it: a verdict would notify
// "finished" a second time, or "failed" when an idle agent quits. Its
// calls' clocks stop, as at a turn's end, with no verdict.
func (c *chat) endOwnTurnLocked(end model.TurnEnd, failure string) {
	if !c.ownTurn {
		return
	}
	c.wentOnLocked(end) // before the chat reads as settled
	c.ownTurn, c.ownNoted = false, false
	c.stopOwnQuietLocked()
	c.lookRelatedLocked()
	switch {
	case end == model.NotEnded:
		c.statusChangedLocked()
	case !c.kind.tellsOwnEnd():
		if c.endCallsLocked() {
			c.copyLocked(true)
		}
		c.statusChangedLocked()
	default:
		c.turnEndedLocked(end, failure, false)
		c.wishedLocked(end)
		c.pendingChanceLocked() // a waiting change, as statusChangedLocked gives the others (pending.go)
	}
	c.tellEndedLocked() // a turn another chat asked to hear of, once its own turn ended too
}

// tellsOwnEnd says the agent's own turns end with a verdict.
func (k *kind) tellsOwnEnd() bool { return k.transcript != nil || k.inProcess() }

// beginOwnTurnLocked starts the agent's own turn, unless one runs. It ends
// with the usage_update that ends the turn, the agent's word (toldTurnLocked)
// or its quiet.
func (c *chat) beginOwnTurnLocked() {
	if c.ownTurn {
		return
	}
	c.ownTurn = true
	c.beginUsageLocked()
	c.turnFrom = len(c.items) // its notice, or its first step
	c.ownBegan = c.turnFrom
	c.beginsOnLocked() // before the ends it answers are forgotten
	c.answeredLocked() // the turn holds the chat from here
	c.statusChangedLocked()
}

// toldTurnLocked takes the agent's word on whether a turn of its runs, from
// an update's meta. As a prompt of Nushi's starts it is that prompt's turn,
// until the agent says that one ended.
func (c *chat) toldTurnLocked(meta Meta) {
	if c.kind.turnTeller == nil {
		return
	}
	runs, told := c.kind.turnTeller.TurnRuns(meta)
	if !told {
		return
	}
	c.ownTold, c.promptTold = runs, runs && c.promptTold
	switch {
	case runs:
		c.goesOnLocked()
	case c.ownTurn && !c.busyLocked() && c.started.IsZero():
		c.applyLocked(model.TurnEnded{})
	}
}

// goesOnLocked starts the agent's own turn when it said one runs, once the
// chat isn't busy: its word can come before the prompt's answer does, or
// while the chat reopens (Codex takes an active goal up as its session
// loads). The word on a prompt's own turn starts none.
func (c *chat) goesOnLocked() {
	if c.ownTold && !c.promptTold && c.agent != nil && !c.busyLocked() && c.started.IsZero() {
		c.applyLocked(model.TurnStarted{Shown: c.kind.inProcess()}) // such an agent says it once
	}
}

// ownQuiet is the wait for the quiet of the chat's own turn: the wait
// running, if one is, its generation (a wait of an earlier one finds
// itself stale), and whether an update came since it started, and when
// the last did. One wait runs at a time, not one an update: a stirred
// wait that passes waits again for what is left of the quiet.
type ownQuiet struct {
	timer   *time.Timer
	gen     int
	stirred bool
	last    time.Time
}

// stirOwnTurnLocked notes an update of the agent's own turn: the wait for
// its quiet starts, or, running, is put off to the quiet after this one.
func (c *chat) stirOwnTurnLocked() {
	if !c.ownTurn || c.kind.OwnTurnQuiet <= 0 {
		return
	}
	if c.ownQuiet.timer != nil {
		c.ownQuiet.stirred, c.ownQuiet.last = true, time.Now()
		return
	}
	c.waitOwnQuietLocked(c.kind.OwnTurnQuiet)
}

// waitOwnQuietLocked starts a wait of d for the own turn's quiet.
func (c *chat) waitOwnQuietLocked(d time.Duration) {
	c.ownQuiet.gen++
	gen := c.ownQuiet.gen
	c.ownQuiet.stirred = false
	c.ownQuiet.timer = c.svc.timing.quietAfter(d, func() { c.ownQuietPassed(gen) })
}

// stopOwnQuietLocked ends the wait, as the own turn ends.
func (c *chat) stopOwnQuietLocked() {
	if c.ownQuiet.timer != nil {
		c.ownQuiet.timer.Stop()
	}
	c.ownQuiet = ownQuiet{gen: c.ownQuiet.gen + 1}
}

// ownQuietPassed ends the own turn once its quiet has passed, the wait
// of generation gen: unless an update came meanwhile, a tool call of the
// agent's own runs or it waits on the user, which wait once more. The
// transcript's chapter stays open (ownNoted): a turn ended early goes on
// under the same notice.
func (c *chat) ownQuietPassed(gen int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.ownQuiet.gen || !c.ownTurn || c.agent == nil {
		return
	}
	c.ownQuiet.timer = nil
	switch {
	case c.ownQuiet.stirred:
		c.waitOwnQuietLocked(max(c.kind.OwnTurnQuiet-time.Since(c.ownQuiet.last), 0))
		return
	case c.waitsLocked() || c.ownCallRunsLocked():
		c.waitOwnQuietLocked(c.kind.OwnTurnQuiet)
		return
	}
	noted := c.ownNoted
	c.copyLocked(true) // its items have settled
	c.endOwnTurnLocked(model.TurnDone, "")
	c.ownNoted = noted
}

// ownCallRunsLocked says a tool call of the agent's own (not a
// subagent's) runs, seen starting live and not ended.
func (c *chat) ownCallRunsLocked() bool {
	for _, it := range c.items {
		if it.Kind == model.ToolCall && it.Parent == "" && callRunning(it.Status) && !it.Started.IsZero() && it.Ended.IsZero() {
			return true
		}
	}
	return false
}

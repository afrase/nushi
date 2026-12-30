package chats

import (
	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// Another chat's message goes into a running turn as the user's own does,
// at the agent's next chance (ADR 0170's amendment of 2026-12-28): an agent
// that runs others hears of each as it is done, not once its own long turn
// is over. Its note goes with it, and its run is the turn's from then on:
// how that turn ends is how the run does.

// steeredRuns are the runs of other chats' messages in the running turn
// beside the one that began it (turnRun).
type steeredRuns struct {
	out   *promptRun   // of the message that is out for steering now, if it is another chat's
	back  func()       // asks the agent for that message back
	taken []*promptRun // the agent has their messages

	// How the last turn ended, for a message the agent took just then: who
	// ended it (endedBy), which chats were told of it, and the calls whose
	// background tasks it started (turnWorkLocked).
	last  model.ScheduledEnd
	by    string
	heard map[string]bool
	work  []string
}

// steerableLocked is the place of the queue's message that goes into the
// running turn next, -1 for none: the first, unless it starts a turn of its
// own (ownPromptLocked). While an agent that takes a message at once has a
// question open, another chat's message is passed over: it would end the
// question, which is the user's to answer.
//
// A schedule's turn leaves a held queue held (holdAfterTurnLocked), so none of
// it goes into that turn.
func (c *chat) steerableLocked() int {
	if c.turnRun != nil && c.turnRun.held {
		return -1
	}
	for i, m := range c.queue {
		switch r := c.runs[m.ID]; {
		case c.ownPromptLocked(m):
			return -1
		case r != nil && c.kind.SteerAtOnce && len(c.questions) > 0:
		default:
			return i
		}
	}
	return -1
}

// markRunLocked marks it, the item of r's message m, as its sender's, and
// returns what the agent gets: the note, then the message. With no r it is
// the user's, and goes as it is.
func (c *chat) markRunLocked(it *model.Item, m model.Message, r *promptRun) []acp.ContentBlock {
	var tag string
	switch {
	case r == nil:
		return c.blocks(m)
	case r.scheduled():
		it.Scheduled, tag = r.name, scheduledNote(r)
	default:
		it.FromChat, tag = new(r.from.From), fromNote(r.from.From)
	}
	blocks := []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: tag}}}
	if m.Text != "" || c.kind.inProcess() { // an ended turn's label is its tag alone
		blocks = append(blocks, c.blocks(m)...)
	}
	return blocks
}

// startRunLocked starts a turn with r's message, on the chain its sender's
// turn was on (from_chat.go), or with no r the user's.
func (c *chat) startRunLocked(blocks []acp.ContentBlock, r *promptRun) {
	c.turnRun = r
	c.startLocked(blocks)
	if r != nil && !r.scheduled() {
		c.chain = chain{hop: r.from.Hop, budget: r.from.Budget}
	}
}

// steeredLocked notes that the agent took a message into the turn that ends
// with done. The user's makes what the agent sends now a round of the
// user's, as a turn of theirs is (from_chat.go). Another chat's leaves the
// turn's hop and budget: whoever began the turn still has it, and its budget
// bounds what two running turns say to each other. One taken as its turn
// ended ends as that did.
func (c *chat) steeredLocked(r *promptRun, done chan struct{}) {
	switch {
	case r == nil:
		c.chain, c.wish = chain{budget: &model.ChatBudget{}}, nil
	case c.started.IsZero() || c.done != done:
		c.lateLocked(r)
	default:
		c.wish = nil
		c.steered.taken = append(c.steered.taken, r)
	}
}

// requeueRunLocked says whether a run's message that the agent didn't take
// goes back to the queue, its run with it. In a chat that closed meanwhile,
// or with the setting turned off, the queue's sweep is over: the run ends
// here instead. The user's, with no r, always does.
func (c *chat) requeueRunLocked(id string, r *promptRun) bool {
	switch {
	case r == nil:
		return true
	case r.over: // the chat was archived meanwhile, if only for a moment
		return false
	case c.closedLocked() != nil:
		c.finishLocked(r, model.ScheduledEnd{Failure: "The chat closed before its turn."}, false)
		c.tellAllLocked()
		return false
	case !c.svc.chatMessagesOn():
		return false
	}
	if c.runs == nil {
		c.runs = map[string]*promptRun{}
	}
	c.runs[id] = r
	return true
}

// steeredEndLocked finishes the runs that were steered into the turn, which ended
// with e and was began's. A sender that asked to be told hears of the turn
// once, however many messages of its were in it.
func (c *chat) steeredEndLocked(began *promptRun, e model.ScheduledEnd) {
	runs := c.steered.taken
	c.steered.taken, c.steered.last, c.steered.by, c.steered.heard = nil, e, c.endedBy, map[string]bool{}
	c.hearsLocked(began)
	for _, r := range runs {
		if c.hearsLocked(r) {
			c.finishLocked(r, e, false)
		}
	}
}

// hearsLocked says r's sender is to be told of the last turn, and wasn't yet.
func (c *chat) hearsLocked(r *promptRun) bool {
	if r == nil || r.scheduled() || !r.from.Notify || c.steered.heard[r.from.From.ID] {
		return false
	}
	c.steered.heard[r.from.From.ID] = true
	return true
}

// lateLocked ends the run of a message that the agent took as its turn ended
// as that turn did.
func (c *chat) lateLocked(r *promptRun) {
	if !c.hearsLocked(r) {
		return
	}
	by := c.endedBy
	c.endedBy = c.steered.by
	c.finishLocked(r, c.steered.last, false)
	c.endedBy = by
}

// callBackLocked has the agent give back another chat's message that is out,
// as a question to the user opens: it can't go before their answer, and what
// they write instead must.
func (c *chat) callBackLocked() {
	if c.steered.out != nil && c.kind.SteerAtOnce {
		c.steered.back()
	}
}

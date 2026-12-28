package chats

import (
	"strings"

	"github.com/afrase/nushi/internal/model"
)

// A schedule's run that finds nothing to say answers only <nushi-quiet/>
// (ADR 0168): its turn stays in the agent's session, so the agent knows
// it looked, but nothing of it shows. Its items are marked Quiet, which
// the clients draw as nothing and find skips, and its end says Quiet: no
// unread mark, no notice, no push, and the chat isn't updated.

// quietTag is the whole of a quiet run's last answer, trimmed.
const quietTag = "<nushi-quiet/>"

// quietTurn says items, one turn's with its prompt first, are a quiet
// run's: the prompt is a schedule's, no message of the user's came into
// the turn, and the agent's last message, trimmed, is quietTag alone.
// Tool calls before it are allowed.
func quietTurn(items []model.Item) bool {
	if len(items) == 0 || items[0].Kind != model.UserMessage || items[0].Scheduled == "" {
		return false
	}
	last, said := "", false
	for _, it := range items[1:] {
		switch {
		case it.Parent != "":
		case it.Kind == model.UserMessage:
			return false // the user's or another chat's, steered in: the answer is theirs
		case it.Kind == model.AgentMessage:
			last, said = it.Text, true
		}
	}
	return said && strings.TrimSpace(last) == quietTag
}

// takesQuiet says a quiet run's mark goes on it: on any item of the
// run's span but a notice, which is the chat's news whichever turn it
// came in (a Run now offer or a focus chat's note posted meanwhile, a
// schedule the run changed). A retried mark is the run's own answer's
// and goes with it.
func takesQuiet(it model.Item) bool {
	return it.Kind != model.Notice || it.Status == model.NoticeRetried
}

// quietEndLocked marks the turn that just ended quiet if it was a quiet
// run's (quietTurn; a done one only), each item's change told, and says
// whether it was.
func (c *chat) quietEndLocked(end model.TurnEnd) bool {
	if end != model.TurnDone || c.turnFrom >= len(c.items) || !quietTurn(c.items[c.turnFrom:]) {
		return false
	}
	for i := c.turnFrom; i < len(c.items); i++ {
		if takesQuiet(c.items[i]) && !c.items[i].Quiet {
			c.items[i].Quiet = true
			c.publishLocked(c.items[i])
		}
	}
	return true
}

// markQuiet marks the items of each quiet run in a transcript put back
// from a replay and the copy, which may have lost the marks (the replay
// never has them). A run's span reaches the next message of the user's,
// so the notices after it (takesQuiet) keep no mark.
func markQuiet(items []model.Item) {
	for i := 0; i < len(items); {
		j := i + 1
		for j < len(items) && (items[j].Kind != model.UserMessage || items[j].Parent != "") {
			j++
		}
		if quietTurn(items[i:j]) {
			for k := i; k < j; k++ {
				items[k].Quiet = takesQuiet(items[k])
			}
		}
		i = j
	}
}

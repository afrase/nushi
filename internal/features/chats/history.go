package chats

import (
	"slices"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// historyLocked makes the transcript from an agent's own history
// (model.HistoryTold): as it opens the session, and when what it told so
// far doesn't stand any more. The history decides what was said and done,
// and in which order. Nothing is matched by its text: a message, a call and
// a reply go by their ids. What only Nushi knows stays: its notices, a
// message's files and marks, and a message the agent never took.
func (c *chat) historyLocked(e model.HistoryTold) {
	c.itemsBackLocked()
	c.copyLocked(true)
	// saved is the copy as it is written: the items stand for it when they
	// are it.
	var saved []model.Item
	switch {
	case c.copies == nil:
	case c.mirrored && len(c.unsaved) == 0:
		saved = slices.DeleteFunc(slices.Clone(c.items), shownOnly)
	default:
		var err error
		if saved, err = c.copies.Read(c.id); err != nil {
			c.logLocked().Warn("transcript copy not read", "err", err)
		}
		c.unread = err != nil
	}
	have := c.items
	if len(have) == 0 {
		have = c.savedLocked(slices.Clone(saved))
	}
	turn := ""
	if c.turnFrom < len(c.items) {
		turn = c.items[c.turnFrom].ID
	}
	for i := range e.Items {
		if it := &e.Items[i]; it.Kind == model.ToolCall {
			maskCall(it)
		}
	}
	sending := ""
	if c.op == opTurn {
		sending = turn
	}
	items := joined(slices.DeleteFunc(slices.Clone(have), shownOnly), e, len(c.record.Earlier) > 0, sending)
	markQuiet(items)
	for i := range items {
		c.noteID(items[i].ID)
	}
	c.unsent = ""
	if i := lastMessage(items); i >= 0 && items[i].ID != sending && !slices.ContainsFunc(e.Items, func(it model.Item) bool { return it.ID == items[i].ID }) {
		c.unsent = items[i].ID
	}
	c.repinLocked(items)
	c.showLocked(items)
	if c.turnFrom = len(items); turn != "" {
		if i := c.indexLocked(turn); i >= 0 {
			c.turnFrom = i
		}
	}
	clear(c.unsaved)
	clear(c.tails)
	c.saveCopyLocked(saved, items)
	c.logLocked().Info("transcript from the agent's history", "had", len(have), "history", len(e.Items), "shown", len(items))
}

// joined is the agent's history with what only the chat has (have) in its
// place: after the item of the history it came after. earlier says the chat
// had other sessions before this one, whose items the history hasn't: they
// stay, first. sending is the message of the turn that runs, which goes last
// if the history hasn't it yet: what another program did came before it.
func joined(have []model.Item, e model.HistoryTold, earlier bool, sending string) []model.Item {
	told := make(map[string]bool, len(e.Items))
	for _, it := range e.Items {
		told[it.ID] = true
	}
	mine := map[string]model.Item{}
	after := map[string][]model.Item{} // by the id of the item of the history before them; "" for none
	before := ""
	place := map[string]int{} // where in have each item of the history is
	end := -1                 // and the last end of a turn that the chat saw
	var last []model.Item
	for i, it := range have {
		if endsTurn(it) {
			end = i
		}
		switch {
		case told[it.ID]:
			mine[it.ID], before, place[it.ID] = it, it.ID, i
		case it.ID == sending && sending != "":
			last = append(last, it)
		case it.Kind == model.Notice || neverTaken(have, i, told) || earlier && before == "":
			ended(&it)
			after[before] = append(after[before], it)
		}
	}
	out := slices.Clone(after[""])
	prev := ""
	for _, it := range e.Items {
		if i, ok := place[prev]; ok && i < end && it.Kind == model.Notice {
			continue // the chat saw that turn end, and says so
		}
		prev = it.ID
		if it.Kind == model.Notice && it.Text == "" {
			it.Text = stopNotices[it.Status]
		}
		out = append(out, asMine(it, mine, e.Images))
		out = append(out, after[it.ID]...)
	}
	return append(out, last...)
}

// endsTurn says it is a notice of how a turn ended.
func endsTurn(it model.Item) bool {
	return it.Kind == model.Notice && (it.Status == model.NoticeTurnFailed || stopNotices[it.Status] != "")
}

// neverTaken says item i of the transcript is a message the agent never
// had: nothing of the agent's follows it before the next one, only
// notices, if any, or something that is in the agent's history (told), such
// as the work of a turn the message was to go into. (One it has is in its
// history; what a rewind elsewhere took out had an answer, mostly, that
// went with it.)
func neverTaken(items []model.Item, i int, told map[string]bool) bool {
	if items[i].Kind != model.UserMessage {
		return false
	}
	answered := false
	for _, it := range items[i+1:] {
		switch {
		case it.Kind == model.UserMessage:
			return !answered
		case told[it.ID]:
			return true
		case it.Kind != model.Notice:
			answered = true
		}
	}
	return !answered
}

// asMine is it, of the agent's history, with what only the chat's own (of
// mine) knows. A message's words are the chat's: its files and marks are
// apart from them there.
func asMine(it model.Item, mine map[string]model.Item, images func(string) []model.Image) model.Item {
	was, ok := mine[it.ID]
	switch {
	case it.Kind == model.UserMessage && ok:
		return was
	case it.Kind == model.UserMessage && images != nil:
		it.Images = hashed(images(it.ID))
	case ok && it.Kind == model.AgentMessage && !was.Sent.IsZero():
		it.Sent = was.Sent // as it began to arrive
	case ok:
		it.WorksIn = was.WorksIn
		if strings.TrimSpace(it.Text) == strings.TrimSpace(was.Text) && !was.Started.IsZero() {
			it.Started, it.Ended = was.Started, was.Ended
		}
	}
	return it
}

// lastMessage is the index of the last message of the user's, or -1.
func lastMessage(items []model.Item) int {
	for i, it := range slices.Backward(items) {
		if it.Kind == model.UserMessage {
			return i
		}
	}
	return -1
}

// settleRetried ends the wait a retried mark tells of, in a transcript read
// back: nothing waits now.
func settleRetried(it *model.Item) {
	if !it.Again.IsZero() {
		it.Text, it.Again = retriedWords(1), time.Time{}
	}
}

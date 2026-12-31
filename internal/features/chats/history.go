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
// message's files and marks, and a message the agent never took. A side chat
// shows only what came after its fork. A fork's own chat, which starts with
// its chat's items, has only the messages that the agent has.
func (c *chat) historyLocked(e model.HistoryTold) {
	c.itemsBackLocked()
	c.copyLocked(true)
	if c.parent != nil {
		e.Items = e.Items[c.sidePartLocked(e):]
	}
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
	told := func(it model.Item) bool {
		return slices.ContainsFunc(e.Items, func(of model.Item) bool { return of.ID == it.ID })
	}
	untaken := false // in a fork: a message that never got to the agent, and what came of it
	have = slices.DeleteFunc(slices.Clone(have), func(it model.Item) bool {
		if c.op == opFork && it.QuestionCall != "" && !told(model.Item{ID: it.QuestionCall}) {
			return true // of a step that the fork hasn't (forkLocked)
		}
		untaken = c.op == opFork && !told(it) && (untaken || it.Kind == model.UserMessage)
		return untaken || shownOnly(it)
	})
	items := joined(have, e, len(c.record.Earlier) > 0, sending)
	if c.parent == nil && newRewind(e.Items, have) >= 0 {
		c.historyRewoundLocked(have, e, items)
	}
	markQuiet(items)
	for i := range items {
		c.noteID(items[i].ID)
	}
	c.unsent = ""
	if i := lastMessage(items); i >= 0 && items[i].ID != sending && !told(items[i]) {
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

// sidePartLocked is where the side chat's own items begin in its history.
// The session's own begin later when the side chat was archived and brought
// back since: its session is a fork of the one before.
func (c *chat) sidePartLocked(e model.HistoryTold) int {
	if i := slices.IndexFunc(e.Items, func(it model.Item) bool { return it.ID == c.ownFrom }); i >= 0 {
		return i
	}
	return min(e.Before, len(e.Items))
}

// joined is the agent's history with what only the chat has (have) in its
// place: after the item of the history it came after, the latest one if the
// history has them in another order. That is the chat's notices, its questions
// to the user, which the history has only as calls, and what the agent never
// got, without what is in the part that a rewind the chat hasn't
// shown yet cut. earlier says the chat had other sessions before this one,
// whose items the history hasn't: they stay, first. sending is the message of
// the turn that runs, which goes last if the history hasn't it yet: what
// another program did came before it.
func joined(have []model.Item, e model.HistoryTold, earlier bool, sending string) []model.Item {
	told := places(e.Items)
	mine := map[string]model.Item{}
	after := map[string][]model.Item{} // by the id of the item of the history before them; "" for none
	before := -1                       // that item's place there
	place := map[string]int{}          // where in have each item of the history is
	end := -1                          // and the last end of a turn that the chat saw
	var last []model.Item
	rewind := newRewind(e.Items, have)
	cut := false          // in the part that it cut
	var first *model.Item // of that part
	for i, it := range have {
		if endsTurn(it) {
			end = i
		}
		at, stands := told[it.ID]
		switch {
		case stands:
			mine[it.ID], place[it.ID] = it, i
			before = max(before, at)
			// A command that ran on stands after the rewind that cut it, and
			// so does a message sent since.
			cut = rewind >= 0 && at > rewind && it.Kind != model.UserMessage
		case it.ID == sending && sending != "" || len(last) > 0: // it and what came since
			last = append(last, it)
		case slices.Contains(e.Gone, it.ID): // maybe not cut now, but a command that ran on in the chat this one was forked from
			cut = cut || rewind >= 0
		case cut:
		case chatsOwn(it) || earlier && before < 0:
			it = left(it, sending != "")
			follows, behind := "", before
			if call, ok := told[it.QuestionCall]; ok {
				behind = max(behind, call) // in a fork at the text before the call (forkLocked)
			}
			if behind >= 0 {
				follows = e.Items[behind].ID
			}
			after[follows] = append(after[follows], it)
		}
		if cut && first == nil {
			first = &it
		}
	}
	if rewind > 0 && (first == nil || first.Kind != model.UserMessage) {
		// Back to after that step: how its turn went on is gone too, but for
		// the question that it asked.
		step := e.Items[rewind-1].ID
		after[step] = slices.DeleteFunc(after[step], func(it model.Item) bool { return it.Kind != model.Question })
	}
	out := slices.Clone(after[""])
	prev := ""
	for _, it := range e.Items {
		_, shown := place[it.ID]
		if i, ok := place[prev]; ok && i < end && !shown && endsTurn(it) {
			continue // the chat saw that turn end, and says so with a notice of its own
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

// chatsOwn says it is of a kind that a chat may have and its agent's history
// not.
func chatsOwn(it model.Item) bool {
	return it.Kind == model.Notice || it.Kind == model.Question || it.Kind == model.UserMessage
}

// left is an item that the agent's history hasn't, as it stays in the chat.
// While a turn runs, a question may still wait, and a message be on its way.
func left(it model.Item, running bool) model.Item {
	if !running || it.Kind != model.Question {
		ended(&it)
	}
	it.Rewindable = it.Rewindable && running
	return it
}

// newRewind is where in told, an agent's history, the first line of a rewind is
// that the chat hasn't shown (have); -1 for none.
func newRewind(told, have []model.Item) int {
	return slices.IndexFunc(told, func(it model.Item) bool {
		return it.Status == model.NoticeRewound && !slices.ContainsFunc(have, func(h model.Item) bool { return h.ID == it.ID })
	})
}

// historyRewoundLocked is what follows of a rewind that the agent's history
// tells, besides the transcript, items, in place of have: what only Nushi knows
// of the messages is kept or put back (takenOut), the points of the related
// worktrees that it cut go back, and a chat whose first message went is titled
// by the next one, or, once that rewind is undone, by the first again.
func (c *chat) historyRewoundLocked(have []model.Item, e model.HistoryTold, items []model.Item) {
	taken := takenOut(c.record.TakenOut, have, e, items)
	related := c.rewoundLocked(items)
	title, generated := c.record.Title, c.record.GeneratedTitle
	switch i := slices.IndexFunc(items, func(it model.Item) bool { return it.Kind == model.UserMessage }); {
	case i < 0:
		title, generated = "", ""
		c.dropTitleLocked()
	case title == "":
		title = c.promptTitleLocked(items[i].Text)
	}
	c.saveLocked(func(r *model.ChatRecord) {
		r.RelatedWorktrees, r.Title, r.GeneratedTitle, r.TakenOut = related, title, generated, taken
	})
}

// endsTurn says it is a notice of how a turn ended.
func endsTurn(it model.Item) bool {
	return it.Kind == model.Notice && (it.Status == model.NoticeTurnFailed || stopNotices[it.Status] != "")
}

// asMine is it, of the agent's history, with what only the chat's own (of
// mine) knows. A message's words are the chat's: its files and marks are
// apart from them there.
func asMine(it model.Item, mine map[string]model.Item, images func(string) []model.Image) model.Item {
	was, ok := mine[it.ID]
	if it.Kind == model.ToolCall {
		if it.Images = was.Images; len(it.Images) == 0 && images != nil {
			it.Images = hashed(images(it.ID))
		}
	}
	switch {
	case it.Kind == model.UserMessage && ok:
		was.Rewindable = it.Rewindable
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

package chats

import (
	"log/slog"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// What a day's work across chats reads (Nushi's chats_activity tool, the
// assistant's "what did I do yesterday"): each chat's turns in a window,
// from what Nushi holds of it, never from its agent. A chat's copy keeps a
// user message's time as Nushi sent it, an agent message's as it began to
// arrive, a tool call's start and end as the daemon saw them, and no time
// for a notice; a turn's own end isn't kept.

// maxActivityChats is how many chats with something in the window one
// Activity gives the turns of: past it, the chats in the window come as
// records only. A chat read and found with nothing in the window doesn't
// count, or chats changed after the window would use up the reads, and
// narrowing the window would never reach a chat changed before them.
const maxActivityChats = 50

// endWords are the notices that say how a turn ended other than normally,
// in Activity's words.
var endWords = map[string]string{
	model.NoticeCancelled:       "stopped",
	model.NoticeTurnFailed:      "failed",
	model.NoticeRefusal:         "refused",
	model.NoticeMaxTokens:       "limit",
	model.NoticeMaxTurnRequests: "limit",
}

// Activity yields each stored chat but skip with Updated >= from and
// Created < to (a chat used in the window and again after it is kept),
// archived ones too, side chats and hidden ones never (hider), newest
// change first, with its turns whose prompt's Sent is in [from, to), read
// from its copy's heads with only the items it shows picked whole. A chat
// kept by its times but with no turn in the window is left out; one whose
// items can't be read without its agent comes with its record only
// (Copy false), as does one whose copy can't be read now, and once
// maxActivityChats chats were given, every later one does (Unread). It
// never reopens, wakes or marks a chat, nor adds one to those found.
func (s *Service) Activity(from, to time.Time, skip string, yield func(model.ChatActivity) bool) error {
	records, err := s.List()
	if err != nil {
		return err
	}
	records = slices.DeleteFunc(records, func(r model.ChatRecord) bool {
		return r.ID == skip || r.SideOf != nil || lastChange(r).Before(from) || !r.Created.Before(to)
	})
	slices.SortStableFunc(records, func(a, b model.ChatRecord) int { return lastChange(b).Compare(lastChange(a)) })
	read := 0
	for _, r := range records {
		a := model.ChatActivity{Record: r, Status: s.Status(r)}
		if read == maxActivityChats {
			a.Unread = true
			if !yield(a) {
				return nil
			}
			continue
		}
		if err := s.activityOf(&a, from, to); err != nil { // one copy that can't be read leaves the rest
			slog.Warn("transcript copy not read for activity", "chat", r.ID, "err", err)
			a.Copy, a.Turns, a.Untimed = false, nil, 0
		}
		if a.Copy && len(a.Turns) == 0 && a.Untimed == 0 || !a.Copy && !r.HasMessages {
			continue
		}
		read++
		if !yield(a) {
			return nil
		}
	}
	return nil
}

// lastChange is when a chat last changed: a message or a turn's end,
// else its start.
func lastChange(r model.ChatRecord) time.Time {
	if r.Updated.IsZero() {
		return r.Created
	}
	return r.Updated
}

// activityOf fills a's Copy, Turns and Untimed: from its open chat's
// items, or its copy's heads and picks, under the chat's lock while one
// is open; from the copy alone otherwise, so no chat is found for it.
func (s *Service) activityOf(a *model.ChatActivity, from, to time.Time) error {
	s.mu.Lock()
	c := s.chats[a.Record.ID]
	s.mu.Unlock()
	if c == nil {
		if s.copies == nil || !s.copies.Has(a.Record.ID) {
			return nil
		}
		heads, err := s.copies.Heads(a.Record.ID)
		if err != nil {
			return err
		}
		for i := range heads {
			ended(&heads[i])
		}
		return turnsOf(a, heads, from, to, func(picks []model.Item) ([]model.Item, error) {
			found, err := s.copies.Pick(a.Record.ID, itemIDs(picks))
			for i := range found {
				ended(&found[i])
			}
			return found, err
		})
	}
	// Held across the copy's read, as Transcript holds it: let-go items
	// read back meanwhile would leave the heads read here stale.
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.inCopy {
		if len(c.items) == 0 {
			return nil
		}
		return turnsOf(a, c.items, from, to, func(picks []model.Item) ([]model.Item, error) { return picks, nil })
	}
	if !c.copies.Has(c.id) && len(c.aside) == 0 {
		return nil
	}
	heads, err := c.headsLocked()
	if err != nil {
		return err
	}
	return turnsOf(a, heads, from, to, c.wholeLocked)
}

// itemIDs is the ids of items.
func itemIDs(items []model.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

// turnsOf fills a from a chat's items, oldest first, as heads at least
// (kind, status, parent and times): a turn begins at each top-level user
// message, and those sent in [from, to) are kept, with the items they
// show taken whole from whole, in one call; a quiet run's are left out.
func turnsOf(a *model.ChatActivity, items []model.Item, from, to time.Time, whole func([]model.Item) ([]model.Item, error)) error {
	a.Copy = true
	var starts []int
	for i, it := range items {
		if it.Parent == "" && it.Kind == model.UserMessage {
			starts = append(starts, i)
		}
	}
	var turns []turnSpan
	var picks []model.Item
	for n, start := range starts {
		sent := items[start].Sent
		if sent.IsZero() {
			a.Untimed++
			continue
		}
		if sent.Before(from) || !sent.Before(to) {
			continue
		}
		stop := len(items)
		if n+1 < len(starts) {
			stop = starts[n+1]
		}
		k := spanOf(items, start, stop)
		turns = append(turns, k)
		for _, i := range []int{k.prompt, k.reply, k.end} {
			if i >= 0 {
				picks = append(picks, items[i])
			}
		}
	}
	if len(turns) == 0 {
		return nil
	}
	found, err := whole(picks)
	if err != nil {
		return err
	}
	byID := make(map[string]*model.Item, len(found))
	for i := range found {
		byID[found[i].ID] = &found[i]
	}
	lastStart := starts[len(starts)-1]
	for _, k := range turns {
		t := model.TurnActivity{Prompt: byID[items[k.prompt].ID], Last: k.last}
		if t.Prompt == nil { // gone from the copy between its heads and the pick
			continue
		}
		if k.reply >= 0 {
			t.Reply = byID[items[k.reply].ID]
		}
		if quietRun(t) {
			continue
		}
		t.End = turnEnd(items, k.prompt, k.end, byID, k.prompt == lastStart, a.Status)
		a.Turns = append(a.Turns, t)
	}
	return nil
}

// quietRun says t is a quiet scheduled run's, which the clients draw as
// nothing (quiet.go): marked so, or, in a copy that lost the mark, a
// schedule's prompt answered only with the quiet tag.
func quietRun(t model.TurnActivity) bool {
	if t.Prompt.Quiet {
		return true
	}
	return t.Reply != nil && quietTurn([]model.Item{*t.Prompt, *t.Reply})
}

// turnEnd is how the turn that begins at items[start] ended: its notice
// (items[end], whole in byID), else for the chat's last turn whether it
// runs or waits on the user, else done.
func turnEnd(items []model.Item, start, end int, byID map[string]*model.Item, last bool, st model.Status) string {
	if end >= 0 {
		word := endWords[items[end].Status]
		if n := byID[items[end].ID]; word == "failed" && n != nil && n.Text != "" {
			word += ": " + n.Text
		}
		return word
	}
	if !last {
		return "done"
	}
	for _, it := range items[start:] {
		if (it.Kind == model.Permission || it.Kind == model.Question) && it.Status == "pending" {
			return "waiting"
		}
	}
	switch {
	case st.Waiting:
		return "waiting"
	case st.Busy:
		return "running"
	}
	return "done"
}

// turnSpan is a turn among a chat's items: the indexes of its prompt, its
// last top-level agent message and the notice that says how it ended (-1:
// none), and the latest time any of its items has.
type turnSpan struct {
	prompt, reply, end int
	last               time.Time
}

// spanOf is the turn of items[start:stop], items[start] its prompt.
func spanOf(items []model.Item, start, stop int) turnSpan {
	k := turnSpan{prompt: start, reply: -1, end: -1}
	for i := start; i < stop; i++ {
		it := items[i]
		k.last = latest(latest(k.last, it.Sent), latest(it.Started, it.Ended))
		switch {
		case it.Parent != "":
		case it.Kind == model.AgentMessage:
			k.reply = i
		case it.Kind == model.Notice && endWords[it.Status] != "":
			k.end = i
		}
	}
	return k
}

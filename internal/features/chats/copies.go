package chats

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// Nushi keeps its own read-only copy of each chat's transcript, as it was
// shown (ADR 0047), for what the agent no longer replays: what came before
// a compaction, and a chat whose session the agent deleted. The agent's
// session stays the source: the copy is never sent to it. Items are written
// as they settle (a message once another item follows it, a tool call once
// it ended, all of them when a turn ends or the agent stops), not as they
// stream. Side chats have none (Fork leaves their copies nil): nobody sees
// them again.

// Copies keeps the copies (internal/transcripts).
//
//nolint:interfacebloat // the one store of the copies, as chats use it: written as items settle, read whole, or read by heads and picks without a whole read (letgo.go)
type Copies interface {
	// Append adds items, or writes again ones it has; after[i] is the item
	// before items[i] in the transcript ("" for the first).
	Append(chat string, items []model.Item, after []string) error
	// Cut takes item and every item after it out; Drop that item only.
	Cut(chat, item string) error
	Drop(chat, item string) error
	// Replace writes a chat's copy anew.
	Replace(chat string, items []model.Item) error
	// Read returns a chat's copy; nil when it has none.
	Read(chat string) ([]model.Item, error)
	// Heads returns a chat's copy with only each item's ID, Kind, Status,
	// Parent and WorktreePath, and its images' MimeType and Hash; Pick
	// those of its items whose ids are ids, whole, reading only them.
	Heads(chat string) ([]model.Item, error)
	Pick(chat string, ids []string) ([]model.Item, error)
	// ImageData returns the bytes of a chat's image of hash, an error if
	// they aren't size long (0: any); what a chat holds as a reference
	// (images.go).
	ImageData(chat, hash string, size int64) ([]byte, error)
	Delete(chat string) error
	Has(chat string) bool
	// List returns every chat's copy, largest first.
	List() ([]model.TranscriptCopy, error)
}

// reopenNotices are the statuses of a failed reopen's notice: each of
// failedLocked's reasons.
var reopenNotices = []string{model.NoticeReopenFailed, model.NoticeNotReady, model.NoticeFolderGone}

// stateNotices are the statuses of the other notices that are the chat's
// state: its session gone, and the marks the merge of a copy and the
// agent's replay draws.
var stateNotices = []string{model.NoticeSessionGone, model.NoticeCompacted, model.NoticeHistoryDiffers, model.NoticeCompacting}

// shownOnly says an item is the chat's state rather than its history:
// notices of how its reopen went, and those the merge of a copy and the
// agent's replay draws. The copy never has them.
func shownOnly(it model.Item) bool {
	return it.Kind == model.Notice && (slices.Contains(reopenNotices, it.Status) || slices.Contains(stateNotices, it.Status))
}

// settled says an item is as it will stay, as far as the transcript can
// tell: a message once another item follows it (last says none does), a
// tool call once it ended, a prompt or question once answered, a retried
// mark once its wait is over; a plan changes until the turn ends.
func settled(it *model.Item, last bool) bool {
	switch it.Kind {
	case model.AgentMessage, model.Thought:
		return !last
	case model.ToolCall:
		return callEnded(it.Status)
	case model.Permission, model.Question:
		return it.Status != "pending"
	case model.Plan:
		return false
	case model.Notice:
		return it.Again.IsZero() // a wait to try again may end with no try (retried.go)
	default:
		return true
	}
}

// writesCopyLocked says the chat writes its copy now: while copies are
// on (Keep transcripts), and always for the assistant's chat, whose day
// files keep every word in plain text anyway and whose Today shows only
// the talk since its last roll without it (ADR 0168).
func (c *chat) writesCopyLocked() bool { return c.copiesOn() || c.record.Assistant }

// copyLocked writes the items that changed since the copy last had them
// and have settled, or with all every one of them (a turn ended, the agent
// stopped), then holds their images as references (images.go); a row
// whose running command's output alone changed (tails) waits for all. While
// copies are off, or the copy couldn't be read (unread), nothing is
// written.
func (c *chat) copyLocked(all bool) {
	if c.copies == nil || len(c.unsaved) == 0 && (!all || len(c.tails) == 0) || c.halting || c.unlisted { // being deleted, or not there yet: its items stay unsaved (unhaltLocked)
		return
	}
	if !c.writesCopyLocked() || c.unread {
		clear(c.unsaved)
		clear(c.tails)
		c.mirrored = false
		return
	}
	var items []model.Item
	var after []string
	var written []int
	prev := ""
	for i := range c.items {
		it := &c.items[i]
		if shownOnly(*it) {
			delete(c.unsaved, it.ID)
			continue
		}
		if c.unsaved[it.ID] && (all || settled(it, i == len(c.items)-1)) || all && c.tails[it.ID] {
			items, after, written = append(items, *it), append(after, prev), append(written, i)
		}
		prev = it.ID
	}
	// Items leave unsaved only once written: after a failed write (a full
	// disk, say) the next one tries them again, or the copy would never
	// have them. Written under the chat's lock on purpose: what is marked
	// written below is what was written, with no change between, and the
	// chat's appends land in the order its items changed.
	if err := c.copies.Append(c.id, items, after); err != nil {
		c.mirrored = false
		c.logLocked().Warn("transcript copy not written", "items", len(items), "err", err)
		return
	}
	if all {
		clear(c.unsaved) // items gone meanwhile too
		clear(c.tails)
	}
	for _, it := range items {
		delete(c.unsaved, it.ID)
		delete(c.tails, it.ID)
	}
	for _, i := range written {
		c.byRefLocked(i)
	}
}

// cutCopyLocked cuts the copy where the transcript was cut, before item
// (a rewind), whether copies are on or not: the copy keeps to what the chat
// shows.
func (c *chat) cutCopyLocked(item string) {
	for id := range c.unsaved {
		if c.indexLocked(id) < 0 {
			delete(c.unsaved, id)
		}
	}
	for id := range c.tails {
		if c.indexLocked(id) < 0 {
			delete(c.tails, id)
		}
	}
	switch {
	case c.copies == nil, item == "": // "": nothing the copy holds is cut
	case c.halting: // being deleted: a write would make the copy again
		c.mirrored = false
	default:
		if err := c.copies.Cut(c.id, item); err != nil {
			c.mirrored = false
			c.logLocked().Warn("transcript copy not cut", "err", err)
		}
	}
}

// dropCopyLocked takes an item that's gone from the transcript out of the
// copy, if it may be in it. One that is unsaved may be too, as it was before
// it changed.
func (c *chat) dropCopyLocked(it model.Item) {
	delete(c.tails, it.ID)
	delete(c.unsaved, it.ID)
	if shownOnly(it) || c.copies == nil {
		return
	}
	if c.halting { // being deleted: a write would make the copy again
		c.mirrored = false
		return
	}
	if err := c.copies.Drop(c.id, it.ID); err != nil {
		c.mirrored = false
		c.logLocked().Warn("transcript copy: item not dropped", "err", err)
	}
}

// CopyEntry is a chat's copy as Settings lists it: whose it is.
type CopyEntry struct {
	model.TranscriptCopy
	Title, Agent string // "" for a chat Nushi no longer has
}

// ListCopies returns every chat's copy, largest first, but the
// assistant's while it is off (ShowAssistant).
func (s *Service) ListCopies() ([]CopyEntry, error) {
	if s.copies == nil {
		return nil, nil
	}
	list, err := s.copies.List()
	if err != nil {
		return nil, err
	}
	stored, err := s.sessions.Sessions()
	if err != nil {
		return nil, err
	}
	// By id: thousands of chats would make a search per copy quadratic.
	hides := s.hider(stored)
	byID := make(map[string]model.ChatRecord, len(stored))
	for _, sess := range stored {
		byID[sess.ID] = sess
	}
	out := make([]CopyEntry, 0, len(list))
	for _, c := range list {
		e := CopyEntry{TranscriptCopy: c}
		if sess, ok := byID[c.Chat]; ok {
			if hides(sess) {
				continue
			}
			e.Title, e.Agent = cmp.Or(sess.Name, sess.Title), sess.Agent
		}
		out = append(out, e)
	}
	return out, nil
}

// ClearCopies deletes the copies of chats, and returns how many there were
// and their size; the assistant's chat's is never cleared, by hand or by
// its age (writesCopyLocked). A chat goes on as before, its history from
// its agent alone; one whose session its agent deleted stays, marked
// again, with its notice alone once what it held is dropped (gone.go).
func (s *Service) ClearCopies(ctx context.Context, chats []string) (n int, bytes int64, err error) {
	if s.copies == nil {
		return 0, 0, nil
	}
	list, err := s.copies.List()
	if err != nil {
		return 0, 0, err
	}
	stored, err := s.sessions.Sessions()
	if err != nil {
		return 0, 0, err
	}
	known, kept := make(map[string]bool, len(stored)), map[string]bool{}
	for _, sess := range stored {
		known[sess.ID] = true
		kept[sess.ID] = sess.Assistant // never cleared (writesCopyLocked)
	}
	for _, c := range list {
		if !slices.Contains(chats, c.Chat) || kept[c.Chat] {
			continue
		}
		s.mu.Lock()
		ch := s.chats[c.Chat]
		s.mu.Unlock()
		if ch == nil && known[c.Chat] { // its record keeps that the copy was cleared (CopyCleared)
			ch, _ = s.listed(c.Chat) // nil: deleted meanwhile
		}
		if ch == nil {
			if err := s.copies.Delete(c.Chat); err != nil {
				return n, bytes, err
			}
			n, bytes = n+1, bytes+c.Bytes
			continue
		}
		// An open chat shows on what it has, so items it let go come back
		// before the copy goes, and the images it and its side chats' bases
		// hold as references; one nothing shows drops them (dropLetGoLocked).
		ch.mu.Lock()
		if ch.inCopy && ch.agent == nil && !ch.busyLocked() && (s.viewers == nil || !s.viewers.Shown(ch.id)) {
			ch.dropLetGoLocked()
		} else {
			ch.itemsBackLocked()
			ch.unrefLocked()
		}
		err := s.copies.Delete(c.Chat)
		ch.mirrored, ch.unread = false, ch.unread && err != nil // a new copy starts empty
		if err == nil {
			ch.saveLocked(func(r *model.ChatRecord) { r.CopyCleared = time.Now() })
		}
		gone := ch.sessionGone
		ch.mu.Unlock()
		if err != nil {
			return n, bytes, err
		}
		n, bytes = n+1, bytes+c.Bytes
		if gone {
			s.expire(ctx, ch, "its transcript's copy was cleared")
		}
	}
	return n, bytes, nil
}

// Older returns the chats whose copies were last written before age ago.
func (s *Service) Older(age time.Duration) ([]string, error) {
	if s.copies == nil {
		return nil, nil
	}
	list, err := s.copies.List()
	var ids []string
	for _, c := range list {
		if time.Since(c.Modified) > age {
			ids = append(ids, c.Chat)
		}
	}
	return ids, err
}

func (s *Service) clearOlder(age time.Duration) {
	ids, err := s.Older(age)
	if err == nil && len(ids) > 0 {
		var n int
		var bytes int64
		n, bytes, err = s.ClearCopies(s.ctx, ids)
		slog.Info("transcript copies cleared", "why", "older than "+age.String(), "copies", n, "bytes", bytes)
	}
	if err != nil {
		slog.Warn("clearing old transcript copies", "err", err)
	}
}

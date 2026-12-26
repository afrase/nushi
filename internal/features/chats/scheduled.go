package chats

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// A schedule's prompt (ADR 0168) is a turn of its own in the chat: a bare
// <nushi-scheduled name="…" due="…"/> note, its own text block, then the
// schedule's text, its user item marked Scheduled with the schedule's
// name. A plain queued message would not do: the queue steers into a
// running turn where the agent can be steered, and holds after a stopped
// or failed turn until the user sends something. A schedule's message is
// never steered and never held: it waits for the chat to be idle and
// starts the next turn. Its run's outcome comes back on a channel, once.

// promptRun is a prompt that isn't the user's own, queued or in its
// turn: a schedule's (name, due, end), or, with from, another chat's
// message (from_chat.go). Both are never steered and leave the chat's
// Updated alone until their turn ends; only a schedule's goes past a held
// queue.
type promptRun struct {
	name string
	due  time.Time
	// held says the chat's queue was held when a schedule's turn began:
	// the turn's end holds it again, for the user's next message alone
	// releases it.
	held bool
	end  chan model.ScheduledEnd // a schedule's: one value, then closed
	from *model.ChatRun          // another chat's message
}

// scheduled says the run is a schedule's.
func (r *promptRun) scheduled() bool { return r.from == nil }

// finishLocked says how the run ended. A run is finished once: whoever
// takes it out of the chat (its turn's end, the queue's) finishes it. A
// schedule's outcome goes on its channel; another chat's message that
// asked to be told (notify) waits in c for the chat to settle, when its
// turn was done or failed, or its reopen failed (reopenFailed).
func (c *chat) finishLocked(r *promptRun, e model.ScheduledEnd, reopenFailed bool) {
	if r.scheduled() {
		r.end <- e
		close(r.end)
		return
	}
	c.chatRunEndedLocked(r.from, e, reopenFailed)
}

// dueFormat is how a run's due time goes in its note: the wall clock's
// minute, as its schedule says it.
const dueFormat = "2006-01-02T15:04"

// scheduledNote is the note before a run's text.
func scheduledNote(r *promptRun) string {
	return note("scheduled", "name", r.name, "due", r.due.Format(dueFormat))
}

// scheduledTag matches a scheduled note's name, the attribute note writes
// first.
var scheduledTag = regexp.MustCompile(`^<nushi-scheduled name="([^"]*)"`)

// noteUnescapes reads a note's attribute back as written (noteEscapes).
var noteUnescapes = strings.NewReplacer("&quot;", `"`, "&lt;", "<", "&gt;", ">", "&amp;", "&")

// scheduledName is the schedule's name in the notes at the start of a
// replayed user message, read before unnoted takes them off; "" when none
// is a scheduled note.
func scheduledName(text string) string {
	for {
		loc := noteTag.FindStringIndex(text)
		if loc == nil {
			return ""
		}
		if m := scheduledTag.FindStringSubmatch(text[:loc[1]]); m != nil {
			return noteUnescapes.Replace(m[1])
		}
		text = text[loc[1]:]
	}
}

// PromptScheduled sends a schedule's prompt to the chat as a turn of its
// own (see above), with name its schedule's name and due the slot it ran
// for, and returns the channel its outcome comes on: the turn's end, or
// why it never ran (Unqueue, the chat closing, its reopen failing). It
// goes as text, never as one of the commands Nushi runs in the agent's
// place: a schedule saying /compact sends those words. It wakes an asleep
// chat as any message does, and is refused (ErrRestarting) once the daemon
// rests.
func (s *Service) PromptScheduled(ctx context.Context, chatID, name, text string, due time.Time) (<-chan model.ScheduledEnd, error) {
	if s.resting.Load() {
		return nil, ErrRestarting
	}
	r := &promptRun{name: name, due: due, end: make(chan model.ScheduledEnd, 1)}
	if _, err := s.promptAs(ctx, chatID, model.Message{Text: text}, SendQueue, r); err != nil {
		return nil, err
	}
	return r.end, nil
}

// queueRunLocked puts a run's message m, with its id, at the queue's end.
func (c *chat) queueRunLocked(m model.Message, r *promptRun) {
	if c.runs == nil {
		c.runs = map[string]*promptRun{}
	}
	c.runs[m.ID] = r
	c.queue = append(c.queue, m)
	c.queueChangedLocked()
}

// sendRunLocked shows a run's message in the transcript and starts its
// turn, its note first. Unlike the user's, it leaves the chat's Updated
// alone: the turn's end sets it, unless the run stayed quiet.
func (c *chat) sendRunLocked(m model.Message, r *promptRun) {
	if c.agent == nil {
		c.finishLocked(r, model.ScheduledEnd{Failure: "The agent isn't running."}, false)
		return
	}
	it := c.userItem(&m)
	tag := scheduledNote(r)
	if r.scheduled() {
		it.Scheduled = r.name
	} else {
		it.FromChat, tag = new(r.from.From), fromNote(r.from.From)
	}
	c.addLocked(it)
	t := c.promptTitleLocked(m.Text)
	c.saveLocked(func(s *model.ChatRecord) {
		s.HasMessages = true
		if s.Title == "" {
			s.Title = t
		}
	})
	if r.scheduled() {
		r.held = c.held
	}
	c.turnRun = r
	blocks := []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: tag}}}
	if m.Text != "" || c.kind.inProcess() { // an ended turn's label is its tag alone
		blocks = append(blocks, c.blocks(m)...)
	}
	c.startLocked(blocks)
	if !r.scheduled() { // the chain its sender's turn was on (from_chat.go)
		c.chain = chain{hop: r.from.Hop, budget: r.from.Budget}
	}
}

// runEndLocked finishes the running turn's run, if a run's prompt began
// it, as the turn ended, and says whether the queue stays held: it was
// when a schedule's run began. Whether the turn made a tool call (Acted)
// is the caller's to say: a failed run that did may have acted, so the
// scheduler doesn't try it again. Every run that never got its turn ends
// with Acted false.
func (c *chat) runEndLocked(e model.ScheduledEnd) (held bool) {
	r := c.turnRun
	if r == nil {
		return false
	}
	c.turnRun = nil
	c.finishLocked(r, e, false)
	return r.held
}

// actedLocked says the running turn made a tool call: an item since its
// prompt is one. The harness's own compaction is no act, nor is what the
// prompt itself loaded.
func (c *chat) actedLocked() bool {
	return slices.ContainsFunc(c.items[min(c.turnFrom, len(c.items)):], func(it model.Item) bool {
		return it.Kind == model.ToolCall && !it.Compaction && !it.OfMessage
	})
}

// isRunLocked says the queued message id is a run's: never steered.
func (c *chat) isRunLocked(id string) bool { return c.runs[id] != nil }

// unqueuedLocked finishes the run of a message taken out of the queue
// (Unqueue, a schedule's Send now), if it is a run's.
func (c *chat) unqueuedLocked(id string) {
	if r := c.runs[id]; r != nil {
		delete(c.runs, id)
		c.finishLocked(r, model.ScheduledEnd{Failure: "It was taken out of the queue.", Unqueued: true}, false)
	}
}

// dropRunsLocked takes every run's message out of the queue and finishes
// it with why it never ran: the chat closed, or (reopenFailed) couldn't
// reopen. The user's messages stay, for the next try.
func (c *chat) dropRunsLocked(why string, reopenFailed bool) {
	if len(c.runs) == 0 {
		return
	}
	c.queue = slices.DeleteFunc(c.queue, func(m model.Message) bool { return c.isRunLocked(m.ID) })
	for id, r := range c.runs {
		delete(c.runs, id)
		c.finishLocked(r, model.ScheduledEnd{Failure: why}, reopenFailed)
	}
	c.queueChangedLocked()
}

// firstScheduledLocked is the place of the queue's first schedule's
// message, or -1.
func (c *chat) firstScheduledLocked() int {
	return slices.IndexFunc(c.queue, func(m model.Message) bool {
		r := c.runs[m.ID]
		return r != nil && r.scheduled()
	})
}

// sendQueuedLocked sends the queue's message at i as the next prompt.
func (c *chat) sendQueuedLocked(i int) {
	m := c.queue[i]
	c.queue = slices.Delete(c.queue, i, i+1)
	r := c.runs[m.ID]
	delete(c.runs, m.ID)
	c.queueChangedLocked()
	if r != nil {
		c.sendRunLocked(m, r)
		return
	}
	c.sendLocked(c.imagesTakenLocked(m))
}

// ErrRunEnded refuses StopRun once the run it names no longer runs.
var ErrRunEnded = errors.New("that run has already ended")

// StopRun stops the chat's running turn as Stop does, the message not
// taken back, only while that turn is the run of the schedule name due
// at due (schedule.Stopper, the schedule sheet's Stop): checked and
// stopped under one hold of the chat, so a turn that began since (the
// user's, another schedule's) is never the one stopped. It waits for the
// turn's end as Stop does, up to stopGrace or ctx.
func (s *Service) StopRun(ctx context.Context, chatID, name string, due time.Time) error {
	c, err := s.find(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	r := c.turnRun
	if r == nil || r.name != name || !r.due.Equal(due) || c.started.IsZero() {
		c.mu.Unlock()
		return ErrRunEnded
	}
	done := c.done
	err = c.cancelLocked()
	c.mu.Unlock()
	if err != nil {
		return err
	}
	select {
	case <-done:
	case <-ctx.Done():
	case <-time.After(s.timing.stopGrace()):
	}
	return nil
}

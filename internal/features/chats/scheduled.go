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

// scheduledRun is a schedule's prompt in a chat, queued or in its turn.
type scheduledRun struct {
	name string
	due  time.Time
	// held says the chat's queue was held when its turn began: the turn's
	// end holds it again, for the user's next message alone releases it.
	held bool
	end  chan model.ScheduledEnd // one value, then closed
}

// finish says how the run ended. A run is finished once: whoever takes it
// out of the chat (its turn's end, the queue's) finishes it.
func (r *scheduledRun) finish(e model.ScheduledEnd) {
	r.end <- e
	close(r.end)
}

// dueFormat is how a run's due time goes in its note: the wall clock's
// minute, as its schedule says it.
const dueFormat = "2006-01-02T15:04"

// scheduledNote is the note before a run's text.
func scheduledNote(r *scheduledRun) string {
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
	r := &scheduledRun{name: name, due: due, end: make(chan model.ScheduledEnd, 1)}
	if err := s.promptAs(ctx, chatID, model.Message{Text: text}, SendQueue, r); err != nil {
		return nil, err
	}
	return r.end, nil
}

// queueScheduledLocked puts a schedule's message m, with its id, at the
// queue's end.
func (c *chat) queueScheduledLocked(m model.Message, r *scheduledRun) {
	if c.scheduled == nil {
		c.scheduled = map[string]*scheduledRun{}
	}
	c.scheduled[m.ID] = r
	c.queue = append(c.queue, m)
	c.queueChangedLocked()
}

// sendScheduledLocked shows a schedule's message in the transcript and
// starts its turn. Unlike the user's, it leaves the chat's Updated alone:
// the turn's end sets it, unless the run stayed quiet.
func (c *chat) sendScheduledLocked(m model.Message, r *scheduledRun) {
	if c.agent == nil {
		r.finish(model.ScheduledEnd{Failure: "The agent isn't running."})
		return
	}
	it := userItem(m)
	it.Scheduled = r.name
	c.addLocked(it)
	t := c.promptTitleLocked(m.Text)
	c.saveLocked(func(s *model.ChatRecord) {
		s.HasMessages = true
		if s.Title == "" {
			s.Title = t
		}
	})
	r.held, c.turnRun = c.held, r
	tag := acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: scheduledNote(r)}}
	c.startLocked(append([]acp.ContentBlock{tag}, c.blocks(m)...))
}

// scheduledEndLocked finishes the running turn's run, if a schedule's
// prompt began it, as the turn ended, and says whether the queue stays
// held: it was when the run began. Whether the turn made a tool call
// (Acted) is the caller's to say: a failed run that did may have acted,
// so the scheduler doesn't try it again. Every run that never got its
// turn ends with Acted false.
func (c *chat) scheduledEndLocked(e model.ScheduledEnd) (held bool) {
	r := c.turnRun
	if r == nil {
		return false
	}
	c.turnRun = nil
	r.finish(e)
	return r.held
}

// actedLocked says the running turn made a tool call: an item since its
// prompt is one. The harness's own compaction is no act.
func (c *chat) actedLocked() bool {
	return slices.ContainsFunc(c.items[min(c.turnFrom, len(c.items)):], func(it model.Item) bool {
		return it.Kind == model.ToolCall && !it.Compaction
	})
}

// isScheduledLocked says the queued message id is a schedule's.
func (c *chat) isScheduledLocked(id string) bool { return c.scheduled[id] != nil }

// unqueuedLocked finishes the run of a message taken out of the queue
// (Unqueue, Send now), if it is a schedule's.
func (c *chat) unqueuedLocked(id string) {
	if r := c.scheduled[id]; r != nil {
		delete(c.scheduled, id)
		r.finish(model.ScheduledEnd{Failure: "It was taken out of the queue.", Unqueued: true})
	}
}

// dropScheduledLocked takes every schedule's message out of the queue and
// finishes its run with why it never ran: the chat closed, or couldn't
// reopen. The user's messages stay, for the next try.
func (c *chat) dropScheduledLocked(why string) {
	if len(c.scheduled) == 0 {
		return
	}
	c.queue = slices.DeleteFunc(c.queue, func(m model.Message) bool { return c.isScheduledLocked(m.ID) })
	for id, r := range c.scheduled {
		delete(c.scheduled, id)
		r.finish(model.ScheduledEnd{Failure: why})
	}
	c.queueChangedLocked()
}

// firstScheduledLocked is the place of the queue's first schedule's
// message, or -1.
func (c *chat) firstScheduledLocked() int {
	return slices.IndexFunc(c.queue, func(m model.Message) bool { return c.isScheduledLocked(m.ID) })
}

// sendQueuedLocked sends the queue's message at i as the next prompt.
func (c *chat) sendQueuedLocked(i int) {
	m := c.queue[i]
	c.queue = slices.Delete(c.queue, i, i+1)
	r := c.scheduled[m.ID]
	delete(c.scheduled, m.ID)
	c.queueChangedLocked()
	if r != nil {
		c.sendScheduledLocked(m, r)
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

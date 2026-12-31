package chats

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// forkPointLocked is where a rewind to just before a new user message forks
// the session: the last message of the agent's own (not a subagent's),
// if the agent named it; "" if there is none, or if a user message comes
// after it (one the agent answered without words: a fork there would drop
// it).
func (c *chat) forkPointLocked() string { return forkPoint(c.items) }

// forkPoint is what forkPointLocked says of items.
func forkPoint(items []model.Item) string {
	for _, it := range slices.Backward(items) {
		if it.Kind == model.UserMessage {
			return ""
		} else if it.Kind == model.AgentMessage && it.Parent == "" && it.Status != model.StoppedBySafeguards { // the agent keeps nothing of a stopped one
			if !Forkable(it) { // no messageId: can't fork there
				return ""
			}
			return it.ID
		}
	}
	return ""
}

// rewindableLocked says whether the chat can be rewound to just before its
// item i, a user message (see model.Item.Rewindable), by a fork.
func (c *chat) rewindableLocked(i int) bool {
	return c.forkAt != nil && c.agent != nil && c.parent == nil && c.items[i].Rewindable && !c.rewindsInPlace()
}

// Rewind cuts a chat back to just before one of its user messages and
// returns that message. The agent's session is forked at the agent's last
// message before it (or, before the first message, a new session starts):
// a new session id, the same chat. The old session stays as one the chat
// had before (Earlier), so Delete still deletes it. Files aren't rewound.
// An agent that goes back in place does that instead (Rewinder), also to
// after a step of its own, with no message returned.
func (s *Service) Rewind(ctx context.Context, chatID, itemID string) (model.Message, error) {
	if err := s.notAssistant(chatID); err != nil {
		return model.Message{}, err
	}
	c, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return model.Message{}, err
	}
	c.mu.Lock()
	if c.rewindsInPlace() {
		c.mu.Unlock()
		return c.rewindInPlace(ctx, itemID)
	}
	r, err := c.beginRewindLocked(itemID)
	c.mu.Unlock()
	if err != nil {
		return model.Message{}, err
	}
	return c.rewind(ctx, itemID, r)
}

// rewindStart is a rewind begun: the message going back, and what the fork
// needs, taken under the lock.
type rewindStart struct {
	msg         model.Message
	agent       Agent
	sid, folder string
	at          forkCut
	forkAt      func(string) Meta
	// stop says a Stop does it: a failure's notice is then takenBackText, as
	// the message goes back to the box all the same.
	stop bool
}

// takenBackText is the notice of a message a Stop gave back but couldn't
// take out of the agent's history.
const takenBackText = "Your message is back in the box to edit; the agent still has it in its history."

// beginRewindLocked checks that the chat can be rewound to just before
// its message itemID now, reads the message back and holds the chat for
// the rewind (opRewind), which rewind then does.
func (c *chat) beginRewindLocked(itemID string) (rewindStart, error) {
	i := c.indexLocked(itemID)
	if err := c.workingLocked("rewind"); err != nil {
		return rewindStart{}, err
	}
	switch {
	case i < 0 || c.items[i].Kind != model.UserMessage:
		return rewindStart{}, errors.New("no such message")
	case !c.rewindableLocked(i):
		return rewindStart{}, errors.New("the agent can't rewind to this message")
	}
	r := rewindStart{msg: messageOf(c.items[i]), agent: c.agent, sid: c.sid, folder: c.record.Folder, at: forkCut{c.items[i].ForkAt, nextOf(c.items[i:])}, forkAt: c.forkAt}
	var err error
	if r.msg.Images, err = c.imagesWithBytes(r.msg.Images); err != nil { // before the cut, which may take their files
		return rewindStart{}, fmt.Errorf("couldn't read the message's images back: %w", err)
	}
	c.beginOpLocked(opRewind)
	c.statusChangedLocked()
	return r, nil
}

// rewind does the rewind beginRewindLocked began, to just before itemID.
func (c *chat) rewind(ctx context.Context, itemID string, r rewindStart) (model.Message, error) {
	msg, agent, sid, folder, at := r.msg, r.agent, r.sid, r.folder, r.at.id
	// What changes the agent's sessions goes on when the app goes: its
	// result is a session the chat must keep or throw away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	var next string
	var config []model.ConfigOption
	var err error
	if at == "" {
		next, config, err = c.newSession(ctx, agent, folder)
	} else {
		next, config, err = c.forkSession(ctx, agent, sid, folder, r.at.meta(r.forkAt))
	}
	mode, picks, err := func() (string, map[string]string, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		i := c.indexLocked(itemID) // looked up again: the lock was let go
		switch {
		case err != nil:
		case c.agent != agent:
			err = errors.New("the agent quit")
		case i < 0:
			err = errors.New("the message is gone")
		}
		if err != nil {
			if next != "" { // made, then not used: Delete deletes it, or the next reopen
				c.throwawayLocked([]string{next}, false)
			}
			if r.stop {
				c.noticeLocked(model.NoticeTakenBack, takenBackText)
			} else {
				c.noticeLocked(model.NoticeError, "Couldn't rewind the chat: "+ErrorWords(err))
			}
			return "", nil, err
		}
		first := !slices.ContainsFunc(c.items[:i], func(it model.Item) bool { return it.Kind == model.UserMessage })
		// The fork ends with the agent's message at: what came after it
		// (tool calls the agent made after its last text) goes too.
		if j := c.indexLocked(at); at != "" && j >= 0 && j < i {
			i = j + 1
		}
		c.sid, c.config, c.reapplying = next, config, true
		c.emitLocked(model.Event{ChatID: c.id, Cut: c.items[i].ID})
		cut := copyCut(c.items[i:])
		related := c.rewoundLocked(c.items[:i])
		c.items = c.items[:i]
		c.cutCopyLocked(cut)
		if first {
			c.dropTitleLocked()
		}
		c.emitLocked(model.Event{ChatID: c.id, Config: c.configShownLocked()})
		c.saveLocked(func(s *model.ChatRecord) {
			s.Earlier = append(s.Earlier, model.AgentSession{ID: s.SessionID, Folder: s.Folder, Agent: s.Agent})
			s.SessionID, s.Failed = next, false
			if first { // a chat without messages again
				s.Title, s.GeneratedTitle, s.HasMessages = "", "", false
			}
			s.Pins = pinsIn(s.Pins, c.items) // a message cut takes its pin
			s.RelatedWorktrees = related     // their points moved back to what's kept (issue #118)
		})
		return c.record.Mode, c.record.Picks, nil
	}()
	if err == nil {
		if _, err := agent.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: acp.SessionID(sid)}); err != nil {
			c.log().Warn("closing the session left by the rewind", "old", sid, "err", err)
		}
		if err := c.reapply(ctx, agent, next, mode, picks); err != nil {
			c.log().Warn("mode after rewinding", "err", err)
		}
	}
	c.mu.Lock() // busy until the fork is on the chat's picks: no prompt before
	c.endOpLocked()
	c.mu.Unlock()
	if err != nil {
		return model.Message{}, err
	}
	c.log().Info("chat rewound", "old", sid, "to", itemID)
	return msg, nil
}

// copyCut is where the copy is cut when the transcript is cut before
// cut[0]: at the first item the copy holds. A mark that only shows (a
// compaction's, after the copy's earlier part) isn't in it, and a cut
// there would keep what's rewound. A rewind's message is one it holds, so
// "" (no cut) never comes of one.
func copyCut(cut []model.Item) string {
	if k := slices.IndexFunc(cut, func(it model.Item) bool { return !shownOnly(it) }); k >= 0 {
		return cut[k].ID
	}
	return ""
}

// indexLocked returns the index of the item with id, or -1, looking from
// the latest (an event's item is almost always one of them).
func (c *chat) indexLocked(id string) int {
	c.itemsBackLocked() // whoever looks for an item may change it
	for i, it := range slices.Backward(c.items) {
		if it.ID == id {
			return i
		}
	}
	return -1
}

// Stop stops the chat's running turn and waits for the turn to end, up
// to stopGrace (or ctx), so the caller knows whether the agent obeyed: an
// agent that ignores the cancel still runs its turn when Stop returns.
// With takeBack, if the agent hasn't answered the last user message yet
// (lastUnanswered), that message is taken back too and returned (waiting
// for the turn's end until ctx alone). One that never got to an agent in
// the daemon's process waits in the queue by then, and is taken from there.
// An agent that can (TakeBacker) takes it out of its history in place
// first: the same session, its background work running on, the transcript
// cut before the message (takeBack). Failing that, the chat is rewound to just before it by a
// fork, or, when it can't be (the assistant's chat never is, and Codex and
// Ante refuse a message steered into a turn), it stays in the transcript
// and the agent's history, with a notice saying so. A fork can't be while
// a subagent, a background command or a workflow still runs: it ends the
// session they run in (workingLocked), and a Stop leaves them running. Nor
// when a subagent's steps came after the message: the fork would cut them,
// and the report of one that ended went to the session it closes.
// Otherwise it returns nothing.
func (s *Service) Stop(ctx context.Context, chatID string, takeBack bool) (*model.Message, error) {
	c, err := s.reopened(chatID)
	if err != nil {
		return nil, err
	}
	var id string
	var msg model.Message
	var done chan struct{}
	var running bool
	err = func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		i := lastUnanswered(c.items)
		running = !c.started.IsZero()
		prompted := c.promptRunsLocked()
		done = c.done
		c.stoppedBy = nil // the user's now, if an agent's stop still winds down
		if err := c.cancelLocked(); err != nil || !takeBack || i < 0 || !prompted {
			return err
		}
		id, msg = c.items[i].ID, messageOf(c.items[i])
		var err error
		if msg.Images, err = c.imagesWithBytes(msg.Images); err != nil {
			return fmt.Errorf("the turn stopped, but its message's images couldn't be read back to take it: %w", err)
		}
		return nil
	}()
	if err != nil {
		return nil, err
	}
	if id == "" {
		if running {
			select {
			case <-done:
			case <-ctx.Done():
			case <-time.After(s.timing.stopGrace()):
			}
		}
		return nil, nil //nolint:nilnil // nothing taken back; the stop went either way
	}
	select {
	case <-done:
	case <-ctx.Done(): // an agent that ignores the cancel: the message stays
		return nil, ctx.Err()
	}
	switch taken, gone := c.takeBack(ctx, id); {
	case gone:
		return nil, nil //nolint:nilnil // nothing taken back, as when the turn had an answer
	case taken:
		return &msg, nil
	}
	var r *rewindStart
	gone, err := func() (bool, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		i := c.indexLocked(id) // looked up again: the lock was let go
		switch {
		case i < 0:
			return true, nil // rewound or reloaded meanwhile
		case !c.rewindableLocked(i) || c.record.Assistant: // the assistant's chat has no rewind: no seam in its one chat (ADR 0168)
			c.noticeLocked(model.NoticeTakenBack, takenBackText)
		case c.backgroundLocked(0) || c.commandRunsLocked() || c.workflowLiveLocked():
			c.noticeLocked(model.NoticeTakenBack, "Your message is back in the box to edit; the agent still has it in its history, since a rewind would stop its background work.")
		case slices.ContainsFunc(c.items[i+1:], func(it model.Item) bool { return it.Parent != "" }):
			// A subagent that ended after the message: a rewind would cut
			// its steps, and the old session it closes is where its report
			// went (Claude's task notification), so the fork never sees it.
			c.noticeLocked(model.NoticeTakenBack, "Your message is back in the box to edit; the agent still has it in its history, since a rewind would cut a subagent's work that came after it.")
		case c.workingLocked("rewind") != nil: // busy with nothing in the background, such as answering a task that just ended
			c.noticeLocked(model.NoticeTakenBack, takenBackText)
		default: // begun under this lock: nothing can start in between
			b, err := c.beginRewindLocked(id)
			if err != nil {
				return false, err
			}
			b.stop = true
			r = &b
		}
		return false, nil
	}()
	switch {
	case err != nil:
		return nil, err
	case gone:
		return nil, nil //nolint:nilnil // nothing taken back, as when the turn had an answer
	case r != nil:
		if _, err := c.rewind(ctx, id, *r); err != nil { // the message goes back all the same (rewindStart.stop)
			c.log().Warn("stopped message not rewound", "err", err)
		}
	}
	return &msg, nil
}

// lastUnanswered is the index of the last user message in items, when
// the agent hasn't answered it yet with text or a tool call of its own,
// or -1. A subagent's steps after a message that began its own turn
// aren't an answer: a background one goes on working after the turn that
// started it, its steps added at the end. After a message steered into a
// running turn they are that turn's work (Ante's subagents run within
// their call), as its own steps are. What the message itself loaded
// (OfMessage) is no answer either. The app's unanswered (rewind.dart)
// keeps the same rule but for that; both sides' tests read
// testdata/unanswered.json.
// A schedule's message (Scheduled) is never taken back: it isn't the
// user's to edit, and a Stop leaves their box empty (ADR 0168); nor is
// another chat's (FromChat, ADR 0170).
func lastUnanswered(items []model.Item) int {
	i := len(items) - 1
	for i >= 0 && items[i].Kind != model.UserMessage {
		i--
	}
	if i < 0 || items[i].Scheduled != "" || items[i].FromChat != nil {
		return -1
	}
	steered := items[i].Steered
	if slices.ContainsFunc(items[i+1:], func(it model.Item) bool {
		return (it.Parent == "" || steered) && (it.Kind == model.AgentMessage || it.Kind == model.ToolCall && !it.OfMessage)
	}) {
		return -1
	}
	return i
}

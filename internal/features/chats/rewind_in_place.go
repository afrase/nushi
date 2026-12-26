package chats

import (
	"context"
	"errors"
	"fmt"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// This file is for an agent that goes back within its session. Nothing is
// forked and no session is closed: what it runs in the background goes on,
// and the way back is open too, by a rewind to the line that says it went
// back (model.NoticeRewound). The transcript follows from its history.

// Rewinder is such an Agent. Rewind goes back to just before the user's
// message that item shows, or to just after the whole step that the agent's
// message or call is of; for the line of a rewind it undoes that. The history
// is told (model.HistoryTold) before it returns.
type Rewinder interface {
	Rewind(ctx context.Context, id acp.SessionID, item string) error
}

// rewindsInPlace says the chat's agent, if it runs, is a Rewinder.
func (c *chat) rewindsInPlace() bool {
	_, ok := c.agent.(Rewinder)
	return ok
}

// rewindInPlace has the agent go back to item itemID, and returns the message
// that was there, if it was one of the user's. Only a turn that runs refuses.
func (c *chat) rewindInPlace(ctx context.Context, itemID string) (model.Message, error) {
	c.mu.Lock()
	back, sid, msg, err := c.beginBackLocked(itemID)
	c.mu.Unlock()
	if err != nil {
		return model.Message{}, err
	}
	// It is done whether or not the caller waits: its history must reach the
	// chat.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	err = back.Rewind(ctx, sid, itemID)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.endOpLocked()
	if err != nil {
		c.logLocked().Warn("chat not rewound", "to", itemID, "err", err)
		return model.Message{}, err
	}
	c.saveLocked(func(s *model.ChatRecord) { s.Failed = false }) // the turn that failed is out of it
	c.logLocked().Info("chat rewound in place", "to", itemID)
	return msg, nil
}

// beginBackLocked checks that the chat can go back to item itemID now, reads
// a message of the user's back, and holds the chat for the rewind.
func (c *chat) beginBackLocked(itemID string) (Rewinder, acp.SessionID, model.Message, error) {
	var msg model.Message
	back, ok := c.agent.(Rewinder)
	i := c.indexLocked(itemID)
	var err error
	switch {
	case !ok:
		err = errors.New("the agent isn't running")
	case c.parent != nil:
		err = errors.New("a side chat can't be rewound")
	case c.busyLocked():
		err = c.workingLocked("rewind")
	case c.ownTurn:
		err = errors.New("the agent is working on its own; stop it, then rewind")
	case i < 0:
		err = errors.New("no such message")
	case !c.items[i].Rewindable || itemID == c.unsent:
		err = errors.New("the agent can't go back to this")
	case c.items[i].Kind == model.UserMessage:
		msg = messageOf(c.items[i])
		if msg.Images, err = c.imagesWithBytes(msg.Images); err != nil { // before the cut, which may take their files
			err = fmt.Errorf("couldn't read the message's images back: %w", err)
		}
	}
	if err != nil {
		return nil, "", msg, err
	}
	c.beginOpLocked(opRewind)
	c.statusChangedLocked()
	return back, acp.SessionID(c.sid), msg, nil
}

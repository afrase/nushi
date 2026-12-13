package chats

import (
	"errors"
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// The assistant's chat (ADR 0168) is an ordinary chat whose record says
// Assistant: its folder is the assistant's home, and its agent sessions
// roll under it, so it is the one chat the assistant ever has. What would
// end it, take it out of its home or split it is refused.

// ErrAssistant refuses Archive, Move, Fork, Rewind and Delete for the
// assistant's chat. A Stop works as in any chat.
var ErrAssistant = errors.New("the assistant's chat can't be archived, moved, forked, rewound or deleted")

// notAssistant refuses chat id with ErrAssistant when it is the
// assistant's, without reopening it or reading its items back. A record
// is the assistant's from its start for good, so the answer holds after
// the lock is let go.
func (s *Service) notAssistant(id string) error {
	c, err := s.find(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.record.Assistant {
		return ErrAssistant
	}
	return nil
}

// ShowAssistant says whether the assistant is on (ADR 0168): while it is
// off (shown false, as at the service's start), every list of chats the
// daemon serves leaves the assistant's chat out: ListChats and its
// archived chats, the agents' chats_list and chat_read (otherchats), the
// usage report and Settings › Chat history. The chat itself, its record
// and its copy stay.
func (s *Service) ShowAssistant(shown bool) { s.assistantShown.Store(shown) }

// hides says a record is left out of the lists now: the assistant's while
// the assistant is off.
func (s *Service) hides(r model.ChatRecord) bool {
	return r.Assistant && !s.assistantShown.Load()
}

// Hidden is the chats every list leaves out now (the assistant's while it
// is off), for a list made elsewhere from what the chats did (the usage
// report).
func (s *Service) Hidden() ([]model.ChatRecord, error) {
	stored, err := s.sessions.Sessions()
	return slices.DeleteFunc(stored, func(r model.ChatRecord) bool { return !s.hides(r) }), err
}

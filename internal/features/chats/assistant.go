package chats

import "errors"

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

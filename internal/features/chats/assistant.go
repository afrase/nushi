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

// assistantName is the assistant's chat's name, set at its start.
const assistantName = "Assistant"

// ErrAssistant refuses Archive, Move, Fork, Rewind and Delete for the
// assistant's chat, and keeping one of its side chats as a chat of its
// own. A Stop works as in any chat.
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

// AssistantChat is the newest stored chat marked the assistant's, and
// its agent: the assistant takes up one a Turn on made but couldn't
// keep the id of, rather than start a second.
func (s *Service) AssistantChat() (chatID, agent string, ok bool) {
	stored, err := s.sessions.Sessions()
	if err != nil {
		return "", "", false
	}
	var found *model.ChatRecord
	for i, r := range stored {
		if r.Assistant && (found == nil || r.Created.After(found.Created)) {
			found = &stored[i]
		}
	}
	if found == nil {
		return "", "", false
	}
	return found.ID, found.Agent, true
}

// ErrNotAssistant refuses a hidden turn (RunHidden) in a chat that isn't
// the assistant's.
var ErrNotAssistant = errors.New("only the assistant's chat runs a hidden turn")

// onlyAssistant refuses chat id with ErrNotAssistant unless it is the
// assistant's, without reopening it; as notAssistant's, the answer holds
// after the lock is let go.
func (s *Service) onlyAssistant(id string) error {
	c, err := s.find(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.record.Assistant {
		return ErrNotAssistant
	}
	return nil
}

// ShowAssistant says whether the assistant is on (ADR 0168): while it is
// off (shown false, as at the service's start), every list of chats the
// daemon serves leaves the assistant's chat, and the side chats of it
// kept archived, out: ListChats and its
// archived chats, the agents' chats_list and chat_read (otherchats), the
// usage report and Settings › Chat history. The chat itself, its record
// and its copy stay.
func (s *Service) ShowAssistant(shown bool) { s.assistantShown.Store(shown) }

// hider says which of stored are left out of the lists now: while the
// assistant is off, its chat and the side chats of it kept archived (by
// their x), which hold its conversation. Not Assistant on those: that
// would let a roll or a hidden turn reach them.
func (s *Service) hider(stored []model.ChatRecord) func(model.ChatRecord) bool {
	if s.assistantShown.Load() {
		return func(model.ChatRecord) bool { return false }
	}
	assistant := map[string]bool{}
	for _, r := range stored {
		if r.Assistant {
			assistant[r.ID] = true
		}
	}
	return func(r model.ChatRecord) bool {
		return r.Assistant || r.SideOf != nil && assistant[r.SideOf.Chat]
	}
}

// Hidden is the chats every list leaves out now (the assistant's and its
// kept side chats while it is off), for a list made elsewhere from what
// the chats did (the usage report).
func (s *Service) Hidden() ([]model.ChatRecord, error) {
	stored, err := s.sessions.Sessions()
	hides := s.hider(stored)
	return slices.DeleteFunc(stored, func(r model.ChatRecord) bool { return !hides(r) }), err
}

// AddNotice adds a notice to a chat from outside it, after its last item:
// kind is its status (model.NoticeSchedule: a schedule the agent added,
// changed or removed during the turn that just ended), text what it says.
// It is kept in the chat's copy as its other notices are. The chat isn't
// reopened, nor woken.
func (s *Service) AddNotice(chatID, kind, text string) error {
	if kind == "" || text == "" {
		return errors.New("a notice needs its kind and its text")
	}
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.halting {
		return errors.New("the chat is being deleted")
	}
	c.noticeLocked(kind, text)
	return nil
}

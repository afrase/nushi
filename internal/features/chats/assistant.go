package chats

import (
	"errors"
	"maps"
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

// errAssistantSide refuses unarchiving a side or focus chat of the
// assistant's chat kept by its x: as a chat of its own it would be the
// fork KeepSide refuses. It is ErrAssistant to errors.Is.
var errAssistantSide error = assistantSideError{}

type assistantSideError struct{}

func (assistantSideError) Error() string {
	return "a side chat of the assistant's chat stays archived: a focus chat opens again from its To do item"
}

func (assistantSideError) Is(target error) bool { return target == ErrAssistant }

// staysArchived refuses with errAssistantSide to unarchive c when it is
// an archived side chat of the assistant's chat. A chat it came from that
// is gone leaves it an ordinary archived chat.
func (s *Service) staysArchived(c *chat) error {
	c.mu.Lock()
	of, archived := c.record.SideOf, c.record.Archived
	c.mu.Unlock()
	if !archived || of == nil {
		return nil
	}
	if errors.Is(s.notAssistant(of.Chat), ErrAssistant) {
		return errAssistantSide
	}
	return nil
}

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

// MarkAssistant marks chat id the assistant's again when its record lost
// the mark: a release from before the mark saves the whole record
// without it, so a downgrade and a change made there leave the chat an
// ordinary one for good. A record marked already changes nothing; a
// side chat is refused.
func (s *Service) MarkAssistant(id string) error {
	c, err := s.listed(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	marked := c.record.Assistant
	if !marked {
		c.saveLocked(func(r *model.ChatRecord) { r.Assistant = true })
		c.logLocked().Info("the assistant's chat was marked as its own again")
	}
	c.mu.Unlock()
	if !marked {
		s.ShowAssistant(s.assistantShown.Load()) // Hides' set, built without it, goes
	}
	return nil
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
func (s *Service) ShowAssistant(shown bool) {
	s.hideMu.Lock()
	defer s.hideMu.Unlock()
	s.assistantShown.Store(shown)
	s.hiding.Store(nil) // built again when next asked while it is off
}

// Hides says chat id's events stay off the clients now (rule 7 of ADR
// 0168): while the assistant is off, its chat's and its side chats', open
// or kept. While it is on, one atomic load: every event the clients get
// asks. The set is built at the first ask while it is off (the service
// starts off, with no ShowAssistant(false) to build it then), and a side
// chat of the assistant's that opens meanwhile joins it (hideSide). The
// assistant's own follower of the events isn't a client: it hears them.
func (s *Service) Hides(id string) bool {
	if s.assistantShown.Load() {
		return false
	}
	if set := s.hiding.Load(); set != nil {
		return (*set)[id]
	}
	return s.hidden()[id]
}

// hidden builds the set Hides reads, once: the records hider leaves out
// (the assistant's chat among them), and the side chats open now of the
// assistant's chat, which have none.
// A store that can't be read is tried again at the next ask.
func (s *Service) hidden() map[string]bool {
	s.hideMu.Lock()
	defer s.hideMu.Unlock()
	if set := s.hiding.Load(); set != nil {
		return *set
	}
	stored, err := s.sessions.Sessions()
	hides := s.hider(stored)
	set := map[string]bool{}
	for _, r := range stored {
		if hides(r) {
			set[r.ID] = true
		}
	}
	// No chat's lock is taken under hideMu: hideSide is called under one.
	for _, c := range s.openChats() {
		if c.parent != nil && set[c.parent.id] { // set before it was listed, never changed
			set[c.id] = true
		}
	}
	if err == nil {
		s.hiding.Store(&set)
	}
	return set
}

// hideSide adds a side chat of the assistant's chat, just opened or kept
// archived, to the set Hides reads, if one is built (else the build finds
// it), before its events can reach anyone. It may be called under a
// chat's lock.
func (s *Service) hideSide(id string) {
	s.hideMu.Lock()
	defer s.hideMu.Unlock()
	if p := s.hiding.Load(); p != nil {
		set := maps.Clone(*p)
		set[id] = true
		s.hiding.Store(&set)
	}
}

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

// AddRunOffer adds a missed run's offer to the assistant's chat, after its
// last item (ADR 0168, beta 2): a notice whose status is
// model.NoticeMissedRun, Scheduled the schedule's name, text what it says
// ("Morning prep did not run at 08:47. Run it now?") and one option, Run
// now, whose ID is the schedule's file. The chat's earlier offer of the
// same file goes first, so the chat holds one per schedule; older misses
// are the Schedules page's log rows. As AddNotice's, it is kept in the
// chat's copy, never sent to the agent (nor in the home's day files:
// chattext.Readable), and neither reopens nor wakes the chat or marks it
// unread.
func (s *Service) AddRunOffer(chatID, file, name, text string) error {
	if file == "" || name == "" || text == "" {
		return errors.New("a run offer needs its schedule's file, its name and its text")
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
	c.itemsBackLocked()
	var earlier []string
	for _, it := range c.items {
		if isRunOffer(it, file) {
			earlier = append(earlier, it.ID)
		}
	}
	for _, id := range earlier {
		c.unsendLocked(id)
	}
	c.addLocked(model.Item{Kind: model.Notice, Status: model.NoticeMissedRun, Text: text, Scheduled: name,
		Options: []model.Option{{ID: file, Name: "Run now"}}})
	return nil
}

// isRunOffer says it is a missed run's offer of the schedule in file.
func isRunOffer(it model.Item, file string) bool {
	return it.Kind == model.Notice && it.Status == model.NoticeMissedRun && len(it.Options) == 1 && it.Options[0].ID == file
}

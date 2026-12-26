package chats

import (
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// Pin sets the pinned chats, top first: each of chatIDs is pinned at its
// place (ChatRecord.Pin, from 1), every other chat unpinned. An archived
// chat, one not known, a side chat and a repeat are left out, without an
// error. Each chat whose place changed is saved, which tells the clients.
func (s *Service) Pin(chatIDs []string) error {
	s.pinMu.Lock() // one whole order at a time
	defer s.pinMu.Unlock()
	stored, err := s.sessions.Sessions()
	if err != nil {
		return err
	}
	place := map[string]int{}
	for _, id := range chatIDs {
		i := slices.IndexFunc(stored, func(sess model.ChatRecord) bool { return sess.ID == id })
		if _, seen := place[id]; !seen && i >= 0 && !stored[i].Archived {
			place[id] = len(place) + 1
		}
	}
	for _, sess := range stored {
		if sess.Pin == place[sess.ID] {
			continue
		}
		c, err := s.listed(sess.ID)
		if err != nil {
			continue // gone meanwhile
		}
		c.mu.Lock()
		c.saveLocked(func(s *model.ChatRecord) {
			if !s.Archived || place[s.ID] == 0 {
				s.Pin = place[s.ID]
			}
		})
		c.mu.Unlock()
	}
	return nil
}

// PinOne pins a chat under those pinned already, or unpins it, for an agent
// (chats_update): it names one chat, not the whole order a client shows.
func (s *Service) PinOne(chatID string, on bool) error {
	s.pinMu.Lock()
	defer s.pinMu.Unlock()
	stored, err := s.sessions.Sessions()
	if err != nil {
		return err
	}
	last := 0
	for _, r := range stored {
		if last = max(last, r.Pin); r.ID == chatID && (r.Pin > 0) == on {
			return nil
		}
	}
	c, err := s.listed(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.record.Archived {
		return errArchivedAlready
	}
	c.saveLocked(func(r *model.ChatRecord) {
		if r.Pin = 0; on {
			r.Pin = last + 1
		}
	})
	return nil
}

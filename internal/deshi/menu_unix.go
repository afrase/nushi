//go:build unix

package deshi

import (
	"maps"
	"slices"
	"sync"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/skillfile"
)

// menu is what a chat was told of the skills that /name loads.
type menu struct {
	telling sync.Mutex // held from a look at the files till the chat is told

	mu      sync.Mutex
	due     bool // a look is asked for
	looking bool // a goroutine does it
	heard   bool // a turn has begun, so Nushi's chat has the session and takes a list
	told    []model.Command
	has     bool // told is what the chat has
}

// tellCommands tells the chat the commands as the files are now, unless it has
// them. It is not called with show held, as the files may be slow to read.
func (s *session) tellCommands() {
	s.menu.telling.Lock()
	defer s.menu.telling.Unlock()
	list, err := s.commands()
	if err != nil {
		s.log.Warn("deshi's skills can't be read", "err", err) // and none can be used
	}
	s.show.Lock()
	defer s.show.Unlock()
	if s.closed {
		return
	}
	s.menu.mu.Lock()
	same := s.menu.has && slices.Equal(s.menu.told, list)
	s.menu.told, s.menu.has = list, s.menu.heard
	s.menu.mu.Unlock()
	if !same {
		s.tell(model.CommandsListed{Commands: list})
	}
}

// listCommands is tellCommands in the background, so that a slow disk holds up no
// event. Of calls that come while it looks, one more look follows. begins says
// that a turn does: a list told before may have been dropped, if the chat had
// another session then.
func (s *session) listCommands(begins bool) {
	s.menu.mu.Lock()
	defer s.menu.mu.Unlock()
	s.menu.due, s.menu.heard = true, s.menu.heard || begins
	if s.menu.looking {
		return
	}
	s.menu.looking = true
	go func() {
		defer func() {
			if r := recover(); r != nil {
				s.log.Error("deshi's skills can't be listed", "panic", r)
				s.menu.mu.Lock()
				s.menu.looking = false
				s.menu.mu.Unlock()
			}
		}()
		for s.menu.look() {
			s.tellCommands()
		}
	}()
}

// look says whether a look is still asked for, and takes it on.
func (m *menu) look() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.due {
		m.looking = false
		return false
	}
	m.due = false
	return true
}

// commands are the skills that /name loads in the chat's folder. One whose name
// can't be shown as it is isn't offered, but works when it is typed.
func (s *session) commands() ([]model.Command, error) {
	all, err := s.lib.Skills(s.chat.Info().Folder)
	var out []model.Command
	for _, k := range all {
		if k.ForUser() && skillfile.Clean(k.Name) == k.Name {
			out = append(out, model.Command{Name: k.Name, Description: skillfile.Clean(k.Description), Hint: skillfile.Clean(k.Hint)})
		}
	}
	return out, err
}

// SkillsChanged tells all open chats their commands anew.
func (h *Host) SkillsChanged() {
	h.mu.Lock()
	open := slices.Collect(maps.Keys(h.open))
	h.mu.Unlock()
	for _, s := range open {
		s.listCommands(false)
	}
}

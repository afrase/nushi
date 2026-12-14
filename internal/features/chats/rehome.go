package chats

import (
	"errors"
	"path/filepath"

	"github.com/afrase/nushi/internal/model"
)

// The assistant's home moved (ADR 0168's amendment of 2026-12-14): its
// chat moves with it, as a roll. Agents key sessions by folder (Claude
// keeps them under the cwd's project folder), so the old session can't
// reopen at the new place: it joins Earlier with its old folder, and the
// next prompt opens a fresh session in the home. Not chats.Move: the
// content moved with the folder, so no item is rewritten.

// ErrRehomeRunning refuses a Rehome while the chat's agent runs.
var ErrRehomeRunning = errors.New("the assistant's chat is running; its home moves at the next start")

// Rehome moves the assistant's chat to folder, its home's place now:
// the session it had joins Earlier with its folder and agent, no session
// is left, and what its agent took, ran, forked or kept open there (a
// side chat) is no longer the chat's. Refused for a chat that isn't the
// assistant's, and while its agent runs; the folder it has already,
// compared as written (a link at the old place leads to the new one, and
// the record must still name the new), changes nothing.
func (s *Service) Rehome(chatID, folder string) error {
	c, err := s.listed(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case !c.record.Assistant:
		return errors.New("only the assistant's chat moves to its home")
	case c.agent != nil || c.opening || len(c.sides) > 0 || !c.quietLocked():
		return ErrRehomeRunning
	case filepath.Clean(c.record.Folder) == filepath.Clean(folder):
		return nil
	}
	if err := c.closedLocked(); err != nil {
		return err
	}
	agent := c.kind.Name
	c.sid = ""
	c.saveLocked(func(r *model.ChatRecord) {
		if r.SessionID != "" {
			r.Earlier = append(r.Earlier, model.AgentSession{ID: r.SessionID, Folder: r.Folder, Agent: agent})
		}
		r.Folder, r.SessionID = folder, ""
		r.Took, r.Side, r.Unfinished, r.UnfinishedMore = nil, nil, nil, 0
	})
	c.logLocked().Info("assistant's chat moved to its home's new place")
	return nil
}

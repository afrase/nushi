package chats

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/afrase/nushi/internal/model"
)

// What stays of a chat an agent deleted, in the words of its answer. The app's
// dialog says the first two before a delete.
const (
	historyStays    = "its agent keeps its own history of it"
	historyArchived = "its agent archived its own history of it, and can bring it back"
	copyStays       = "Nushi couldn't remove its copy of the transcript: the user can in Settings › Chat history"
)

// DeleteBy deletes a chat for an agent (ADR 0174) by the user's own Delete,
// which leaves its worktrees and branches, unless something holds it. Its
// failure is always a model.ChatHeldError, in the words the app would show:
// the chat stays then. The chats that wait to hear of a turn it stopped are
// told that it failed, but not the one that asked.
func (s *Service) DeleteBy(ctx context.Context, chatID string, by model.ByAgent) (model.DeletedChat, error) {
	b := &byAgent{ByAgent: by}
	c, err := s.listed(chatID)
	if err != nil {
		return model.DeletedChat{}, stays(err.Error())
	}
	// Looked at first as well, so that no agent starts to be asked about its
	// history for a chat that stays.
	s.lookOutside(b, chatID)
	c.mu.Lock()
	err = c.mayGoLocked(b)
	messages := c.record.HasMessages
	c.mu.Unlock()
	if err != nil {
		return model.DeletedChat{}, err
	}
	p, err := s.deleteChat(ctx, chatID, nil, b)
	d := model.DeletedChat{Files: b.files}
	switch _, held := errors.AsType[*model.ChatHeldError](err); {
	case held:
		return model.DeletedChat{}, err
	case errors.Is(err, errCopyStays):
		c.log().Warn("a deleted chat's copy stays", "err", err)
		d.Note = copyStays
	case err != nil:
		c.log().Warn("chat not deleted", "by", by.From.ID, "err", err)
		return model.DeletedChat{}, stays("Nushi couldn't delete it: " + err.Error())
	case !p.History && messages:
		d.Note = historyStays
	case messages && c.kind.DeleteArchives: // Codex
		d.Note = historyArchived
	}
	for _, w := range p.Worktrees {
		if w.State.Gone {
			continue
		}
		if w.State.BranchGone {
			w.Worktree.Branch = ""
		}
		d.Worktrees = append(d.Worktrees, w.Worktree)
	}
	return d, nil
}

// countFiles notes how many files are in dir, a scratch folder about to go, or
// "": what can be read of them. The user (b nil) saw them named in the dialog.
func (b *byAgent) countFiles(dir string) {
	if b == nil || dir == "" {
		return
	}
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			b.files++
		}
		return nil
	})
}

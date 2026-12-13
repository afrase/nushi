package assistant

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// A home removed while the assistant is on (by hand, or a clean-up) is
// put back by the home's first check, each tick and at each turn's end,
// and before a roll: from the newest version in its history that holds
// the starter files, or, with the history gone too, as a new home. The
// chat itself is the chats', and stays whole either way.

// The notices the chat shows once the home is back. homeBack takes when
// the version put back was saved, as noticeTime writes it.
const (
	homeBack   = "The assistant's home folder was gone. Nushi put back its last saved copy, from %s."
	homeNew    = "The assistant's home folder and its history were gone. Nushi made a new home; its earlier memory and schedules are lost."
	noticeTime = "Mon 2 Jan 15:04"
)

// checkHome writes assistant.json again when it is gone, and puts the
// home back when it or one of its kept starters is (one Lstat each).
func (s *Service) checkHome(ctx context.Context) {
	if _, err := os.Lstat(s.path(stateFile)); errors.Is(err, fs.ErrNotExist) {
		slog.Warn("the assistant's state file was gone; it is written again")
		if err := s.update(func(*state) {}); err != nil {
			slog.Warn("the assistant's state wasn't written again", "err", err)
		}
	}
	if s.starterMissing() == "" {
		return
	}
	s.homeMu.Lock()
	notice, fresh, err := s.putBackLocked(ctx)
	s.homeMu.Unlock()
	if err != nil {
		slog.Warn("the assistant's home wasn't put back", "err", err)
		return
	}
	if notice == "" {
		return
	}
	slog.Warn("the assistant's home was gone and is back", "new", fresh)
	soul := s.soulHash()
	if err := s.update(func(st *state) {
		st.SoulHash = soul // the version put back is no change of the user's
		if fresh {
			st.Dreamed, st.DreamInProgress, st.DreamTurn = nil, false, nil
		}
	}); err != nil {
		slog.Warn("the assistant's state wasn't kept after its home came back", "err", err)
	}
	chat := s.current().Chat
	if fresh {
		s.work.add(func() { s.rewriteChat(chat) })
	}
	if err := s.chats.AddNotice(chat, model.NoticeAssistantHome, notice); err != nil {
		slog.Warn("the notice of the assistant's home wasn't added", "err", err)
	}
	// The running session's folder was removed under it.
	s.MarkRoll(rollHome)
}

// putBackLocked puts the home back and answers the notice to post, and
// fresh when its history was gone too and the home is new. It answers
// no notice when nothing was gone by the time the lock was taken (another
// check put it back), or when the folder is there and only a kept
// starter or two were deleted by hand (lostLocked): those are written
// again, as a roll writes a missing starter. Under the home lock.
func (s *Service) putBackLocked(ctx context.Context) (notice string, fresh bool, err error) {
	if s.starterMissing() == "" {
		return "", false, nil
	}
	if _, err := os.Lstat(s.path(storeDir)); errors.Is(err, fs.ErrNotExist) {
		return s.newHomeLocked(ctx)
	}
	h, err := s.historyLocked(ctx)
	if err != nil {
		return "", false, err
	}
	_, statErr := os.Lstat(s.homePath())
	when, ok, err := s.restoreLocked(ctx, h)
	switch {
	case err != nil:
		return "", false, err
	case !ok && statErr == nil:
		return "", false, s.writeStartersLocked("") // a starter or two deleted, or no version to go back to
	case !ok:
		return s.newHomeLocked(ctx) // a store with no commit has nothing to put back
	}
	// CLAUDE.md and .claude/ are never committed, and the empty folders
	// aren't either.
	if err := s.writeStartersLocked(""); err != nil {
		return "", false, err
	}
	if err := s.writeAgentsLocked(); err != nil {
		return "", false, err
	}
	return homeBackNotice(when, s.zone()), false, nil
}

// restoreLocked puts the home's last whole version back over it when
// the home was lost: its folder gone, or there but lost all the same
// (lostLocked). ok says it did, and when is when that version was saved;
// not ok, nothing changed: only a starter or two were deleted, or the
// store holds no commit. Under the home lock.
func (s *Service) restoreLocked(ctx context.Context, h History) (when time.Time, ok bool, err error) {
	if _, err := os.Lstat(s.homePath()); err == nil {
		if lost, err := s.lostLocked(ctx, h); err != nil || !lost {
			return time.Time{}, false, err
		}
	}
	commit, err := s.wholeCommitLocked(ctx, h)
	if err != nil || commit == "" {
		return time.Time{}, false, err
	}
	if when, err = h.When(ctx, commit); err != nil {
		return time.Time{}, false, err
	}
	if err := h.RestoreTree(ctx, commit); err != nil {
		return time.Time{}, false, err
	}
	return when, true, nil
}

// putBackKeptLocked puts back a kept chat's home deleted while the
// assistant was off, at Turn on, as the home's check does while it is
// on; with no notice, as Turn on is the user's own step, and no roll, as
// the kept session's folder is there again. Under the home lock.
func (s *Service) putBackKeptLocked(ctx context.Context) error {
	if _, err := os.Lstat(s.path(storeDir)); errors.Is(err, fs.ErrNotExist) || s.starterMissing() == "" {
		return nil // no history to take it from, or nothing gone
	}
	h, err := s.historyLocked(ctx)
	if err != nil {
		return err
	}
	_, _, err = s.restoreLocked(ctx, h)
	return err
}

// homeBackNotice is the notice of a home put back from the version saved
// at when, read in zone.
func homeBackNotice(when time.Time, zone *time.Location) string {
	return fmt.Sprintf(homeBack, when.In(zone).Format(noticeTime))
}

// wholeCommitLocked is the newest commit that holds every kept starter,
// not HEAD alone: one a beta 1 home committed after a removal holds
// none. With none such, HEAD; "" for a store with no commit. Under the
// home lock.
func (s *Service) wholeCommitLocked(ctx context.Context, h History) (string, error) {
	commits, err := h.Log(ctx, "", 0)
	if err != nil || len(commits) == 0 {
		return "", err
	}
	for _, commit := range commits {
		if whole, err := holdsStarters(ctx, h, commit); err != nil || whole {
			return commit, err
		}
	}
	return commits[0], nil
}

// lostLocked says a home folder that is there was lost all the same:
// more than half its tracked files are gone (it was made again by a
// stray write), or the last commit holds no kept starter (a beta 1 home
// committed after it was made again). Otherwise only a starter or two
// were deleted by hand. Under the home lock.
func (s *Service) lostLocked(ctx context.Context, h History) (bool, error) {
	deleted, tracked, err := h.Deleted(ctx)
	if err != nil || deleted*2 > tracked {
		return err == nil, err
	}
	head, _, err := h.Head(ctx)
	if err != nil || head == "" {
		return false, err
	}
	whole, err := holdsStarters(ctx, h, head)
	return !whole, err
}

// holdsStarters says commit holds every kept starter.
func holdsStarters(ctx context.Context, h History, commit string) (bool, error) {
	for _, name := range keptStarters {
		if _, ok, err := h.Show(ctx, commit, name); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// newHomeLocked makes a new home with its history: the starters (files
// still there are kept), dreams.json gone (its commits were the old
// store's), a new store and its "Start". Under the home lock.
func (s *Service) newHomeLocked(ctx context.Context) (notice string, fresh bool, err error) {
	s.history = nil
	if err := os.Remove(s.path(dreamsFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}
	if err := s.writeStartersLocked(""); err != nil {
		return "", false, err
	}
	if err := s.writeAgentsLocked(); err != nil {
		return "", false, err
	}
	if err := s.commitLocked(ctx, "Start"); err != nil {
		return "", false, err
	}
	return homeNew, true, nil
}

// rewriteChat writes chat/ again from the chat's whole transcript copy,
// for a new home: what the folder holds is taken out first, as a turn's
// end may have written to it since the home was made, and Written starts
// over. On the worker, so no other write to chat/ runs meanwhile.
func (s *Service) rewriteChat(chat string) {
	s.homeMu.Lock()
	root, err := os.OpenRoot(s.homePath())
	if err == nil {
		if err = root.RemoveAll(chatDir); err == nil {
			err = root.MkdirAll(chatDir, 0o700)
		}
		root.Close() //nolint:errcheck // the remove's error is kept
	}
	s.homeMu.Unlock()
	if err != nil {
		slog.Warn("the new home's chat/ wasn't cleared", "err", err)
		return
	}
	if err := s.update(func(st *state) { st.Written = fromStart }); err != nil {
		slog.Warn("the new home's chat/ isn't written again", "err", err)
		return
	}
	s.catchUp(chat, "", "", s.now())
}

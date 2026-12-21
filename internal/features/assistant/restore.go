package assistant

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// Restore (spec 7.6, 7.8; lean calls 2 and 13 of the beta 2 plan):
// schedules/dream.md as it last read, and a dream run's edits of chat/
// put back, keeping what Nushi appended to the day files since.

// The refusals, in words the app shows.
var (
	errReadsFine   = errors.New("Nothing to restore. This file reads fine.")                   //nolint:revive // shown as it is
	errChatAsItWas = errors.New("Nothing to restore. The consolidation left chat/ as it was.") //nolint:revive // shown as it is
	errChatBack    = errors.New("Nothing to restore. chat/ was restored already.")             //nolint:revive // shown as it is
)

// Restore brings back what: dream.md as its newest version that reads
// (run unused), or chat/ as it was before run.
func (s *Service) Restore(ctx context.Context, what model.RestoreWhat, run string) error {
	switch what {
	case model.RestoreDream:
		return s.restoreDream(ctx)
	case model.RestoreChat:
		return s.restoreChat(ctx, run)
	}
	return fmt.Errorf("can't restore %q", what)
}

// restoreDream writes schedules/dream.md as the newest version in the
// home's history that reads, or the default one, and commits "Restore
// schedules/dream.md"; refused while the file reads.
func (s *Service) restoreDream(ctx context.Context) error {
	name := path.Join(schedules, dreamFile)
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	if data, err := s.readHome(name); err == nil && data != nil {
		if _, err := schedulefile.Parse(data); err == nil {
			return errReadsFine
		}
	}
	h, err := s.historyLocked(ctx)
	if err != nil {
		return err
	}
	commits, err := h.Log(ctx, name, 0)
	if err != nil {
		return fmt.Errorf("reading schedules/dream.md's history: %w", err)
	}
	text := []byte(defaultDream)
	for _, c := range commits {
		old, ok, err := h.Show(ctx, c, name)
		if err != nil {
			return fmt.Errorf("reading schedules/dream.md's history: %w", err)
		}
		if _, perr := schedulefile.Parse(old); ok && perr == nil {
			text = old
			break
		}
	}
	if err := s.writeHomeLocked(name, text); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err := s.commitLocked(ctx, "Restore "+name); err != nil {
		return err
	}
	slog.Info("dream file restored")
	return nil
}

// restoreChat puts back each chat/ file run edited in place, once the
// chat runs no turn (Undo's wait): the run's change to it is merged back
// out of the file as it is now, so Nushi's appends, during the run and
// since, stay. A file that won't merge cleanly is left as it is and its
// text from before the run, with Nushi's appends during the run, goes to
// the run's folder in restored/ (restoredFor); the error names it.
// Commits "Restore chat/".
func (s *Service) restoreChat(ctx context.Context, run string) error {
	if s.undo.dreaming.Load() || s.current().DreamInProgress {
		return errDreamRuns
	}
	if err := s.waitQuiet(ctx); err != nil {
		return err
	}
	s.undo.mu.Lock()
	defer s.undo.mu.Unlock()
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	h, err := s.historyLocked(ctx)
	if err != nil {
		return err
	}
	recs, err := runRecords(s.path(dreamsFile), run)
	if err != nil {
		return err
	}
	if chatRestored(recs) {
		return errChatBack
	}
	before, commit := recs[0].Before, recs[len(recs)-1].Commit
	changes, err := h.Changes(ctx, before, commit, 0)
	if err != nil {
		return fmt.Errorf("reading the consolidation's change: %w", err)
	}
	dir, edited := s.restoredFor(recs), false
	var aside []string
	for _, c := range changes {
		if !inChat(c.Path) {
			continue
		}
		f, err := s.planChatLocked(ctx, h, before, commit, c.Path)
		if err != nil {
			return err
		}
		if f == nil {
			continue // only appended to
		}
		edited = true
		if !f.clash && s.unchangedLocked(f) {
			if err := s.writeHomeLocked(f.path, f.want); err != nil {
				return fmt.Errorf("restoring %s: %w", f.path, err)
			}
			continue
		}
		to := path.Join(dir, f.path)
		if err := s.writeHomeLocked(to, f.theirs); err != nil {
			return fmt.Errorf("keeping %s aside: %w", f.path, err)
		}
		aside = append(aside, fmt.Sprintf("%s changed since the consolidation, so it was left as it is. Its text from before the consolidation is in %s.", f.path, to))
	}
	if !edited {
		return errChatAsItWas
	}
	if err := s.commitLocked(ctx, "Restore chat/"); err != nil {
		return err
	}
	slog.Info("chat/ restored", "run", run, "keptAside", len(aside))
	if len(aside) > 0 {
		return errors.New(strings.Join(aside, " "))
	}
	// Restored whole: the run no longer says it changed chat/, so its
	// Restore isn't offered again (a second one would find the files
	// changed since the dream and keep a stale copy aside).
	if _, err := s.markRunLocked(run, func(rec *dreamRecord) { rec.ChatRestored = s.now() }); err != nil {
		return err
	}
	return nil
}

// chatRestored says Restore put back the edits of chat/ of the run of
// recs.
func chatRestored(recs []dreamRecord) bool {
	return slices.ContainsFunc(recs, func(rec dreamRecord) bool { return !rec.ChatRestored.IsZero() })
}

// planChatLocked works out the chat/ file name's Restore, nil when run
// only appended to it (Nushi's appends while it ran). theirs is the file
// before the run with those appends, merged into the file as it is now
// over the run's version; a clash when the merge isn't clean, or when
// the run's change and Nushi's appends can't be told apart. Under the
// home lock.
func (s *Service) planChatLocked(ctx context.Context, h History, before, commit, name string) (*fileUndo, error) {
	was, hadWas, err := h.Show(ctx, before, name)
	if err != nil || !hadWas {
		return nil, err // a day file the run's time made: Nushi's
	}
	at, hasAt, err := h.Show(ctx, commit, name)
	if err != nil {
		return nil, err
	}
	if hasAt && bytes.HasPrefix(at, was) {
		return nil, nil //nolint:nilnil // only appended to: nothing to restore
	}
	ours, rerr := s.readHome(name)
	f := &fileUndo{path: name, ours: ours, hasOurs: ours != nil, hasTheirs: true}
	switch {
	case rerr != nil:
		f.theirs, f.clash = was, true
	case !hasAt:
		// The run removed it: what is there now Nushi wrote after.
		f.theirs = was
		f.want = append(bytes.Clone(was), ours...)
	default:
		appended, err := appendedDuring(ctx, h, was, at)
		if err != nil {
			return nil, err
		}
		f.theirs = append(bytes.Clone(was), appended...)
		if lost := headingsLost(at, f.theirs); lost || !f.hasOurs {
			f.clash = true
			break
		}
		merged, clean, err := h.MergeFile(ctx, ours, at, f.theirs)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		f.want, f.clash = merged, err != nil || !clean
	}
	return f, nil
}

// appendedDuring is what the change from was to at inserts after was's
// end when the change's last hunk is such an insertion: Nushi's appends
// while the dream ran. Empty otherwise. git's own diff says where the
// hunks fall: a marker line after was's end, merged into at over was,
// conflicts exactly when at inserts lines there too, and the conflict's
// side of at holds them.
func appendedDuring(ctx context.Context, h History, was, at []byte) ([]byte, error) {
	if len(was) > 0 && was[len(was)-1] != '\n' {
		return nil, nil // a last line with no end: an append would change it
	}
	marker := "nushi-end-" + rand.Text() + "\n"
	merged, clean, err := h.MergeFile(ctx, at, was, append(bytes.Clone(was), marker...))
	if err != nil || clean {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, nil
	}
	const head = "<<<<<<< current\n"
	tail := "=======\n" + marker + ">>>>>>> other\n"
	body, ok := bytes.CutSuffix(merged, []byte(tail))
	kept, added, found := bytes.CutLast(body, []byte(head))
	if !ok || !found || !bytes.HasSuffix(at, added) || !bytes.Equal(kept, at[:len(at)-len(added)]) {
		return nil, nil
	}
	return added, nil
}

// heading is a day file's turn heading ("## 09:05 Assistant"), which
// only Nushi writes.
var heading = regexp.MustCompile(`^## \d\d:\d\d `)

// headingsLost says that putting theirs in place of at would drop a
// turn heading at holds: the run's change reached into a turn Nushi
// appended, so the two can't be told apart by the diff, and a merge
// would take the turn out with the run's edit.
func headingsLost(at, theirs []byte) bool {
	kept := map[string]int{}
	for line := range bytes.Lines(theirs) {
		if heading.Match(line) {
			kept[string(line)]++
		}
	}
	for line := range bytes.Lines(at) {
		if !heading.Match(line) {
			continue
		}
		if kept[string(line)] == 0 {
			return true
		}
		kept[string(line)]--
	}
	return false
}

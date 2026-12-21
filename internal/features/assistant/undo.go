package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"sync"
	"sync/atomic"
	"time"

	"github.com/afrase/nushi/internal/atomicfile"
	"github.com/afrase/nushi/internal/model"
)

// Undo last dream (spec 2.10, 7.7; lean calls 1, 2 and 13 of the beta 2
// plan): the newest dream run still in place steps back, one run a
// press, by a line merge of each file it changed outside chat/, once the
// chat runs no turn. chat/ is left as it is: the run's commits hold
// Nushi's own appends made while it ran, which a merge back would drop;
// Restore (restore.go) is its way back.

// The refusals, in words the app shows.
var (
	errNotNewest = errors.New("Only the newest consolidation still in place can be undone.")         //nolint:revive // shown as it is
	errDreamRuns = errors.New("The consolidation is running.")                                       //nolint:revive // shown as it is
	errUndoRace  = errors.New("Memory changed while the consolidation was being undone. Try again.") //nolint:revive // shown as it is
)

// undoing holds a dream run and an Undo or a chat/ Restore apart: a
// dream run holds mu for the whole run, an Undo and a Restore for their
// writes, after the wait for a quiet chat. dreaming says a run holds it,
// so a press then is refused at once instead of waiting the run out.
// shared says a writer the run can't hold off may have written the home
// while it ran (sharedRun). waits, nil but in tests, is called as a
// press starts waiting for a turn to end.
type undoing struct {
	mu       sync.Mutex
	dreaming atomic.Bool
	shared   atomic.Bool
	waits    func()
}

// Undo steps back run, which must be the run Dreams names Next, and
// answers it as it stands after. It waits for a running turn to end
// (ctx bounds the wait), then, under the home lock, puts back each file
// the run changed outside chat/ as it was before the run, keeping what
// changed since where a line merge allows. Every file clean: written,
// committed "Undo dream", the run's offsets moved back so the next dream
// takes its days again, its records marked undone, and a roll marked;
// the answer's Kept names each file the run added that stays, as it
// changed since.
// A clash changes nothing in place and keeps the files from before the
// run aside (keepAsideLocked). A shared run (a record's Shared) is a
// clash on every file it changed: its commits may hold a chat's writes
// beside the dream's, which no merge tells apart.
func (s *Service) Undo(ctx context.Context, run string) (model.Dream, error) {
	if err := s.undoable(ctx, run); err != nil {
		return model.Dream{}, err
	}
	if err := s.waitQuiet(ctx); err != nil {
		return model.Dream{}, err
	}
	s.undo.mu.Lock()
	defer s.undo.mu.Unlock()
	// A dream may have run, or another press undone this run, meanwhile.
	if err := s.undoable(ctx, run); err != nil {
		return model.Dream{}, err
	}
	d, err := s.undoRun(ctx, run)
	if errors.Is(err, errUndoShared) {
		s.publish(model.Event{SchedulesChanged: true}) // marked NoUndo (refusedLocked)
	}
	if err != nil {
		return model.Dream{}, err
	}
	s.publish(model.Event{SchedulesChanged: true})
	return d, nil
}

// undoable says why run can't be undone now: a dream runs, it isn't
// the newest run still in place, or its Undo was refused for good
// (NoUndo). Dreams takes the home lock: never called under it.
func (s *Service) undoable(ctx context.Context, run string) error {
	if s.undo.dreaming.Load() || s.current().DreamInProgress {
		return errDreamRuns
	}
	d, err := s.Dreams(ctx)
	if err != nil {
		return err
	}
	if d.Next == "" || d.Next != run {
		return errNotNewest
	}
	return noUndo(d, run)
}

// waitQuiet waits until the chat and its focus chat run no turn, as
// their events show it.
func (s *Service) waitQuiet(ctx context.Context) error {
	told := false
	for {
		w := s.watch.Load()
		if !w.busy && !w.focusBusy {
			return nil
		}
		if !told && s.undo.waits != nil {
			s.undo.waits()
		}
		told = true
		idle := w.idle
		if !w.busy {
			idle = w.focusIdle
		}
		select {
		case <-idle:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// fileUndo is one file of an Undo: as the run left it (base), as it was
// before the run (theirs), as it is now (ours, read once to plan and
// again right before the write), and what goes in its place.
type fileUndo struct {
	path                string
	ours, theirs        []byte
	hasOurs, hasTheirs  bool
	want                []byte
	remove, same, clash bool
	written             bool
	// kept says the run added the file and it changed since: it stays.
	kept bool
}

// undoRun undoes run under the home lock.
func (s *Service) undoRun(ctx context.Context, run string) (model.Dream, error) {
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	h, err := s.historyLocked(ctx)
	if err != nil {
		return model.Dream{}, err
	}
	recs, err := runRecords(s.path(dreamsFile), run)
	if err != nil {
		return model.Dream{}, err
	}
	before, commit := recs[0].Before, recs[len(recs)-1].Commit
	changes, err := h.Changes(ctx, before, commit, 0)
	if err != nil {
		return model.Dream{}, fmt.Errorf("reading the consolidation's change: %w", err)
	}
	var files []*fileUndo
	for _, c := range changes {
		if inChat(c.Path) {
			continue
		}
		f, err := s.planUndoLocked(ctx, h, before, commit, c.Path)
		if err != nil {
			return model.Dream{}, err
		}
		files = append(files, f)
	}
	clash, err := sharedClash(recs, files)
	if err != nil {
		return model.Dream{}, s.refusedLocked(run, err)
	}
	if !clash {
		if clash, err = s.writeUndoLocked(files); err != nil {
			return model.Dream{}, err
		}
	}
	if clash {
		return s.keepAsideLocked(ctx, h, run, recs, files)
	}
	hash, _, err := h.Commit(ctx, "Undo dream")
	if err != nil {
		return model.Dream{}, fmt.Errorf("committing the undo: %w", err)
	}
	// The offsets first: a run marked undone whose offsets stayed would
	// never be dreamed again, while one moved back and not marked is
	// undone again, changing nothing, at the next press.
	if err := s.update(func(st *state) { offsetsBack(st, recs) }); err != nil {
		return model.Dream{}, err
	}
	undone := s.now()
	recs, err = s.markRunLocked(run, func(rec *dreamRecord) { rec.Undone, rec.UndoCommit = undone, hash })
	if err != nil {
		return model.Dream{}, err
	}
	s.MarkRoll(rollUndo)
	slog.Info("dream undone", "run", run, "commit", hash)
	d, err := s.dreamOfLocked(ctx, recs)
	if err != nil {
		return model.Dream{}, err
	}
	for _, f := range files {
		if f.kept {
			d.Kept = append(d.Kept, f.path)
		}
	}
	return d, nil
}

// planUndoLocked works out name's Undo: with ours as the run left it,
// theirs goes in place (a file the run added is removed); with ours as
// theirs already, nothing; a file the run added and that changed since
// stays as it is, as there is no earlier version to put back or keep
// aside; else the line merge of the run's change back onto ours, a clash
// when it isn't clean, when ours has no file, or when ours can't be read
// (a link, a folder, a binary file). Under the home lock.
func (s *Service) planUndoLocked(ctx context.Context, h History, before, commit, name string) (*fileUndo, error) {
	f := &fileUndo{path: name}
	base, hasBase, err := h.Show(ctx, commit, name)
	if err != nil {
		return nil, err
	}
	if f.theirs, f.hasTheirs, err = h.Show(ctx, before, name); err != nil {
		return nil, err
	}
	ours, err := s.readHome(name)
	f.ours, f.hasOurs = ours, ours != nil
	switch {
	case err == nil && f.hasOurs == f.hasTheirs && bytes.Equal(f.ours, f.theirs):
		f.same = true
	case err == nil && f.hasOurs == hasBase && bytes.Equal(f.ours, base):
		f.want, f.remove = f.theirs, !f.hasTheirs
	case !f.hasTheirs:
		f.same, f.kept = true, true
		slog.Info("a file a dream added stays: it changed since", "file", name)
	case err != nil:
		f.clash = true
	case f.hasOurs && hasBase && f.hasTheirs:
		merged, clean, err := h.MergeFile(ctx, f.ours, base, f.theirs)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		f.want, f.clash = merged, err != nil || !clean
	default:
		f.clash = true
	}
	return f, nil
}

// writeUndoLocked puts each planned file in place, reading it again
// right before: one changed since the plan makes the Undo a clash, and
// the files written so far are put back as they were. Under the home
// lock.
func (s *Service) writeUndoLocked(files []*fileUndo) (clash bool, err error) {
	for _, f := range files {
		if f.same {
			continue
		}
		if !s.unchangedLocked(f) {
			s.undoWritesLocked(files)
			return true, nil
		}
		if err := s.placeLocked(f.path, f.want, f.remove); err != nil {
			s.undoWritesLocked(files)
			return false, fmt.Errorf("undoing %s: %w", f.path, err)
		}
		f.written = true
	}
	return false, nil
}

// unchangedLocked says f's file is as its plan read it: one that can't
// be read now isn't. Under the home lock.
func (s *Service) unchangedLocked(f *fileUndo) bool {
	now, err := s.readHome(f.path)
	return err == nil && (now != nil) == f.hasOurs && bytes.Equal(now, f.ours)
}

// undoWritesLocked puts the files an Undo wrote back as it found them.
// Under the home lock.
func (s *Service) undoWritesLocked(files []*fileUndo) {
	for _, f := range files {
		if !f.written {
			continue
		}
		if err := s.placeLocked(f.path, f.ours, !f.hasOurs); err != nil {
			slog.Warn("a file an undo wrote wasn't put back", "file", f.path, "err", err)
		}
	}
}

// placeLocked writes the home's file name whole, atomically, or removes
// it. Under the home lock.
func (s *Service) placeLocked(name string, data []byte, remove bool) error {
	if !remove {
		return s.writeHomeLocked(name, data)
	}
	root, err := s.openHome()
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // the remove's error is returned
	if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// offsetsBack moves each day file a run took back to where its first
// turn that took it started.
func offsetsBack(st *state, recs []dreamRecord) {
	seen := map[string]bool{}
	for _, rec := range recs {
		for name, off := range rec.Offsets {
			if seen[name] {
				continue
			}
			seen[name] = true
			if off[0] == 0 {
				delete(st.Dreamed, name)
				continue
			}
			if st.Dreamed == nil {
				st.Dreamed = map[string]int64{}
			}
			st.Dreamed[name] = off[0]
		}
	}
}

// errNoDream is a run dreams.json doesn't hold.
var errNoDream = errors.New("There is no such consolidation.") //nolint:revive // shown as it is

// runRecords are run's records in dreams.json at file, oldest first.
func runRecords(file, run string) ([]dreamRecord, error) {
	recs, err := readDreams(file)
	if err != nil {
		return nil, err
	}
	var mine []dreamRecord
	for _, rec := range recs {
		if runOf(rec) == run {
			mine = append(mine, rec)
		}
	}
	if len(mine) == 0 {
		return nil, errNoDream
	}
	return mine, nil
}

// markRunLocked changes each of run's records in dreams.json with fn
// and writes the file, answering them. Under the home lock, which
// orders its writers.
func (s *Service) markRunLocked(run string, fn func(*dreamRecord)) ([]dreamRecord, error) {
	file := s.path(dreamsFile)
	recs, err := readDreams(file)
	if err != nil {
		return nil, err
	}
	var mine []dreamRecord
	for i := range recs {
		if runOf(recs[i]) == run {
			fn(&recs[i])
			mine = append(mine, recs[i])
		}
	}
	if len(mine) == 0 {
		return nil, errNoDream
	}
	data, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := atomicfile.Replace(file, append(data, '\n'), 0o600); err != nil {
		return nil, fmt.Errorf("writing the consolidations: %w", err)
	}
	return mine, nil
}

// restoredDir is the home's folder for the files from before a dream
// run that an Undo or a Restore couldn't put in place.
const restoredDir = "restored"

// restoredFor is the folder of the files kept aside of the run of
// recs, "restored/<the run's date>-<its id's last 8 characters>": its
// start's date in the service's zone, then the id's random end, so two
// runs of one date never keep their files in one folder.
func (s *Service) restoredFor(recs []dreamRecord) string {
	dir := restoredDir + "/" + recs[0].Started.In(s.zone()).Format(time.DateOnly)
	if id := runOf(recs[0]); id != "" {
		dir += "-" + id[max(0, len(id)-8):]
	}
	return dir
}

// keepAsideLocked is an Undo that clashed: nothing in place changes;
// each file as it was before the run goes to the run's folder in
// restored/ (restoredFor), over an earlier attempt's, committed "Undo
// dream, kept aside", and the run's records name the folder. Its offsets and the roll stay as they are.
// With no such file (only a file the run added changed between the plan
// and the write) nothing is kept and no folder named: errUndoRace, and
// the next press plans again. Under the home lock.
func (s *Service) keepAsideLocked(ctx context.Context, h History, run string, recs []dreamRecord, files []*fileUndo) (model.Dream, error) {
	dir := s.restoredFor(recs)
	kept := 0
	for _, f := range files {
		if !f.hasTheirs {
			continue // the run made it: nothing was there before
		}
		if err := s.writeHomeLocked(path.Join(dir, f.path), f.theirs); err != nil {
			return model.Dream{}, fmt.Errorf("keeping %s aside: %w", f.path, err)
		}
		kept++
	}
	if kept == 0 {
		return model.Dream{}, errUndoRace
	}
	if _, _, err := h.Commit(ctx, "Undo dream, kept aside"); err != nil {
		return model.Dream{}, fmt.Errorf("committing the files kept aside: %w", err)
	}
	recs, err := s.markRunLocked(run, func(rec *dreamRecord) { rec.Restored = dir })
	if err != nil {
		return model.Dream{}, err
	}
	slog.Info("dream undo clashed; its files were kept aside", "run", run, "folder", dir)
	return s.dreamOfLocked(ctx, recs)
}

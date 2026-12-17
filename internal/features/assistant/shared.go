package assistant

import (
	"errors"
	"log/slog"
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// A shared run (Undo last dream): the
// dream's change is the diff between its "Before dream" commit and its
// last one, so whatever else wrote the home in between is in it too.
// Nushi's own writes are refused while it runs (dreamRuns); what can't
// be held off marks the run shared instead, and Undo keeps a shared
// run's files aside rather than putting them back over those writes.
// Marked so: a turn of the assistant's chat or its side chat (a focus
// chat too) that runs while the run does, as the agent there may write
// the home; an Offers value from the settings file, written then; and a
// turn cut short by the daemon's end, as anything may have written the
// home before the next start. Only a prompt's turn counts (promptTurn):
// a chat busy reopening, as the dream's own hidden turn wakes an asleep
// one, runs no agent turn that could write.

// promptTurn says the chat whose status is st runs a prompt's turn:
// busy, with the turn's start. Busy with none is a step on the chat's
// session (a reopen, a roll), in which its agent writes nothing.
func promptTurn(st *model.Status) bool { return st.Busy && !st.Started.IsZero() }

// sharedIfBusy marks the run shared when the chat or its side chat
// runs a turn as the run begins: it started before dreaming was set,
// so the turn's start didn't mark it.
func (s *Service) sharedIfBusy() {
	if w := s.watch.Load(); w.turn || w.sideTurn {
		s.undo.shared.Store(true)
	}
}

// sharedIfStarted marks the run shared when a turn of the chat or its
// side chat started between old and w. Called by see once w is stored:
// a run that sets dreaming after that store finds the turn through
// sharedIfBusy, and one that set it before is seen here.
func (s *Service) sharedIfStarted(old, w *watch) {
	started := w.turn && !old.turn || w.sideTurn && !old.sideTurn
	if started && s.undo.dreaming.Load() {
		s.undo.shared.Store(true)
	}
}

// followSide keeps whether the chat's side chat runs a prompt's turn,
// as its events show it.
func (s *Service) followSide(e model.Event) {
	if e.Status == nil || e.ChatID != s.watch.Load().sideID {
		return
	}
	turn := promptTurn(e.Status)
	s.see(func(w *watch) {
		if w.sideID == e.ChatID {
			w.sideTurn = turn
		}
	})
}

// errUndoShared is a shared run that only added files: none can go, as
// a chat may have written in them, and none has an earlier version to
// keep aside.
var errUndoShared = errors.New("A chat took a turn while this dream ran, so Undo can't tell the dream's changes apart. The files it added stay.") //nolint:revive // shown as it is

// sharedClash says files, a run's planned Undo, clash: one of them does,
// or the run is shared (one of recs is) and one of them changed since
// before it, each such file then made a clash. A shared run whose
// changed files it added, every one, is errUndoShared.
func sharedClash(recs []dreamRecord, files []*fileUndo) (bool, error) {
	shared := slices.ContainsFunc(recs, func(rec dreamRecord) bool { return rec.Shared })
	clash, keepable := false, false
	for _, f := range files {
		if shared && !f.same {
			f.clash = true
		}
		clash = clash || f.clash
		keepable = keepable || f.clash && f.hasTheirs
	}
	if shared && clash && !keepable {
		return false, errUndoShared
	}
	return clash, nil
}

// refusedLocked is err, sharedClash's, as Undo answers it: a run refused
// as errUndoShared is marked NoUndo first, so Dreams says so and Undo
// isn't offered for it again. Under the home lock.
func (s *Service) refusedLocked(run string, err error) error {
	if !errors.Is(err, errUndoShared) {
		return err
	}
	if _, merr := s.markRunLocked(run, func(rec *dreamRecord) { rec.NoUndo = true }); merr != nil {
		slog.Warn("a dream whose Undo was refused wasn't marked", "run", run, "err", merr)
	}
	return err
}

// noUndo is errUndoShared when run, in d, is marked NoUndo, else nil.
func noUndo(d model.Dreams, run string) error {
	i := slices.IndexFunc(d.List, func(x model.Dream) bool { return x.Run == run })
	if i >= 0 && d.List[i].NoUndo {
		return errUndoShared
	}
	return nil
}

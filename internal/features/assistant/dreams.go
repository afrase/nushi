package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/afrase/nushi/internal/atomicfile"
)

// dreamsFile is dreams.json in <data>/assistant: every dream turn that
// ended, or was cut short after it changed something, newest last,
// which Undo steps back through (beta 2). Written only by this package,
// under the home lock.
const dreamsFile = "dreams.json"

// dreamRecord is one dream in dreams.json.
type dreamRecord struct {
	// Commit is the "Dream YYYY-MM-DD" commit, and Before the "Before
	// dream" one ahead of it: the dream's change is the diff between.
	Commit string `json:"commit"`
	Before string `json:"before"`
	// Started and Ended are when the dream's turn began and ended.
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended"`
	// Offsets are, by day file, the bytes the dream took: from, to.
	Offsets map[string][2]int64 `json:"offsets"`
	// Report is the dream's last reply, or interruptedReport.
	Report string `json:"report"`
	// Interrupted says the turn was cut short, by an error, a stop or
	// the daemon's end: Commit is its "Dream, interrupted" commit and
	// Offsets are none, as its days are dreamed again.
	Interrupted bool `json:"interrupted,omitempty"`
	// Run is the dream run the turn was part of, shared by its turns'
	// records (a run takes 3 day files a turn); "" in a record from
	// before runs were kept, which is a run of its own.
	Run string `json:"run,omitempty"`
	// Days are the day files the turn took, by date ("2026-12-13").
	Days []string `json:"days,omitempty"`
	// Added and Removed count the turn's changed lines over every tracked
	// file but chat/, TrackedBefore those files' lines before it; Counted
	// says they were counted (a record from before has none).
	Added         int  `json:"added,omitempty"`
	Removed       int  `json:"removed,omitempty"`
	TrackedBefore int  `json:"trackedBefore,omitempty"`
	Counted       bool `json:"counted,omitempty"`
	// ChatChanged says the turn changed a chat/ file beyond Nushi's own
	// appends.
	ChatChanged bool `json:"chatChanged,omitempty"`
	// Shared says another writer may have written the home between the
	// run's "Before dream" commit and this turn's (sharedRun): Undo then
	// keeps the run's files aside rather than putting them back.
	Shared bool `json:"shared,omitempty"`
	// NoUndo says Undo was refused for the run as a shared one that only
	// added files (errUndoShared): it isn't offered again.
	NoUndo bool `json:"noUndo,omitempty"`
	// RulesHash is dream.md's rules' hash as the turn ran them, to tell
	// the first run after they changed.
	RulesHash string `json:"rulesHash,omitempty"`
	// Undone is when Undo stepped the run back, and UndoCommit its "Undo
	// dream" commit; zero and "" while it is in place.
	Undone     time.Time `json:"undone,omitzero"`
	UndoCommit string    `json:"undoCommit,omitempty"`
	// Restored is the folder an Undo that clashed put the files from
	// before the run in ("restored/2026-12-14-3f9a0c1e").
	Restored string `json:"restored,omitempty"`
	// ChatRestored is when Restore put back the run's edits of chat/,
	// zero while they are in place.
	ChatRestored time.Time `json:"chatRestored,omitzero"`
}

// readDreams reads dreams.json; a missing file is none. One that
// doesn't parse is set aside, so the next dream starts a new one.
func readDreams(file string) ([]dreamRecord, error) {
	data, err := os.ReadFile(file) //nolint:gosec // the assistant's own file, beside its home
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the consolidations: %w", err)
	}
	var dreams []dreamRecord
	if err := json.Unmarshal(data, &dreams); err != nil {
		if _, err := atomicfile.SetAside(file, err); err != nil {
			return nil, err
		}
		slog.Warn("the assistant's dreams.json didn't read; it was set aside")
		return nil, nil
	}
	return dreams, nil
}

// addDreamLocked appends rec to dreams.json. Under the home lock, which
// orders its writers.
func (s *Service) addDreamLocked(rec dreamRecord) error {
	file := s.path(dreamsFile)
	dreams, err := readDreams(file)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(append(dreams, rec), "", "  ")
	if err != nil {
		return err
	}
	if err := atomicfile.Replace(file, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("writing the consolidations: %w", err)
	}
	return nil
}

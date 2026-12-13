package schedule

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/afrase/nushi/internal/atomicfile"
)

// slotsFile is slots.json (ADR 0168): the last tick, and each schedule's
// slot times by file name. Only the scheduler writes it (ADR 0027).
type slotsFile struct {
	LastTick  time.Time       `json:"lastTick,omitzero"`
	Schedules map[string]slot `json:"schedules"`
}

// slot is what the scheduler keeps of one schedule.
type slot struct {
	// Added is when the scheduler first saw the file.
	Added time.Time `json:"added,omitzero"`
	// Handled is the last slot dealt with: fired, missed or skipped.
	Handled time.Time `json:"handled,omitzero"`
	// NotBefore is the last change to the file's when or on, or the
	// assistant's Turn on: no slot before it runs.
	NotBefore time.Time `json:"notBefore,omitzero"`
	// Sum is the file's hash as last read, so an edit made while the
	// daemon was down is seen as one at its start.
	Sum string `json:"sum,omitempty"`
	// Key is the file's when and on as last read (keyOf): only a change
	// to it moves NotBefore.
	Key string `json:"key,omitempty"`
}

// saved is what persist last wrote, so a file is written only when it
// changed.
type saved struct{ slots, runs []byte }

const slotsName = "slots.json"

// load reads slots.json once. A file that doesn't parse is set aside and
// the scheduler starts afresh: each schedule is new at the next read, so
// no slot before it runs.
func (s *Service) load() error {
	s.mu.Lock()
	loaded := s.loaded
	s.mu.Unlock()
	if loaded {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("schedule state folder: %w", err)
	}
	now := s.now()
	var st slotsFile
	fresh, err := readJSON(filepath.Join(s.dir, slotsName), &st)
	if err != nil {
		return fmt.Errorf("schedule slots: %w", err)
	}
	if fresh {
		st = slotsFile{}
	}
	if st.Schedules == nil {
		st.Schedules = map[string]slot{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return nil
	}
	if err := s.loadRunsLocked(); err != nil {
		return fmt.Errorf("schedule runs: %w", err)
	}
	s.state, s.loaded = st, true
	s.recoverLocked(now)
	return nil
}

// readJSON reads path into v; a missing file is no error. One that
// doesn't parse is set aside (atomicfile.SetAside), so nothing written
// later replaces it, and v stays empty: fresh says so. err is for a file
// that can't be read or set aside, which nothing may write over.
func readJSON(path string, v any) (fresh bool, err error) {
	data, err := os.ReadFile(path) //nolint:gosec // the daemon's own state file
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	parseErr := json.Unmarshal(data, v)
	if parseErr == nil {
		return false, nil
	}
	if _, err := atomicfile.SetAside(path, parseErr); err != nil {
		return false, err
	}
	return true, nil
}

// persist writes runs.json and slots.json as memory holds them now,
// each when it changed since the last write. save keeps the writes in
// the order of their copies. runs.json goes first: a crash between the
// two then leaves a run's row with its slot not yet handled, which the
// next start sorts out (recoverLocked, dealtLocked), never a slot
// handled with no row, which would be lost with no trace.
func (s *Service) persist() {
	s.save.Lock()
	defer s.save.Unlock()
	s.mu.Lock()
	st := slotsFile{LastTick: s.state.LastTick, Schedules: maps.Clone(s.state.Schedules)}
	runs := s.runRowsLocked()
	s.mu.Unlock()
	s.write(runsName, runs, &s.saved.runs)
	s.write(slotsName, st, &s.saved.slots)
}

// write writes v as name, atomically, unless last says it is there
// already.
func (s *Service) write(name string, v any, last *[]byte) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		slog.Error("schedule state", "file", name, "err", err)
		return
	}
	if bytes.Equal(data, *last) {
		return
	}
	if err := atomicfile.Rewrite(filepath.Join(s.dir, name), data); err != nil {
		slog.Error("schedule state not written", "file", name, "err", err)
		return
	}
	*last = data
}

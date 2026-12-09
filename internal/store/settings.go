package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// settings are the daemon's own settings (settings.json): since the
// settings file (User/settings.json, internal/usersettings; ADR 0166),
// a copy of them kept in step with it, for a release that reads only
// this one, and the values used while that file is broken from the
// daemon's start. A key no field names is ignored as it is read, and
// gone once a change is written: claudeGoAgent, which ran Claude through
// the Go agent while the Node adapter was the default (ADR 0066), and
// codexGoAgent and goAgents, v0.52.0's and v0.66.0's switches for
// Codex's (ADR 0142). MovedToUser marks the move of its changed values
// into the settings file made; an older release drops it with its next
// write, so the move runs again after a downgrade.
type settings struct {
	SleepAfterMinutes *int  `json:"sleepAfterMinutes,omitempty"`
	DebugLog          bool  `json:"debugLog,omitempty"`
	KeepTranscripts   *bool `json:"keepTranscripts,omitempty"`
	TranscriptDays    int   `json:"transcriptDays,omitempty"`
	CheckUpdates      *bool `json:"checkUpdates,omitempty"`
	MovedToUser       bool  `json:"movedToUser,omitempty"`
}

// defaultSleepAfter is how long chats idle before they sleep, until the
// user picks another time.
const defaultSleepAfter = 30 * time.Minute

// current is settings.json, read once and then kept (a hand edit while
// the daemon runs is seen at its next start); one that doesn't parse is
// set aside and read as empty (readJSON). One that can't be read at all
// reads as the defaults and isn't kept, so it's read again next time
// (loadSettingsLocked). Once read, it takes no lock.
func (s *Store) current() settings {
	if set := s.set.Load(); set != nil {
		return *set
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	set, _ := s.loadSettingsLocked()
	return set
}

// loadSettingsLocked is current, under mu, with the read's error: a read that
// failed for any reason but no file or a parse error (EACCES, EIO) is
// never kept, and is logged only when it changes.
func (s *Store) loadSettingsLocked() (settings, error) {
	if set := s.set.Load(); set != nil {
		return *set, nil
	}
	var set settings
	_, aside, err := readJSONAside(filepath.Join(s.dir, "settings.json"), &set)
	if err != nil {
		if s.setErr == nil || s.setErr.Error() != err.Error() {
			slog.Warn("reading settings.json", "err", err)
		}
		s.setErr = err
		return settings{}, err
	}
	s.setErr, s.setAside = nil, aside
	s.set.Store(&set)
	return set, nil
}

// changeSettings applies change to settings.json, and keeps the result
// once it's written. A file that can't be read is never written over: the
// change is refused, naming it.
func (s *Store) changeSettings(change func(*settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	set, err := s.loadSettingsLocked()
	if err != nil {
		return fmt.Errorf("settings.json can't be read, so it isn't written over: %w", err)
	}
	change(&set)
	path := filepath.Join(s.dir, "settings.json")
	if err := writeJSON(path, set); err != nil {
		return err
	}
	s.set.Store(&set)
	s.setAside = false
	return nil
}

// ChangeSettings makes change in one write of settings.json: all of it is
// written, or, refused, none.
func (s *Store) ChangeSettings(c model.SettingsChange) error {
	return s.changeSettings(func(set *settings) {
		if c.SleepAfter != nil {
			m := int(*c.SleepAfter / time.Minute)
			set.SleepAfterMinutes = &m
		}
		if c.DebugLog != nil {
			set.DebugLog = *c.DebugLog
		}
		if c.KeepTranscripts != nil {
			set.KeepTranscripts = new(*c.KeepTranscripts)
		}
		if c.TranscriptDays != nil {
			set.TranscriptDays = *c.TranscriptDays
		}
		if c.CheckUpdates != nil {
			set.CheckUpdates = new(*c.CheckUpdates)
		}
	})
}

// SleepAfter returns how long a chat idles before its agent sleeps; 0:
// never.
func (s *Store) SleepAfter() time.Duration {
	if m := s.current().SleepAfterMinutes; m != nil {
		return time.Duration(*m) * time.Minute
	}
	return defaultSleepAfter
}

// DebugLog says whether the log has DEBUG lines (ADR 0038).
func (s *Store) DebugLog() bool {
	return s.current().DebugLog
}

// SetDebugLog remembers whether the log has DEBUG lines.
func (s *Store) SetDebugLog(on bool) error {
	return s.changeSettings(func(set *settings) { set.DebugLog = on })
}

// KeepTranscripts says whether Nushi keeps its own copy of chats'
// transcripts (ADR 0047); on until turned off.
func (s *Store) KeepTranscripts() bool {
	keep := s.current().KeepTranscripts
	return keep == nil || *keep
}

// SetKeepTranscripts remembers whether Nushi keeps copies of transcripts.
func (s *Store) SetKeepTranscripts(on bool) error {
	return s.changeSettings(func(set *settings) { set.KeepTranscripts = &on })
}

// TranscriptDays is how many days a transcript's copy is kept after it
// was last written; 0: for good.
func (s *Store) TranscriptDays() int {
	return s.current().TranscriptDays
}

// SetTranscriptDays remembers how many days copies are kept; 0: for good.
func (s *Store) SetTranscriptDays(days int) error {
	return s.changeSettings(func(set *settings) { set.TranscriptDays = days })
}

// CheckUpdates says whether the daemon asks GitHub for a newer release;
// on until turned off.
func (s *Store) CheckUpdates() bool {
	on := s.current().CheckUpdates
	return on == nil || *on
}

// errSetAside says a file was damaged and set aside, so it read as empty:
// what it held isn't known.
var errSetAside = errors.New("it was damaged and set aside")

// Moved says the changed settings were moved into the settings file
// (usersettings.Old); an error when settings.json can't be read, or was
// set aside as damaged and not written since, so its values aren't the
// user's.
func (s *Store) Moved() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	set, err := s.loadSettingsLocked()
	if err == nil && s.setAside {
		err = fmt.Errorf("settings.json: %w", errSetAside)
	}
	return set.MovedToUser, err
}

// SetMoved marks the settings moved into the settings file.
func (s *Store) SetMoved() error {
	return s.changeSettings(func(set *settings) { set.MovedToUser = true })
}

// copiedSettings is settings-copied.json: the daemon's settings as
// settings.json last held them in step with the settings file, by their
// ids there. A release before the settings file never touches it, so
// after a downgrade's writes it tells what that release changed
// (usersettings.Old).
type copiedSettings struct {
	Values map[string]json.RawMessage `json:"values"`
}

// Copied is the values settings.json last held in step with the settings
// file, by id; nil when never recorded. An error when settings-copied.json
// can't be read, or was set aside as damaged and not written since: then
// what it held isn't known.
func (s *Store) Copied() (map[string]json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.copiedAside {
		return nil, fmt.Errorf("settings-copied.json: %w", errSetAside)
	}
	var c copiedSettings
	_, aside, err := readJSONAside(filepath.Join(s.dir, "settings-copied.json"), &c)
	if err != nil {
		slog.Warn("reading settings-copied.json", "err", err)
		return nil, err
	}
	if aside {
		s.copiedAside = true
		return nil, fmt.Errorf("settings-copied.json: %w", errSetAside)
	}
	return c.Values, nil
}

// SetCopied records the values settings.json holds now in step with the
// settings file.
func (s *Store) SetCopied(values map[string]json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSON(filepath.Join(s.dir, "settings-copied.json"), copiedSettings{Values: values}); err != nil {
		return err
	}
	s.copiedAside = false
	return nil
}

package usersettings

import (
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// The daemon's own settings' ids: the five it applies, even while the
// app is quit.
const (
	SleepAfterMinutes = "chats.sleepAfterMinutes"
	DebugLines        = "logs.debugLines"
	KeepTranscripts   = "history.keepTranscripts"
	DeleteCopiesAfter = "history.deleteCopiesAfterDays"
	CheckForUpdates   = "updates.checkForUpdates"
)

// Old is the daemon's old settings file (internal/store's settings.json),
// which keeps a copy of its five settings: what a release before the
// settings file reads, after a downgrade, and what the daemon uses when
// the settings file is broken from its start. Moved says the move of its
// changed settings into the settings file was made (a downgraded
// release's write drops the mark, so the move runs again after it, for
// the keys the file lacks).
type Old interface {
	SleepAfter() time.Duration
	DebugLog() bool
	KeepTranscripts() bool
	TranscriptDays() int
	CheckUpdates() bool
	ChangeSettings(model.SettingsChange) error
	Moved() bool
	SetMoved() error
}

// move adds the old file's changed settings to the settings file, each
// only where the file has no such key (never over one written by
// hand), and never a default; once, then marked. A file that refuses
// them (broken, read-only) is tried again at the next start.
func (f *File) move() {
	if f.old.Moved() {
		return
	}
	var changes []Change
	for id, v := range f.fromOld() {
		if s, _ := Lookup(id); !s.IsDefault(v) {
			changes = append(changes, Change{ID: id, Value: v, IfMissing: true})
		}
	}
	// Nothing to move makes no file.
	if err := f.moveIn(changes); err != nil {
		slog.Warn("moving the daemon's settings into settings.json", "err", err)
		return
	}
	if err := f.old.SetMoved(); err != nil {
		slog.Warn("marking the daemon's settings moved", "err", err)
	}
}

// moveIn makes changes in the file, if there are any.
func (f *File) moveIn(changes []Change) error {
	if len(changes) == 0 {
		return nil
	}
	return Edit(f.path, changes)
}

// fromOld is the old file's five settings, by id.
func (f *File) fromOld() map[string]json.RawMessage {
	return map[string]json.RawMessage{
		SleepAfterMinutes: number(int(f.old.SleepAfter() / time.Minute)),
		DebugLines:        boolean(f.old.DebugLog()),
		KeepTranscripts:   boolean(f.old.KeepTranscripts()),
		DeleteCopiesAfter: number(f.old.TranscriptDays()),
		CheckForUpdates:   boolean(f.old.CheckUpdates()),
	}
}

// oldValues is the old file's settings that aren't their defaults: the
// values in force while the settings file has never read.
func (f *File) oldValues() map[string]json.RawMessage {
	values := map[string]json.RawMessage{}
	for id, v := range f.fromOld() {
		if s, _ := Lookup(id); !s.IsDefault(v) {
			values[id] = v
		}
	}
	return values
}

// copyToOld writes the daemon's settings in force into the old file,
// when they differ from what it holds.
func (f *File) copyToOld(values map[string]json.RawMessage) {
	old := f.fromOld()
	same := true
	for id := range old {
		same = same && equal(old[id], valueOf(values, id))
	}
	if same {
		return
	}
	sleep := time.Duration(intOf(values, SleepAfterMinutes)) * time.Minute
	debug, keep, check := boolOf(values, DebugLines), boolOf(values, KeepTranscripts), boolOf(values, CheckForUpdates)
	days := intOf(values, DeleteCopiesAfter)
	if err := f.old.ChangeSettings(model.SettingsChange{SleepAfter: &sleep, DebugLog: &debug, KeepTranscripts: &keep,
		TranscriptDays: &days, CheckUpdates: &check}); err != nil {
		slog.Warn("copying the daemon's settings to its old file", "err", err)
	}
}

// values is the settings in force.
func (f *File) values() map[string]json.RawMessage {
	st, _ := f.State()
	return st.Values
}

// SleepAfter is how long a chat idles before its agent sleeps; 0: never.
func (f *File) SleepAfter() time.Duration {
	return time.Duration(intOf(f.values(), SleepAfterMinutes)) * time.Minute
}

// DebugLog says whether the log has DEBUG lines (ADR 0038).
func (f *File) DebugLog() bool { return boolOf(f.values(), DebugLines) }

// KeepTranscripts says whether Nushi keeps its own copy of chats'
// transcripts (ADR 0047).
func (f *File) KeepTranscripts() bool { return boolOf(f.values(), KeepTranscripts) }

// TranscriptDays is how many days a transcript's copy is kept after it
// was last written; 0: for good.
func (f *File) TranscriptDays() int { return intOf(f.values(), DeleteCopiesAfter) }

// CheckUpdates says whether the daemon asks GitHub for a newer release.
func (f *File) CheckUpdates() bool { return boolOf(f.values(), CheckForUpdates) }

// SetCheckUpdates turns the update checks on or off in the file.
func (f *File) SetCheckUpdates(on bool) error {
	_, err := f.Edit([]Change{{ID: CheckForUpdates, Value: boolean(on)}})
	return err
}

// ChangeSettings makes an older app's SetSettings in the file: each
// field given, in one edit.
func (f *File) ChangeSettings(c model.SettingsChange) error {
	var changes []Change
	add := func(id string, v json.RawMessage) { changes = append(changes, Change{ID: id, Value: v}) }
	if c.SleepAfter != nil {
		add(SleepAfterMinutes, number(int(*c.SleepAfter/time.Minute)))
	}
	if c.DebugLog != nil {
		add(DebugLines, boolean(*c.DebugLog))
	}
	if c.KeepTranscripts != nil {
		add(KeepTranscripts, boolean(*c.KeepTranscripts))
	}
	if c.TranscriptDays != nil {
		add(DeleteCopiesAfter, number(*c.TranscriptDays))
	}
	if c.CheckUpdates != nil {
		add(CheckForUpdates, boolean(*c.CheckUpdates))
	}
	_, err := f.Edit(changes)
	return err
}

// valueOf is id's value in values, else its default.
func valueOf(values map[string]json.RawMessage, id string) json.RawMessage {
	if v, ok := values[id]; ok {
		return v
	}
	s, _ := Lookup(id)
	return s.Default
}

// Bool is the boolean setting id's value in values, else its default.
func Bool(values map[string]json.RawMessage, id string) bool { return boolOf(values, id) }

func boolOf(values map[string]json.RawMessage, id string) bool {
	var b bool
	_ = json.Unmarshal(valueOf(values, id), &b) // checked as read
	return b
}

func intOf(values map[string]json.RawMessage, id string) int {
	var n float64
	_ = json.Unmarshal(valueOf(values, id), &n) // checked as read: a whole number
	return int(n)
}

func boolean(b bool) json.RawMessage { return json.RawMessage(strconv.FormatBool(b)) }
func number(n int) json.RawMessage   { return json.RawMessage(strconv.Itoa(n)) }

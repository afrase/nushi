package usersettings

import (
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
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
// values into the settings file was made; a downgraded release's write
// drops the mark, so the move runs again after it. Its error says the
// old file's values aren't the user's: it can't be read, or it was
// damaged and set aside, so it reads as the defaults. Copied is the five
// values the old file last held in step with the settings file (nil:
// never recorded), kept where such a release never writes: after its
// writes, the values that differ from it are what it changed. Its error
// says the record can't be read or was damaged: as the old file was
// kept in step with the settings file, the settings file's values stand
// in for it.
type Old interface {
	SleepAfter() time.Duration
	DebugLog() bool
	KeepTranscripts() bool
	TranscriptDays() int
	CheckUpdates() bool
	ChangeSettings(model.SettingsChange) error
	Moved() (bool, error)
	SetMoved() error
	Copied() (map[string]json.RawMessage, error)
	SetCopied(map[string]json.RawMessage) error
}

// pending is what the old file holds that the settings file hasn't
// taken, while the move isn't marked made. Before the first move: each
// changed value, only where the file has no such key at all (never over
// one written by hand), never a default. After a downgraded release's
// writes (the mark dropped, the record of the last copy kept): each
// value it changed since, over the file's, a default as a reset; when
// the record can't be read, each value that differs from the file's
// (file: the values it sets). A value its setting can't take is left
// out.
func (f *File) pending(file map[string]json.RawMessage) []Change {
	old := f.fromOld()
	copied, err := f.old.Copied()
	if err != nil {
		copied = file
	}
	var changes []Change
	for _, id := range slices.Sorted(maps.Keys(old)) {
		v := old[id]
		s, _ := Lookup(id)
		switch {
		case s.Check(v) != "":
		case copied == nil && !s.IsDefault(v):
			changes = append(changes, Change{ID: id, Value: v, IfMissing: true})
		case copied != nil && !equal(valueOf(copied, id), v):
			changes = append(changes, Change{ID: id, Value: v})
		}
	}
	return changes
}

// move makes the pending changes in the file, records the old file's
// values as taken, and marks the move made. False when the file refuses
// them (broken, read-only, a link to nothing) or the old file can't be
// marked: then nothing is marked, the old file isn't written from the
// settings file, and the next read of a changed text, or the next start,
// tries again.
func (f *File) move(file map[string]json.RawMessage) bool {
	if changes := f.pending(file); len(changes) > 0 {
		if err := Edit(f.path, changes); err != nil {
			slog.Warn("moving the daemon's settings into settings.json", "err", err)
			return false
		}
	}
	if err := f.old.SetCopied(f.fromOld()); err != nil {
		slog.Warn("recording the daemon's settings moved", "err", err)
		return false
	}
	if err := f.old.SetMoved(); err != nil {
		slog.Warn("marking the daemon's settings moved", "err", err)
		return false
	}
	return true
}

// mark marks the move made without moving anything, for an old file
// whose values aren't the user's (Old.Moved's error): the settings
// file's values are then copied over it (copyToOld). False when the old
// file can't be written, as when it can't be read: it is left as it is.
func (f *File) mark() bool {
	if err := f.old.SetMoved(); err != nil {
		slog.Warn("marking the daemon's settings moved", "err", err)
		return false
	}
	return true
}

// laid is text's values with the pending changes laid over them, as the
// move would make them: the values in force while it is refused.
func (f *File) laid(text Text) map[string]json.RawMessage {
	values := maps.Clone(text.Values)
	for _, c := range f.pending(text.Values) {
		s, _ := Lookup(c.ID)
		switch {
		case c.IfMissing && text.Has(c.ID):
		case s.IsDefault(c.Value):
			delete(values, c.ID)
		default:
			values[c.ID] = c.Value
		}
	}
	return values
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

// oldValues is the old file's settings that aren't their defaults, each
// one its setting can take: the values in force while the settings file
// has never read.
func (f *File) oldValues() map[string]json.RawMessage {
	values := map[string]json.RawMessage{}
	for id, v := range f.fromOld() {
		if s, _ := Lookup(id); !s.IsDefault(v) && s.Check(v) == "" {
			values[id] = v
		}
	}
	return values
}

// copyToOld writes the daemon's settings in force into the old file,
// when they differ from what it holds, and records them as copied.
func (f *File) copyToOld(values map[string]json.RawMessage) {
	old := f.fromOld()
	now := map[string]json.RawMessage{}
	same := true
	for id := range old {
		now[id] = valueOf(values, id)
		same = same && equal(old[id], now[id])
	}
	if !same {
		sleep := time.Duration(intOf(values, SleepAfterMinutes)) * time.Minute
		debug, keep, check := boolOf(values, DebugLines), boolOf(values, KeepTranscripts), boolOf(values, CheckForUpdates)
		days := intOf(values, DeleteCopiesAfter)
		if err := f.old.ChangeSettings(model.SettingsChange{SleepAfter: &sleep, DebugLog: &debug, KeepTranscripts: &keep,
			TranscriptDays: &days, CheckUpdates: &check}); err != nil {
			slog.Warn("copying the daemon's settings to its old file", "err", err)
			return
		}
	}
	if copied, err := f.old.Copied(); err != nil || !sameValues(copied, now) {
		if err := f.old.SetCopied(now); err != nil {
			slog.Warn("recording the daemon's settings copied", "err", err)
		}
	}
}

// sameValues says a and b hold the same ids, each read alike.
func sameValues(a, b map[string]json.RawMessage) bool {
	return maps.EqualFunc(a, b, equal)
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

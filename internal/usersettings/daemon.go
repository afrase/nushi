package usersettings

import (
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// The daemon's own settings' ids: the six it applies, even while the
// app is quit.
const (
	SleepAfterMinutes  = "chats.sleepAfterMinutes"
	DebugLines         = "logs.debugLines"
	KeepTranscripts    = "history.keepTranscripts"
	DeleteCopiesAfter  = "history.deleteCopiesAfterDays"
	CheckForUpdates    = "updates.checkForUpdates"
	AgentsMessageChats = "chats.agentsMessageChats"
)

// The settings a service of the daemon keeps a copy of in a file of its
// own (ADR 0166's amendments of 2026-12-15 and 2026-12-16): remote
// access's switch and relay, in remote.json, the assistant's switch and
// agent, in its assistant.json, and its Offers switch, in its home's
// options.json. The daemon gives each the file's value and writes the
// service's own changes into the file.
const (
	RemoteOn       = "remote.enable"
	Relay          = "remote.relay"
	AssistantOn    = "assistant.enable"
	AssistantAgent = "assistant.agent"
	Offers         = "assistant.offers"
)

// The settings for Deshi are newer than the daemon's old settings file, which
// has no copy of them.
const (
	DeshisPrompt              = "deshi.prompt"
	DeshisInstructions        = "deshi.instructions"
	DeshisModelsDev           = "deshi.modelsDev"
	DeshisPruneContext        = "deshi.pruneContext"
	DeshisProjectInstructions = "deshi.projectInstructions"
	DeshisLivePlans           = "deshi.livePlans"
)

// The settings for chats' generated titles (ADR 0182), newer than the old file
// too.
const (
	GenerateTitles = "chats.generateTitles"
	TitleModel     = "chats.titleModel"
)

// Old is the daemon's old settings file (internal/store's settings.json),
// which keeps a copy of its six settings: what a release before the
// settings file reads, after a downgrade, and what the daemon uses when
// the settings file is broken from its start. It is only written once
// the move is made: a value changed there by a downgraded release is
// replaced by the settings file's at the next start. Moved says the move
// of its values into the settings file was made, by a mark such a
// release never drops; its error says that can't be told, and the move
// waits.
type Old interface {
	SleepAfter() time.Duration
	DebugLog() bool
	KeepTranscripts() bool
	TranscriptDays() int
	CheckUpdates() bool
	AgentsMessageChats() bool
	ChangeSettings(model.SettingsChange) error
	Moved() (bool, error)
	SetMoved() error
}

// move adds the old file's changed values to the file, each only where
// the file has no such key at all (never over one written by hand),
// never a default, then marks the move made. An old file missing,
// unreadable or damaged reads as the defaults: nothing is added, and the
// move is only marked. False when the file refuses the edit (broken,
// read-only, a link to nothing) or the mark can't be written: then the
// old file isn't written from the settings file, and the next read of a
// changed text, or the next start, tries again.
func (f *File) move() bool {
	old := f.oldValues()
	if len(old) > 0 {
		changes := make([]Change, 0, len(old))
		for _, id := range slices.Sorted(maps.Keys(old)) {
			changes = append(changes, Change{ID: id, Value: old[id], IfMissing: true})
		}
		if err := Edit(f.path, changes); err != nil {
			slog.Warn("moving the daemon's settings into settings.json", "err", err)
			return false
		}
	}
	if err := f.old.SetMoved(); err != nil {
		slog.Warn("marking the daemon's settings moved", "err", err)
		return false
	}
	return true
}

// laid is text's values with the old file's changed values added where
// text has no such key, as the move would make them: the values in force
// while it waits.
func (f *File) laid(text Text) map[string]json.RawMessage {
	values := maps.Clone(text.Values)
	for id, v := range f.oldValues() {
		if !text.Has(id) {
			values[id] = v
		}
	}
	return values
}

// fromOld is the old file's six settings, by id.
func (f *File) fromOld() map[string]json.RawMessage {
	return map[string]json.RawMessage{
		SleepAfterMinutes:  number(int(f.old.SleepAfter() / time.Minute)),
		DebugLines:         boolean(f.old.DebugLog()),
		KeepTranscripts:    boolean(f.old.KeepTranscripts()),
		DeleteCopiesAfter:  number(f.old.TranscriptDays()),
		CheckForUpdates:    boolean(f.old.CheckUpdates()),
		AgentsMessageChats: boolean(f.old.AgentsMessageChats()),
	}
}

// oldValues is the old file's settings that aren't their defaults, each
// one its setting can take: what the move adds, and the values in force
// while the settings file has never read.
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
// when they differ from what it holds: the copy is only ever written.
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
	days, chats := intOf(values, DeleteCopiesAfter), boolOf(values, AgentsMessageChats)
	if err := f.old.ChangeSettings(model.SettingsChange{SleepAfter: &sleep, DebugLog: &debug, KeepTranscripts: &keep,
		TranscriptDays: &days, CheckUpdates: &check, AgentsMessageChats: &chats}); err != nil {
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

// AgentsMessageChats says agents can message other chats and start chats
// (chat_send, chat_new; ADR 0170).
func (f *File) AgentsMessageChats() bool { return boolOf(f.values(), AgentsMessageChats) }

// DeshiPrompt replaces the default system prompt for new chats in Nushi.
// An empty string keeps the default.
func (f *File) DeshiPrompt() string { return Str(f.values(), DeshisPrompt) }

// DeshiInstructions is the user's own text for the system prompt of new Deshi
// chats; "" for none.
func (f *File) DeshiInstructions() string { return Str(f.values(), DeshisInstructions) }

// DeshiModelsDev says Deshi may look models up on models.dev.
func (f *File) DeshiModelsDev() bool { return boolOf(f.values(), DeshisModelsDev) }

// DeshiPruneContext says whether the model may omit old tool results.
func (f *File) DeshiPruneContext() bool { return boolOf(f.values(), DeshisPruneContext) }

// DeshiProjectInstructions says whether to include project files automatically.
func (f *File) DeshiProjectInstructions() bool { return boolOf(f.values(), DeshisProjectInstructions) }

// DeshiLivePlans says whether Deshi can create or update a live checklist.
func (f *File) DeshiLivePlans() bool { return boolOf(f.values(), DeshisLivePlans) }

// TitleMaker is the agent that makes new chats' titles, and the model as that
// agent names it (Deshi's has its connection in front); "" while titles are off
// or no model is picked.
func (f *File) TitleMaker() (agent, model string) {
	values := f.values()
	if !boolOf(values, GenerateTitles) {
		return "", ""
	}
	agent, model, _ = strings.Cut(Str(values, TitleModel), "/")
	return agent, model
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
	if c.AgentsMessageChats != nil {
		add(AgentsMessageChats, boolean(*c.AgentsMessageChats))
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

// Value is setting id's value in values, else its default.
func Value(values map[string]json.RawMessage, id string) json.RawMessage { return valueOf(values, id) }

// Changed says setting id's value differs between was and now, a
// missing one read as its default.
func Changed(was, now map[string]json.RawMessage, id string) bool {
	return !equal(valueOf(was, id), valueOf(now, id))
}

// Str is the string setting id's value in values, else its default;
// "" for null.
func Str(values map[string]json.RawMessage, id string) string {
	var s string
	_ = json.Unmarshal(valueOf(values, id), &s) // checked as read: a string or null
	return s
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

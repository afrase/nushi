package usersettings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/regularfile"
)

// maxText is the largest settings file read: far more than every
// setting written out takes.
const maxText = 1 << 20

// State is the file as the daemon last read it, and the values in force.
type State struct {
	// Path is the file's.
	Path string
	// Text is the last read: missing, broken, its problems and identity.
	Text Text
	// Values are the settings in force, by id, as compact JSON: the last
	// good read's (a broken file keeps them). A setting not here is its
	// default.
	Values map[string]json.RawMessage
	// Read says Values come from a read of the file, now or before; false
	// when the file was broken from the start, and only the daemon's own
	// settings are in force, from its old file's copy.
	Read bool
	// Version counts the changes of State, from 1.
	Version uint64
}

// File is <data>/User/settings.json as the daemon keeps it (ADR 0166):
// read at start, then looked at every second (Run), a broken read
// keeping the last good values; changed only through Edit, one change
// at a time, each edit made on the file's current text. Each change of
// its values reaches Changed, and is copied into the daemon's old file
// (Old), so a release that reads only that one still has its settings.
type File struct {
	path string
	old  Old

	// writing is held from a read of the file to the State it makes,
	// over the file's I/O on purpose: Look and Edit are one writer, so
	// an edit is made on the text the last look read or a newer one, and
	// the states are made in the order of the reads.
	writing sync.Mutex
	changed func(was, now map[string]json.RawMessage)

	// held is a text newly broken, or newly empty after values, under
	// writing, not made known until the next look reads it the same: an
	// editor writing the file in place (empty first, then the text) can
	// be caught halfway.
	held *Text

	mu    sync.Mutex // the fields below
	state State
	next  chan struct{} // closed at the next change of state
}

// Open reads the file at path (the daemon's User/settings.json), moving
// the old file's changed daemon settings into it first, once (move).
func Open(path string, old Old) *File {
	f := &File{path: path, old: old, next: make(chan struct{})}
	f.state = State{Path: path, Values: map[string]json.RawMessage{}}
	f.writing.Lock()
	defer f.writing.Unlock()
	f.lookLocked(false)
	return f
}

// OnChange gives the file what each change of its values calls for
// (the log's level, the update checks): called with the values before
// and after, in order, once the change is copied to the old file.
func (f *File) OnChange(changed func(was, now map[string]json.RawMessage)) {
	f.writing.Lock()
	defer f.writing.Unlock()
	f.changed = changed
}

// Run looks at the file every second until ctx ends: the file's own path
// each time, so an editor's save by a rename, a file replaced or the
// User folder itself replaced is seen as a change.
func (f *File) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			f.Look()
		}
	}
}

// Look reads the file now, and makes what changed known.
func (f *File) Look() {
	f.writing.Lock()
	defer f.writing.Unlock()
	f.lookLocked(true)
}

// State is the file as last read, and the channel closed at its next
// change: a watcher sends the state, then waits on it.
func (f *File) State() (State, <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.next
}

// Edit makes changes in the file (Edit's rules), then reads it again:
// the state after them. A broken file refuses them (BrokenError).
func (f *File) Edit(changes []Change) (State, error) {
	f.writing.Lock()
	defer f.writing.Unlock()
	err := Edit(f.path, changes)
	f.lookLocked(false)
	st, _ := f.State()
	return st, err
}

// lookLocked reads the file, under writing; a text like the last read
// changes nothing, and, with hold (a look, not an edit's own read), a
// text newly broken, or one with no value at all after values, counts
// only once the next look reads it the same (held). Until the move is made, a good read tries it first;
// while it is refused, the old file's values are laid over the file's
// and the old file is left as it is, so nothing of it is lost. An old
// file that can't be read, or was set aside as damaged, has nothing to
// move: the file's values stand alone, and the move is only marked.
func (f *File) lookLocked(hold bool) {
	f.mu.Lock()
	was := f.state // changed only under writing, held here
	f.mu.Unlock()
	text := f.read(was.Text)
	if was.Version > 0 && sameText(text, was.Text) {
		f.held = nil
		return
	}
	halfway := text.Broken && !was.Text.Broken || text.empty() && len(was.Values) > 0
	if hold && halfway && (f.held == nil || !sameText(*f.held, text)) {
		f.held = &text
		return
	}
	f.held = nil
	moved, oldErr := f.old.Moved()
	justMoved := false
	switch {
	case moved || text.Broken:
	case oldErr != nil:
		// The old file's values aren't the user's: nothing of it is
		// moved, the file's values stand alone.
		moved = f.mark()
		justMoved = moved
	default:
		moved = f.move(text.Values)
		justMoved = moved
		text = f.read(Text{})
	}
	now := was
	now.Text, now.Version = text, was.Version+1
	switch {
	case !text.Broken && (moved || oldErr != nil):
		now.Values, now.Read = text.Values, true
	case !text.Broken:
		now.Values, now.Read = f.laid(text), true
	case !was.Read:
		now.Values = f.oldValues()
	}
	f.mu.Lock()
	f.state = now
	close(f.next)
	f.next = make(chan struct{})
	f.mu.Unlock()
	if text.Broken {
		// The kind, not the reason: a reason may quote the file's text.
		slog.Warn("settings.json has an error, the last good settings are used", "line", text.Line(), "kind", text.Problems[0].Kind)
	}
	same := was.Version > 0 && maps.EqualFunc(was.Values, now.Values, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) })
	if moved && (justMoved || !same) {
		f.copyToOld(now.Values)
	}
	if f.changed != nil && was.Version > 0 && !same {
		f.changed(was.Values, now.Values)
	}
}

// empty says the file is there and reads with no value at all: empty,
// comments alone, or {}.
func (t Text) empty() bool {
	return !t.Missing && !t.Broken && len(t.Values) == 0 && len(t.Problems) == 0
}

// sameText says a and b are the same read: an unreadable file has no
// sum, so its reason tells one from another.
func sameText(a, b Text) bool {
	return a.Missing == b.Missing && a.Sum == b.Sum && slices.Equal(a.Problems, b.Problems)
}

// read is the file's text as Parse reads it: missing, or broken with an
// Unreadable problem when it can't be read at all (a folder in its place,
// too large, no permission), which keeps the last good values too. A
// text with last's sum is last, not parsed again: a look each second
// costs a read and a sum.
func (f *File) read(last Text) Text {
	b, err := regularfile.Read(f.path, maxText)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Text{Missing: true, Values: map[string]json.RawMessage{}}
	case err != nil:
		return Text{Broken: true, Values: map[string]json.RawMessage{},
			Problems: []Problem{{Kind: Unreadable, Reason: whyUnreadable(err)}}}
	}
	sum := sha256.Sum256(b)
	if last.Sum != "" && hex.EncodeToString(sum[:]) == last.Sum {
		return last
	}
	return Parse(b)
}

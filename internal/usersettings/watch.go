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
	// wrote runs between an edit's write and its read; nil but in a test,
	// which saves the file there as a hand edit would.
	wrote func()

	// held is a halfway text a look read, under writing, not made known
	// until the next look reads it the same (holdHalfway).
	held *Text
	// edited is the values an edit wrote, by id, under writing, until a
	// read that isn't broken (heardEdited).
	edited map[string]json.RawMessage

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
	f.lookLocked(takeHalfway)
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
	f.lookLocked(holdHalfway)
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
	if err == nil {
		f.keepEdited(changes)
	}
	if f.wrote != nil {
		f.wrote()
	}
	// The edit writes no broken text, nor an empty one unless it resets
	// each key the file had: a halfway text read here is a save caught
	// halfway, left to the looks.
	rule := skipHalfway
	if err == nil && f.resetsAll(changes) {
		rule = takeHalfway
	}
	f.lookLocked(rule)
	st, _ := f.State()
	return st, err
}

// resetsAll says changes reset each key of the file as last read, so the
// edit may leave it with no value at all. Under writing.
func (f *File) resetsAll(changes []Change) bool {
	f.mu.Lock()
	values := f.state.Text.Values
	f.mu.Unlock()
	for id := range values {
		if !slices.ContainsFunc(changes, func(c Change) bool { return c.ID == id && c.resets() }) {
			return false
		}
	}
	return true
}

// resets says c takes its key out of the file: a value of none, or the
// setting's default (Edit's reset); a move's never does.
func (c Change) resets() bool {
	if c.IfMissing {
		return false
	}
	s, _ := Lookup(c.ID)
	return c.Value == nil || s.IsDefault(c.Value)
}

// keepEdited keeps the values an edit wrote for the next read that isn't
// broken (heardEdited); a move's value (IfMissing) is written only where
// the key is missing, and is left out. Under writing.
func (f *File) keepEdited(changes []Change) {
	for _, c := range changes {
		if c.IfMissing {
			continue
		}
		if f.edited == nil {
			f.edited = map[string]json.RawMessage{}
		}
		v := c.Value
		if v == nil {
			v = valueOf(nil, c.ID)
		}
		f.edited[c.ID] = v
	}
}

// heardEdited makes known, at the first read since an edit that isn't
// broken, a value the edit wrote that the read doesn't find where the key
// reads as it did before the edit: a save made between the edit's write
// and its own read (which may have caught it halfway, broken). The look
// heard no change of the key, yet a service whose own value the edit
// wrote (the assistant's Offers switch, read from options.json) still
// holds it, and would stay apart from the file; so the key is heard
// changing from the edit's value to the file's. Under writing.
func (f *File) heardEdited(was, now map[string]json.RawMessage) {
	edited := f.edited
	f.edited = nil
	if f.changed == nil {
		return
	}
	var from map[string]json.RawMessage
	for id, v := range edited {
		if Changed(was, now, id) || equal(v, valueOf(now, id)) {
			continue
		}
		if from == nil {
			from = maps.Clone(now)
		}
		from[id] = v
	}
	if from != nil {
		f.changed(from, now)
	}
}

// halfwayRule is what a read does with a halfway text: one newly broken,
// with no value at all after values, as an editor writing the file in
// place (empty first, then the text) leaves it for a moment, or newly
// missing after values, as one saving by a rename (the file moved aside,
// then the new one written) leaves it. Made known,
// it would drop every value in force, and turn each service the file
// owns off, then on again at the save's text.
type halfwayRule int

const (
	// takeHalfway makes it known: the first read, or a text the daemon
	// wrote itself.
	takeHalfway halfwayRule = iota
	// holdHalfway, a look's, makes it known once the next look, a second
	// later, reads it the same (held): a save isn't caught halfway twice.
	holdHalfway
	// skipHalfway, the read after an edit that left no such text, leaves
	// it to the looks: it comes at any time after one, so it and the next
	// look may both fall inside one save.
	skipHalfway
)

// lookLocked reads the file, under writing; a text like the last read
// changes nothing, and a halfway text is taken as rule says. Until the
// move is made, a good read tries it first; while it waits (refused, or
// the mark not known), the old file's values are added where the file
// has no such key and the old file is left as it is, so nothing of it is
// lost. Once made, the file's values alone are in force, and the old
// file only gets their copy.
func (f *File) lookLocked(rule halfwayRule) {
	f.mu.Lock()
	was := f.state // changed only under writing, held here
	f.mu.Unlock()
	text := f.read(was.Text)
	if was.Version > 0 && sameText(text, was.Text) {
		f.held = nil
		if !text.Broken {
			f.heardEdited(was.Values, was.Values)
		}
		return
	}
	halfway := text.halfwayAfter(was)
	switch {
	case halfway && rule == skipHalfway:
		return
	case halfway && rule == holdHalfway && (f.held == nil || !sameText(*f.held, text)):
		f.held = &text
		return
	}
	f.held = nil
	moved, err := f.old.Moved()
	if err != nil {
		slog.Warn("reading the settings move's mark", "err", err)
	}
	justMoved := false
	if !moved && err == nil && !text.Broken {
		moved = f.move()
		justMoved = moved
		text = f.read(Text{})
	}
	now := was
	now.Text, now.Version = text, was.Version+1
	switch {
	case !text.Broken && moved:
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
	if !text.Broken {
		f.heardEdited(was.Values, now.Values)
	}
}

// halfwayAfter says t, read after was, may be a save caught halfway
// (halfwayRule): newly broken, or with no value at all, there or not,
// after values.
func (t Text) halfwayAfter(was State) bool {
	if t.Broken {
		return !was.Text.Broken
	}
	return len(was.Values) > 0 && (t.empty() || t.Missing && !was.Text.Missing)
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

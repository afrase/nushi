package usersettings

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tailscale/hujson"

	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/regularfile"
)

// The kinds of Problem.
const (
	// Syntax is text that doesn't read as JSON with comments: no value of
	// the file is used, the last good read stands.
	Syntax = "syntax"
	// Unknown is a key Nushi doesn't know: kept as written, unused.
	Unknown = "unknown"
	// Invalid is a value its setting can't take: that setting is its
	// default meanwhile.
	Invalid = "invalid"
	// Warning is text JSON doesn't allow that is read anyway, as VS Code
	// warns of it: a trailing comma. Nothing of the file is lost.
	Warning = "warning"
	// Unreadable is a file that is there but can't be read at all (a
	// folder in its place, too large, no permission): as with a syntax
	// error, the last good read stands. It has no line.
	Unreadable = "unreadable"
)

// Problem is one thing wrong in the file, on its line (from 1), in plain
// words.
type Problem struct {
	Line   int
	Key    string // the setting's id; "" for a syntax error
	Reason string
	Kind   string
}

// Text is the file as read: its values, what's wrong in it, and its
// text's identity.
type Text struct {
	// Missing says there is no file: every setting is its default.
	Missing bool
	// Broken says the text doesn't read (a Syntax problem), or the file
	// can't be read (an Unreadable one): it has no values, and the last
	// good read stands.
	Broken bool
	// Values are the settings the file sets to a value they can take, by
	// id, each as compact JSON. A key Nushi doesn't know, or a value of
	// the wrong type, isn't here.
	Values map[string]json.RawMessage
	// Problems are in the order of their lines.
	Problems []Problem
	// Sum is the text's sha256, in hex; "" when missing.
	Sum string
}

// Parse reads the file's text b: comments and trailing commas allowed,
// each key checked against the list. Read as VS Code reads it
// (jsonsettings.Commented): a byte order mark, a comment ending the file
// without a line break, and a file with no value at all (empty, or
// comments alone: every setting its default) are fine.
func Parse(b []byte) Text {
	sum := sha256.Sum256(b)
	t := Text{Values: map[string]json.RawMessage{}, Sum: hex.EncodeToString(sum[:])}
	b, _ = jsonsettings.Commented(b)
	root, err := hujson.Parse(bytes.Clone(b))
	if err != nil {
		line, why := syntaxError(err)
		return t.broken(line, why)
	}
	obj, ok := root.Value.(*hujson.Object)
	if !ok {
		return t.broken(lineOf(b, root.StartOffset), "the settings go in an object, between { and }")
	}
	t.Problems = trailingCommas(b, &root, nil)
	root.Standardize() // comments and trailing commas blanked: offsets kept
	std := root.Pack()
	seen := map[string]int{}
	for _, m := range obj.Members {
		var id string
		lit, _ := m.Name.Value.(hujson.Literal)
		_ = json.Unmarshal(lit, &id) // a name is always a string
		line := lineOf(b, m.Name.StartOffset)
		if at, twice := seen[id]; twice {
			t.Problems = append(t.Problems, Problem{Line: line, Key: id, Kind: Invalid,
				Reason: fmt.Sprintf("%s is there twice, also on line %d; this one is used", id, at)})
		}
		seen[id] = line
		raw := json.RawMessage(bytes.TrimSpace(std[m.Value.StartOffset:m.Value.EndOffset]))
		s, known := Lookup(id)
		why := ""
		if known {
			why = s.Check(raw)
		}
		switch {
		case !known:
			delete(t.Values, id)
			t.Problems = append(t.Problems, Problem{Line: line, Key: id, Kind: Unknown,
				Reason: "Nushi doesn't know " + id + "; kept as written"})
		case why != "":
			delete(t.Values, id)
			t.Problems = append(t.Problems, Problem{Line: line, Key: id, Kind: Invalid,
				Reason: why + "; its default is used"})
		default:
			var out bytes.Buffer
			_ = json.Compact(&out, raw) // valid: checked
			t.Values[id] = out.Bytes()
		}
	}
	slices.SortStableFunc(t.Problems, func(a, b Problem) int { return a.Line - b.Line })
	return t
}

// trailingCommas adds to problems a warning for each comma after the
// last member of an object or the last item of a list in v, at any
// depth, on the comma's line.
func trailingCommas(b []byte, v *hujson.Value, problems []Problem) []Problem {
	var last *hujson.Value
	switch c := v.Value.(type) {
	case *hujson.Object:
		for i := range c.Members {
			problems = trailingCommas(b, &c.Members[i].Value, problems)
		}
		if n := len(c.Members); n > 0 {
			last = &c.Members[n-1].Value
		}
	case *hujson.Array:
		for i := range c.Elements {
			problems = trailingCommas(b, &c.Elements[i], problems)
		}
		if n := len(c.Elements); n > 0 {
			last = &c.Elements[n-1]
		}
	}
	// hujson keeps a trailing comma as extras after the last value.
	if last != nil && last.AfterExtra != nil {
		problems = append(problems, Problem{Line: lineOf(b, last.EndOffset+len(last.AfterExtra)), Kind: Warning,
			Reason: "a comma after the last item, which JSON doesn't allow; it's read as if it weren't there"})
	}
	return problems
}

// broken is t with nothing read: the text has a syntax error on line.
func (t Text) broken(line int, why string) Text {
	t.Broken, t.Values = true, map[string]json.RawMessage{}
	t.Problems = []Problem{{Line: line, Kind: Syntax, Reason: why}}
	return t
}

// Has says the file has a key id, a value its setting can't take
// included.
func (t Text) Has(id string) bool {
	_, set := t.Values[id]
	return set || slices.ContainsFunc(t.Problems, func(p Problem) bool { return p.Key == id })
}

// Line is the line of the file's first syntax error, 0 when none.
func (t Text) Line() int {
	for _, p := range t.Problems {
		if p.Kind == Syntax {
			return p.Line
		}
	}
	return 0
}

// lineOf is the line (from 1) holding b[at].
func lineOf(b []byte, at int) int { return bytes.Count(b[:min(at, len(b))], []byte("\n")) + 1 }

// hujsonError is how hujson words a syntax error: "hujson: line 4,
// column 3: invalid character ..." (its errors have no type of their own).
var hujsonError = regexp.MustCompile(`^hujson: line (\d+), column \d+: (.*)$`)

var badCharacter = regexp.MustCompile(`^invalid character '(.+)'`)

// syntaxError is hujson's error's line and what's wrong, in plain words.
func syntaxError(err error) (int, string) {
	m := hujsonError.FindStringSubmatch(err.Error())
	if m == nil {
		return 1, "it doesn't read as JSON"
	}
	line, _ := strconv.Atoi(m[1])
	why := m[2]
	switch {
	case strings.Contains(why, "expecting ',' or '}'"), strings.Contains(why, "expecting ',' or ']'"):
		return line, "a comma is missing"
	case strings.Contains(why, "unexpected EOF"):
		return line, "the file ends before what it opened is closed"
	case strings.Contains(why, "at start of object name"):
		return line, "a key is a string in double quotes"
	case strings.Contains(why, "after object name"):
		return line, "a colon is missing after the key"
	case strings.HasPrefix(why, "invalid literal: "):
		return line, strings.TrimPrefix(why, "invalid literal: ") + " isn't JSON: a key or a string goes in double quotes"
	case strings.Contains(why, "after top-level value"):
		return line, "something follows the closing }"
	}
	if c := badCharacter.FindStringSubmatch(why); c != nil {
		return line, strconv.Quote(c[1]) + " isn't expected here"
	}
	return line, "it doesn't read as JSON: " + why
}

// Change is one key's change: set to Value, or, Value nil, reset (its
// key taken out). IfMissing makes it only where the file has no such key
// at all, a value it can't take included: a move from the old files
// never writes over a key written by hand.
type Change struct {
	ID        string
	Value     json.RawMessage
	IfMissing bool
}

// BrokenError refuses a change to a file with a syntax error, on Line,
// in the words the app shows.
type BrokenError struct{ Line int }

func (e BrokenError) Error() string {
	return fmt.Sprintf("settings.json has an error on line %d, so it wasn't changed", e.Line)
}

// UnreadableError refuses a change to a file that can't be read, saying
// why in the words the app shows.
type UnreadableError struct{ Why string }

func (e UnreadableError) Error() string {
	return "settings.json can't be read (" + e.Why + "), so it wasn't changed"
}

// whyUnreadable is why a file that is there can't be read, in plain
// words, without its path.
func whyUnreadable(err error) string {
	switch {
	case errors.Is(err, regularfile.ErrNotRegular):
		return "it isn't a plain file"
	case errors.Is(err, regularfile.ErrTooLarge):
		return "it's larger than 1 MiB"
	case errors.Is(err, fs.ErrPermission):
		return "Nushi isn't allowed to read it"
	}
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err.Error()
	}
	return err.Error()
}

// Edit makes changes in the file at path, each key edited in the file's
// text alone (jsonsettings.EditCommented): comments, order and keys it
// doesn't know stay. A value equal to its setting's default is written
// as a reset, so the file holds only what was changed, and a later
// release's default reaches everyone who never changed it. A setting
// not in the list, or a value it can't take, is refused before
// anything is written, as is a file with a syntax error (BrokenError);
// but a move's value it can't take (IfMissing) is only left out, so one
// old value out of bounds can't hold back the rest of a move.
func Edit(path string, changes []Change) error {
	made := make([]Change, 0, len(changes))
	for _, c := range changes {
		s, ok := Lookup(c.ID)
		if !ok {
			return fmt.Errorf("Nushi doesn't know %s", c.ID)
		}
		if c.Value != nil {
			if why := s.Check(c.Value); why != "" && c.IfMissing {
				slog.Warn("a moved setting left out of settings.json", "key", c.ID, "why", why)
				continue
			} else if why != "" {
				return errors.New(why)
			}
			if s.IsDefault(c.Value) {
				c.Value = nil
			}
		}
		made = append(made, c)
	}
	changes = made
	_, err := jsonsettings.EditCommented(path, func(m map[string]json.RawMessage) error {
		for _, c := range changes {
			if _, there := m[c.ID]; c.IfMissing && there {
				continue
			}
			if c.Value == nil {
				delete(m, c.ID)
			} else {
				m[c.ID] = c.Value
			}
		}
		return nil
	})
	if err != nil {
		switch b, rerr := jsonsettings.ReadFile(path); {
		case rerr == nil:
			if t := Parse(b); t.Broken {
				return BrokenError{Line: t.Line()}
			}
		case !errors.Is(rerr, fs.ErrNotExist):
			return UnreadableError{Why: whyUnreadable(rerr)}
		}
	}
	return err
}

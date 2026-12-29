// Package usersettings is Nushi's own settings file,
// <data>/User/settings.json, as VS Code keeps its user settings (ADR
// 0166): the one list of the settings (list.json, which the app's tests
// read too), the file read with its comments and checked against it, a
// key at a time written into its text, and the daemon's watch of it.
package usersettings

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/afrase/deshi/prompt"
)

// The setting types list.json names.
const (
	Boolean    = "boolean"
	Integer    = "integer"
	Number     = "number"
	String     = "string"
	Enum       = "enum"
	StringList = "stringList"
	StringMap  = "stringMap"
	// StringListMap is an object of string lists by key: a list for each
	// host, say.
	StringListMap = "stringListMap"
)

// The programs a setting is for: the app's are applied by the app, the
// daemon's by the daemon, which needs them while the app is quit.
const (
	App    = "app"
	Daemon = "daemon"
)

// Setting is one of list.json's entries: a setting of the file, its id
// there (dotted, lower camel case, grouped by the Settings page or group
// it is on, or the part of the window its control is in), its type,
// default, what it may be (Values: an enum's values, the numbers a number
// may be, as text, or the items a string list may hold; Schemes: a
// URL's, for a string that is one), what it does in a line, where its
// control is (Row: its row in Settings, or, NoRow, the menu or pane
// option that changes it, as Settings has no row for it), which program
// uses it and
// its key in that program's old file (app.json, or the daemon's
// settings.json), which keeps a copy for a downgrade; or, OldFile named,
// in the file of the daemon's service that keeps it (remote.json, the
// assistant's options.json), whose service the daemon gives the value.
type Setting struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Default     json.RawMessage `json:"default"`
	Values      []string        `json:"values,omitempty"`
	Minimum     *float64        `json:"minimum,omitempty"`
	Maximum     *float64        `json:"maximum,omitempty"`
	MaxLength   int             `json:"maxLength,omitempty"`
	OneLine     bool            `json:"oneLine,omitempty"`
	Nullable    bool            `json:"nullable,omitempty"`
	Keys        []string        `json:"keys,omitempty"`
	Schemes     []string        `json:"schemes,omitempty"`
	Description string          `json:"description"`
	Row         string          `json:"row"`
	NoRow       bool            `json:"noRow,omitempty"`
	Program     string          `json:"program"`
	OldFile     string          `json:"oldFile,omitempty"`
	Old         string          `json:"old,omitempty"`
}

//go:embed list.json
var listJSON []byte

// list is list.json, read once; a list that doesn't read is a build's
// mistake, which its test names.
var list = func() []Setting {
	var l []Setting
	if err := json.Unmarshal(listJSON, &l); err != nil {
		panic("usersettings: list.json: " + err.Error())
	}
	return l
}()

// List is every setting, in list.json's order.
func List() []Setting { return slices.Clone(list) }

// OwnOld says the daemon's old settings.json keeps s's copy: one of the
// daemon's own, not one a service keeps in a file of its own, nor one newer
// than that file.
func (s Setting) OwnOld() bool { return s.Program == Daemon && s.OldFile == "" && s.Old != "" }

// Lookup is the setting called id.
func Lookup(id string) (Setting, bool) {
	i := slices.IndexFunc(list, func(s Setting) bool { return s.ID == id })
	if i < 0 {
		return Setting{}, false
	}
	return list[i], true
}

// IsDefault says v reads as s's default, however it's written.
func (s Setting) IsDefault(v json.RawMessage) bool {
	return equal(v, s.Default)
}

// equal says two JSON values read alike, however they're written.
func equal(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// Check says why v can't be s's value, in plain words naming the
// setting; "" when it can.
func (s Setting) Check(v json.RawMessage) string {
	if !json.Valid(v) {
		return s.ID + " isn't a JSON value"
	}
	// A string read from bytes that aren't UTF-8 (a file saved as
	// Latin-1) would decode with its bad bytes replaced: a value nobody
	// wrote.
	if !utf8.Valid(v) {
		return s.ID + " isn't valid UTF-8 text"
	}
	if s.Nullable && string(bytes.TrimSpace(v)) == "null" {
		return ""
	}
	if why := s.check(v); why != "" {
		return s.ID + " " + why
	}
	return ""
}

// check is Check's work on a valid value that isn't an allowed null: why
// it can't be, after the setting's name. Each type is decoded into its
// own shape, so null and other types fail where they should.
func (s Setting) check(v json.RawMessage) string {
	switch s.Type {
	case Boolean:
		if !is[bool](v) {
			return "is true or false"
		}
	case Integer, Number:
		var f *float64
		if json.Unmarshal(v, &f) != nil || f == nil {
			return "is " + s.span()
		}
		return s.checkNumber(*f)
	case Enum:
		var e *string
		if json.Unmarshal(v, &e) != nil || e == nil || !slices.Contains(s.Values, *e) {
			return "is one of " + quoted(s.Values)
		}
	case String:
		return s.checkString(v)
	case StringList:
		return s.checkList(v, "a list of strings")
	case StringMap:
		return s.checkMap(v)
	case StringListMap:
		return s.checkListMap(v)
	default:
		return "has a type Nushi doesn't know: " + s.Type
	}
	return ""
}

// is says v decodes as a T, null not counted.
func is[T any](v json.RawMessage) bool {
	var t *T
	return json.Unmarshal(v, &t) == nil && t != nil
}

// checkString is check's for a string: its text, and a URL's scheme
// and host where it is one.
func (s Setting) checkString(v json.RawMessage) string {
	var t *string
	if json.Unmarshal(v, &t) != nil || t == nil {
		return "is a string" + s.orNull()
	}
	if why := s.checkText(*t); why != "" {
		return "is " + why
	}
	if s.ID == DeshisPrompt || s.ID == DeshisInstructions {
		if err := prompt.Check(*t); err != nil {
			return "cannot be used: " + err.Error()
		}
	}
	if len(s.Schemes) > 0 {
		if u, err := url.Parse(*t); err != nil || !slices.Contains(s.Schemes, u.Scheme) || u.Host == "" {
			return "is a " + s.urlKinds() + " URL" + s.orNull()
		}
	}
	return ""
}

// checkNumber is check's for a number: one of its Values, if it lists
// them, a whole one for an Integer, within its bounds.
func (s Setting) checkNumber(f float64) string {
	if len(s.Values) > 0 && !slices.Contains(s.Values, strconv.FormatFloat(f, 'f', -1, 64)) {
		return "is one of " + listed(s.Values)
	}
	if s.Type == Integer && (f != math.Trunc(f) || f > math.MaxInt32 || f < math.MinInt32) {
		return "is " + s.span()
	}
	if s.Minimum != nil && f < *s.Minimum || s.Maximum != nil && f > *s.Maximum {
		return "is " + s.span()
	}
	return ""
}

// span is what a number setting may be, in words: "a whole number from
// 0", "a number from 10 to 20".
func (s Setting) span() string {
	what := "a number"
	if s.Type == Integer {
		what = "a whole number"
	}
	switch {
	case s.Minimum != nil && s.Maximum != nil:
		return fmt.Sprintf("%s from %g to %g", what, *s.Minimum, *s.Maximum)
	case s.Minimum != nil:
		return fmt.Sprintf("%s from %g", what, *s.Minimum)
	case s.Maximum != nil:
		return fmt.Sprintf("%s up to %g", what, *s.Maximum)
	}
	return what
}

func (s Setting) checkMap(v json.RawMessage) string {
	var m map[string]*string
	if json.Unmarshal(v, &m) != nil || m == nil {
		return "is an object of strings"
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if len(s.Keys) > 0 && !slices.Contains(s.Keys, k) {
			return "has " + k + ", which isn't one of " + quoted(s.Keys)
		}
		if m[k] == nil {
			return "is an object of strings"
		}
		if why := s.checkText(*m[k]); why != "" {
			return "is an object of strings, each " + why
		}
	}
	return ""
}

// checkList is check's for a list of strings, in what follows "is "
// [what], the words for the shape it should have ("a list of strings",
// "an object of lists of strings"): each item one s takes, one of its
// Values where it lists them.
func (s Setting) checkList(v json.RawMessage, what string) string {
	var items []*string
	if json.Unmarshal(v, &items) != nil || items == nil || slices.Contains(items, nil) {
		return "is " + what
	}
	for _, it := range items {
		if len(s.Values) > 0 && !slices.Contains(s.Values, *it) {
			return "is " + what + ", each one of " + quoted(s.Values)
		}
		if why := s.checkText(*it); why != "" {
			return "is " + what + ", each " + why
		}
	}
	return ""
}

// checkListMap is check's for an object of string lists, by any key.
func (s Setting) checkListMap(v json.RawMessage) string {
	const what = "an object of lists of strings"
	var m map[string]json.RawMessage
	if json.Unmarshal(v, &m) != nil || m == nil {
		return "is " + what
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if why := s.checkList(m[k], what); why != "" {
			return why
		}
	}
	return ""
}

// checkText is what a string of s's must be when it isn't: longer than its
// MaxLength, or, OneLine, empty, with blanks around it, or with a
// control character.
func (s Setting) checkText(v string) string {
	if s.MaxLength > 0 && utf8.RuneCountInString(v) > s.MaxLength {
		return fmt.Sprintf("at most %d characters", s.MaxLength)
	}
	if !s.OneLine {
		return ""
	}
	if v == "" || strings.TrimSpace(v) != v || strings.ContainsFunc(v, unicode.IsControl) {
		return "one line of text, without blanks around it"
	}
	return ""
}

// urlKinds is the schemes a URL setting takes, as written: ws:// or
// wss://.
func (s Setting) urlKinds() string {
	kinds := make([]string, len(s.Schemes))
	for i, k := range s.Schemes {
		kinds[i] = k + "://"
	}
	return listed(kinds)
}

func (s Setting) orNull() string {
	if s.Nullable {
		return " or null"
	}
	return ""
}

// quoted is words as a list: "a", "b" or "c".
func quoted(words []string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = `"` + w + `"`
	}
	return listed(q)
}

// listed is words as a list: 2, 4 or 8.
func listed(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " or " + words[len(words)-1]
}

package assistant

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// An item's keys are the last parentheses of its line, "(due
// 2026-12-16; from: me 2026-12-15; note: todo/...)": each part a key
// and its value, "key value" or "key: value", in any order.

// todoKeyNames are the keys Nushi knows, in the order it writes them.
var todoKeyNames = []string{"due", "from", "project", "waiting", "note", "done"}

// retiredKeys are keys an older Nushi wrote: still read as keys, so a
// line's keys starting with one split as keys, but kept as written with
// the unknown parts, never listed and never written new.
var retiredKeys = []string{"today", "step", "snooze", "asked"}

// noColon are the keys written without a colon: "due 2026-12-16".
var noColon = map[string]bool{"due": true, "done": true}

// todoKeys are an item's keys. A part that starts with no known key, or
// with a retired one, is kept as written in unknown, so a line Nushi
// changes keeps it.
type todoKeys struct {
	Due, From, Project, Waiting, Note, Done string
	unknown                                 []string
}

// keyField is k's value of key, nil for a key Nushi doesn't know.
func keyField(k *todoKeys, key string) *string {
	switch key {
	case "due":
		return &k.Due
	case "from":
		return &k.From
	case "project":
		return &k.Project
	case "waiting":
		return &k.Waiting
	case "note":
		return &k.Note
	case "done":
		return &k.Done
	}
	return nil
}

// splitKeys splits an item's text after its box into the task and its
// keys. Each " (" is tried from the right: the keys are the rightmost
// whose inner text, up to the line's final ")", reads as keys
// (keysGroup), so a value holding brackets ("waiting: Theo (the oven
// guy)") is read whole. part is the keys as written, " (...)", "" for
// none.
func splitKeys(text string) (task string, keys todoKeys, part string) {
	text = strings.TrimRight(text, " \t")
	if !strings.HasSuffix(text, ")") {
		return strings.TrimSpace(text), todoKeys{}, ""
	}
	padded := " " + text // keys with no task before them: "(due ...)"
	for i := strings.LastIndex(padded, " ("); i >= 0; i = strings.LastIndex(padded[:i], " (") {
		inner := padded[i+2 : len(padded)-1]
		if !keysGroup(inner) || !balanced(inner) {
			continue
		}
		for p := range strings.SplitSeq(inner, ";") {
			key, value := keyPart(p)
			if field := keyField(&keys, key); field != nil {
				*field = value
				continue
			}
			if p = strings.TrimSpace(p); p != "" {
				keys.unknown = append(keys.unknown, p)
			}
		}
		task = strings.TrimSpace(padded[:i])
		return task, keys, padded[max(i, 1):]
	}
	return strings.TrimSpace(text), todoKeys{}, ""
}

// keysGroup says inner, a bracket's text, reads as keys rather than a
// task's own words: it starts with a known or retired key, and one of
// its parts is surely one, "key: value" or a key and a date ("due
// 2026-12-20"). "(today after work)" and "(note the stack trace)" are
// words, left in the title.
func keysGroup(inner string) bool {
	if key, _ := keyPart(inner); key == "" {
		return false
	}
	for p := range strings.SplitSeq(inner, ";") {
		key, value := keyPart(p)
		if key == "" {
			continue
		}
		if rest := strings.TrimPrefix(strings.TrimSpace(p), key); strings.HasPrefix(rest, ":") {
			return true
		}
		if first, _, _ := strings.Cut(value, " "); isDate(first) {
			return true
		}
	}
	return false
}

// balanced says no ")" in s closes more than it opened: "due date)
// talk (see notes" is the end of a task's own words, not keys.
func balanced(s string) bool {
	depth := 0
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 {
			return false
		}
	}
	return true
}

// keyPart is a part's key, one of todoKeyNames or retiredKeys followed
// by a space or a colon ("" when it starts with none), and its value.
func keyPart(part string) (key, value string) {
	part = strings.TrimSpace(part)
	for _, k := range slices.Concat(todoKeyNames, retiredKeys) {
		rest, ok := strings.CutPrefix(part, k)
		if ok && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, ":")) {
			return k, strings.TrimSpace(strings.TrimPrefix(rest, ":"))
		}
	}
	return "", ""
}

// render is the keys as Nushi writes them, " (...)", in todoKeyNames'
// order with the unknown parts after; "" when there are none. Values
// are written as cleanValue makes them.
func (k todoKeys) render() string {
	var parts []string
	for _, name := range todoKeyNames {
		v := cleanValue(*keyField(&k, name))
		switch {
		case v == "":
		case noColon[name]:
			parts = append(parts, name+" "+v)
		default:
			parts = append(parts, name+": "+v)
		}
	}
	parts = append(parts, k.unknown...)
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, "; ") + ")"
}

// cleanValue is v as Nushi writes a value: on one line, its control and
// format characters left out, ";" as ",", and brackets as square ones,
// so no value can end the keys or split them.
func cleanValue(v string) string {
	return strings.NewReplacer(";", ",", "(", "[", ")", "]").Replace(oneLine(v))
}

// oneLine is t on one line: invalid bytes and control and format
// characters (a bidi mark among them) left out, line breaks and tabs as
// spaces, its spaces folded and trimmed.
func oneLine(t string) string {
	t = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(t, ""))
	return strings.Join(strings.Fields(t), " ")
}

// dateLayout is how a key's date is written.
const dateLayout = time.DateOnly

// isDate says v is a date as keys write it, YYYY-MM-DD.
func isDate(v string) bool {
	_, err := time.Parse(dateLayout, v)
	return err == nil && len(v) == len(dateLayout)
}

// fromKey is a from value read: its kind ("me", "chat", "assistant",
// "schedule"), a project chat's title or a schedule's name, and its
// date ("" when it has none, as an old "from: assistant").
type fromKey struct{ kind, title, date string }

// parseFrom reads a from value: `me DATE`, `chat DATE`, `assistant
// DATE`, `schedule NAME DATE` or `chat "TITLE" DATE`.
func parseFrom(v string) fromKey {
	v = strings.TrimSpace(v)
	var f fromKey
	if i := strings.LastIndexByte(v, ' '); i >= 0 && isDate(v[i+1:]) {
		f.date, v = v[i+1:], strings.TrimSpace(v[:i])
	} else if isDate(v) {
		return fromKey{date: v}
	}
	kind, rest, _ := strings.Cut(v, " ")
	f.kind = kind
	rest = strings.TrimSpace(rest)
	switch {
	case kind == "chat" && len(rest) >= 2 && strings.HasPrefix(rest, `"`) && strings.HasSuffix(rest, `"`):
		f.title = rest[1 : len(rest)-1]
	case kind == "schedule":
		f.title = rest
	}
	return f
}

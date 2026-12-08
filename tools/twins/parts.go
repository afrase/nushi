package main

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// language is how a file's code is read: Go by its syntax tree, Dart and
// Makefiles by a few textual rules, anything else as text.
type language int

const (
	other language = iota
	golang
	dart
	makefile
)

func lang(file string) language {
	switch base := path.Base(file); {
	case strings.HasSuffix(base, ".go"):
		return golang
	case strings.HasSuffix(base, ".dart"):
		return dart
	case base == "Makefile" || strings.HasSuffix(base, ".mk"):
		return makefile
	}
	return other
}

// sameCode says the part's code is the same in before and after, two versions
// of the file (nil: no file): what changed between them is only comments,
// spacing or line breaks. A declaration missing from both is the same.
func (p part) sameCode(file string, before, after []byte) bool {
	if before == nil || after == nil {
		return before == nil && after == nil
	}
	switch lang(file) {
	case golang:
		if same, ok := goSame(before, after, p.names); ok {
			return same
		}
	case dart:
		return slices.Equal(dartCode(before, p.names), dartCode(after, p.names))
	case makefile:
		return slices.Equal(makeCode(before, p.names), makeCode(after, p.names))
	case other:
	}
	return textCode(string(before), "#") == textCode(string(after), "#")
}

// missing are the part's declarations the file doesn't hold.
func (p part) missing(file string, src []byte) []string {
	var out []string
	for _, name := range p.names {
		var found bool
		switch lang(file) {
		case golang:
			found = goHas(src, name)
		case dart:
			found = len(dartCode(src, []string{name})) > 0
		case makefile:
			found = len(makeCode(src, []string{name})) > 0
		case other:
		}
		if !found {
			out = append(out, name)
		}
	}
	return out
}

// textCode is text without its comment lines (those starting with
// comment, after spacing) and without spacing at all, so a reflowed line
// reads the same. A comment after code on its line counts as code.
func textCode(src, comment string) string {
	var b strings.Builder
	for line := range strings.Lines(src) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, comment) {
			continue
		}
		b.WriteString(strings.Join(strings.Fields(line), ""))
	}
	return b.String()
}

var (
	// dartTypeRE is a class, enum, mixin, extension or typedef's first line.
	dartTypeRE = regexp.MustCompile(`^(?:(?:abstract|sealed|final|base|interface|mixin)\s+)*(?:class|enum|mixin|extension type|extension|typedef)\s+([A-Za-z_$][\w$]*)`)
	// dartDeclRE is a function, getter or variable's first line: words (a
	// type, const, final) and then the name, before what follows one.
	dartDeclRE = regexp.MustCompile(`^(?:[\w$<>?,.\[\] ]+\s+)?(?:get\s+|set\s+)?([A-Za-z_$][\w$]*)\s*(?:<[^>()]*>)?\s*(?:\(|=>|=[^=]|\{|;)`)
)

// dartCode is the code of the top-level declarations named in a Dart file
// (the whole file when none are), one string each in the file's order.
// A declaration starts at the margin and runs on through indented lines
// and lines that close a bracket, as dart format writes them.
func dartCode(src []byte, names []string) []string {
	if len(names) == 0 {
		return []string{textCode(string(src), "//")}
	}
	return regions(string(src), func(line string) bool {
		m := dartTypeRE.FindStringSubmatch(line)
		if m == nil {
			m = dartDeclRE.FindStringSubmatch(line)
		}
		return len(m) > 1 && slices.Contains(names, m[1])
	}, func(line string) bool { return strings.ContainsAny(line[:1], " \t})]") }, "//")
}

// makeRE is a Makefile rule's first line, with its targets.
var makeRE = regexp.MustCompile(`^([^\s:=#][^:=#]*):(?:[^=]|$)`)

// makeCode is the code of the rules named in a Makefile (the whole file
// when none are): a rule's line and its recipe's.
func makeCode(src []byte, names []string) []string {
	if len(names) == 0 {
		return []string{textCode(string(src), "#")}
	}
	return regions(string(src), func(line string) bool {
		m := makeRE.FindStringSubmatch(line)
		return len(m) > 1 && slices.ContainsFunc(strings.Fields(m[1]), func(t string) bool { return slices.Contains(names, t) })
	}, func(line string) bool { return line[0] == '\t' }, "#")
}

// regions are the stretches of src that start at a line at the margin
// that starts says starts one, and go on through blank lines and lines
// goes says go on, each as code (textCode).
func regions(src string, starts, goes func(string) bool, comment string) []string {
	var out []string
	var cur *strings.Builder
	for line := range strings.Lines(src) {
		text := strings.TrimRight(line, "\r\n")
		switch {
		case cur != nil && (strings.TrimSpace(text) == "" || goes(text)):
			cur.WriteString(line)
			continue
		case cur != nil:
			out = append(out, textCode(cur.String(), comment))
			cur = nil
		}
		if text != "" && text[0] != ' ' && text[0] != '\t' && starts(text) {
			cur = &strings.Builder{}
			cur.WriteString(line)
		}
	}
	if cur != nil {
		out = append(out, textCode(cur.String(), comment))
	}
	return out
}

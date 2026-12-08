package main

import (
	"bufio"
	"bytes"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// listFile is the twins list, relative to the repository's root.
const listFile = "tools/twins/twins.txt"

// group is one entry of the list: code copied on purpose, which a fix to
// one copy probably needs in the others.
type group struct {
	name     string
	rule     string    // what the copies have in common
	seen     []string  // the commits or review items that show it
	siblings []sibling // the copies, in the list's order
	each     []string  // a family's file endings ("_darwin.go"); none: siblings are listed
	line     int
}

// sibling is one copy: its label (an agent, a format, a service, a
// system) and the parts of files that hold it.
type sibling struct {
	label string
	parts []part
}

// part is a file, or a glob of whole files, and the declarations in it
// that hold the copy (none: the whole file).
type part struct {
	path  string
	names []string
}

var (
	nameRE  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	declRE  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)
	endRE   = regexp.MustCompile(`^_[a-z0-9]+\.go$`)
	globSet = "*?["
)

// parseList reads the list: a group's line at the margin ("name: rule"),
// then its indented lines: "seen: why" (one at least), and either
// "label: path [declaration...]" for each part of each copy, or "each:
// _a.go _b.go" for a family of files that differ only in their endings.
func parseList(data []byte) ([]*group, error) {
	var groups []*group
	var problems []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), " \t")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			problems = append(problems, fmt.Sprintf("line %d: want \"name: text\"", n))
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			groups = append(groups, &group{name: key, rule: value, line: n})
			continue
		}
		if len(groups) == 0 {
			problems = append(problems, fmt.Sprintf("line %d: an indented line before any group", n))
			continue
		}
		if err := groups[len(groups)-1].add(key, value); err != nil {
			problems = append(problems, fmt.Sprintf("line %d: %v", n, err))
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	problems = append(problems, checkGroups(groups)...)
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s:\n  %s", listFile, strings.Join(problems, "\n  "))
	}
	return groups, nil
}

// add reads one of g's indented lines.
func (g *group) add(key, value string) error {
	switch key {
	case "seen":
		g.seen = append(g.seen, value)
		return nil
	case "each":
		for end := range strings.FieldsSeq(value) {
			if !endRE.MatchString(end) {
				return fmt.Errorf("%q is no file ending such as _linux.go", end)
			}
			g.each = append(g.each, end)
		}
		return nil
	}
	if !nameRE.MatchString(key) {
		return fmt.Errorf("%q is no label (lower case, digits and -)", key)
	}
	fields := strings.Fields(value)
	p := part{path: fields[0], names: fields[1:]}
	if err := p.check(); err != nil {
		return err
	}
	i := slices.IndexFunc(g.siblings, func(s sibling) bool { return s.label == key })
	if i < 0 {
		g.siblings = append(g.siblings, sibling{label: key})
		i = len(g.siblings) - 1
	}
	g.siblings[i].parts = append(g.siblings[i].parts, p)
	return nil
}

// check says what is wrong with a part's line.
func (p part) check() error {
	if path.Clean(p.path) != p.path || path.IsAbs(p.path) || strings.HasPrefix(p.path, "../") {
		return fmt.Errorf("%q is no clean path from the root", p.path)
	}
	if _, err := path.Match(p.path, ""); err != nil {
		return fmt.Errorf("%q: %w", p.path, err)
	}
	if len(p.names) > 0 && strings.ContainsAny(p.path, globSet) {
		return fmt.Errorf("%q: a glob names whole files, no declarations", p.path)
	}
	if len(p.names) > 0 && lang(p.path) == other {
		return fmt.Errorf("%q: declarations are named only in Go, Dart and Makefiles", p.path)
	}
	for _, name := range p.names {
		if !declRE.MatchString(name) && (lang(p.path) != makefile || !nameRE.MatchString(name)) {
			return fmt.Errorf("%q is no declaration (name, or Type.method)", name)
		}
	}
	return nil
}

// checkGroups says what is wrong with the groups as a whole.
func checkGroups(groups []*group) []string {
	var problems []string
	seen := map[string]bool{}
	for _, g := range groups {
		at := fmt.Sprintf("line %d: %s", g.line, g.name)
		switch {
		case !nameRE.MatchString(g.name):
			problems = append(problems, at+": a group's name is lower case, digits and -")
		case seen[g.name]:
			problems = append(problems, at+": named twice")
		case len(g.seen) == 0:
			problems = append(problems, at+": no \"seen:\" line says why it is a group")
		case len(g.each) > 0 && len(g.siblings) > 0:
			problems = append(problems, at+": a family (each:) lists no siblings")
		case len(g.each) == 1:
			problems = append(problems, at+": a family needs two endings at least")
		case len(g.each) == 0 && len(g.siblings) < 2:
			problems = append(problems, at+": a group needs two siblings at least")
		}
		seen[g.name] = true
	}
	return problems
}

// named is the group of that name, or nil.
func named(groups []*group, name string) *group {
	i := slices.IndexFunc(groups, func(g *group) bool { return g.name == name })
	if i < 0 {
		return nil
	}
	return groups[i]
}

// matches says the part holds the file at p: its path, or a whole file
// its glob matches that is no test, fixture or generated file.
func (p part) matches(file string) bool {
	if !strings.ContainsAny(p.path, globSet) {
		return p.path == file
	}
	ok, _ := path.Match(p.path, file)
	return ok && !aside(file)
}

// aside says a file never holds a copy: a test, a fixture, generated
// code.
func aside(file string) bool {
	base := path.Base(file)
	return strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, "_test.dart") ||
		strings.HasSuffix(base, ".pb.go") || strings.HasSuffix(base, ".pb.dart") ||
		slices.Contains(strings.Split(file, "/"), "testdata") ||
		strings.HasPrefix(file, "internal/gen/") || strings.HasPrefix(file, "app/lib/gen/")
}

// family is one instance of a family group: the files of one folder that
// share a stem and differ only in the group's endings, as siblings
// labelled by their ending ("darwin").
func (g *group) family(stem string, files []string) []sibling {
	var out []sibling
	for _, end := range g.each {
		if slices.Contains(files, stem+end) {
			out = append(out, sibling{label: strings.TrimSuffix(strings.TrimPrefix(end, "_"), ".go"), parts: []part{{path: stem + end}}})
		}
	}
	return out
}

// stemOf is the stem of a file a family group takes, and whether it
// takes it.
func (g *group) stemOf(file string) (string, bool) {
	if aside(file) {
		return "", false
	}
	for _, end := range g.each {
		if stem, ok := strings.CutSuffix(file, end); ok {
			return stem, true
		}
	}
	return "", false
}

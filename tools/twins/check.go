package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// minWords is the least a Twins line says of what was done.
const minWords = 3

// trailerRE is the line a commit carries for a group it touched in part.
var trailerRE = regexp.MustCompile(`^Twins: ([a-z][a-z0-9-]*): (\S.*)$`)

// trailer is a Twins line: the group it answers for and what it says.
type trailer struct {
	commit, group, said string
}

// touch is where a change touched a sibling's code.
type touch struct {
	commit, file string
	names        []string // the declarations, none for a whole file
}

// finding is a group, or one instance of a family, that a change touched.
type finding struct {
	g        *group
	stem     string // a family's instance: its files' folder and stem
	siblings []sibling
	touched  map[string][]touch // by sibling label
	answer   *trailer           // the Twins line that answers for it
}

// partial says some siblings were touched and some were not.
func (f *finding) partial() bool { return len(f.touched) < len(f.siblings) }

// untouched are the siblings the change didn't touch.
func (f *finding) untouched() []sibling {
	return slices.DeleteFunc(slices.Clone(f.siblings), func(s sibling) bool { return f.touched[s.label] != nil })
}

// result is a change judged.
type result struct {
	commits  int // judged, merges left out
	findings []*finding
	trailers []trailer
	problems []string // Twins lines that can't be read or name no group
}

// stopped are the findings no Twins line answers for.
func (r result) stopped() []*finding {
	var out []*finding
	for _, f := range r.findings {
		if f.partial() && f.answer == nil {
			out = append(out, f)
		}
	}
	return out
}

func (r result) ok() bool { return len(r.problems) == 0 && len(r.stopped()) == 0 }

// judge finds, for the commits of a change (merges left out), the groups
// whose code they changed, and answers each touched only in part with
// a Twins line from any of the commits. files are the files at the
// change's head, where a family's instances are found.
func judge(r *repo, groups []*group, commits []commit, files []string) (result, error) {
	var res result
	found := map[string]*finding{}
	for _, c := range commits {
		if c.merge() {
			continue
		}
		res.commits++
		t, problems := trailers(c, groups)
		res.trailers = append(res.trailers, t...)
		res.problems = append(res.problems, problems...)
		changed, err := r.changed(c)
		if err != nil {
			return res, err
		}
		for _, f := range changed {
			if err := touches(r, groups, c, f, files, found); err != nil {
				return res, err
			}
		}
	}
	for _, f := range found {
		res.findings = append(res.findings, f)
	}
	order := map[*group]int{}
	for i, g := range groups {
		order[g] = i
	}
	slices.SortFunc(res.findings, func(a, b *finding) int {
		return cmp.Or(cmp.Compare(order[a.g], order[b.g]), strings.Compare(a.stem, b.stem))
	})
	for _, f := range res.findings {
		if i := slices.IndexFunc(res.trailers, func(t trailer) bool { return t.group == f.g.name }); i >= 0 {
			f.answer = &res.trailers[i]
		}
	}
	return res, nil
}

// touches records each sibling whose code the changed file f changes.
func touches(r *repo, groups []*group, c commit, f file, files []string, found map[string]*finding) error {
	var before, after []byte
	var read bool
	load := func() error {
		if read {
			return nil
		}
		read = true
		var err error
		if before, err = r.blob(f.oldBlob); err == nil {
			after, err = r.blob(f.newBlob)
		}
		return err
	}
	name := cmp.Or(f.newPath, f.oldPath)
	for _, g := range groups {
		for _, at := range instances(g, f, files) {
			for _, s := range at.siblings {
				for _, p := range s.parts {
					if !p.matches(f.oldPath) && !p.matches(f.newPath) {
						continue
					}
					if err := load(); err != nil {
						return err
					}
					if names, changed := p.changedIn(name, before, after); changed {
						record(found, g, at, s.label, touch{commit: c.id, file: name, names: names})
					}
				}
			}
		}
	}
	return nil
}

// record adds a touch of a sibling to its group's finding.
func record(found map[string]*finding, g *group, at instance, label string, t touch) {
	key := g.name + "\x00" + at.stem
	if found[key] == nil {
		found[key] = &finding{g: g, stem: at.stem, siblings: at.siblings, touched: map[string][]touch{}}
	}
	found[key].touched[label] = append(found[key].touched[label], t)
}

// instance is a group as it applies to one file: its listed siblings, or
// the family instance the file is in.
type instance struct {
	stem     string
	siblings []sibling
}

func instances(g *group, f file, files []string) []instance {
	if len(g.each) == 0 {
		return []instance{{siblings: g.siblings}}
	}
	var out []instance
	for _, p := range []string{f.oldPath, f.newPath} {
		stem, ok := g.stemOf(p)
		if !ok || slices.ContainsFunc(out, func(i instance) bool { return i.stem == stem }) {
			continue
		}
		if siblings := g.family(stem, files); len(siblings) >= 2 {
			out = append(out, instance{stem: stem, siblings: siblings})
		} else if s := removedFamily(g, stem, p, files); s != nil {
			out = append(out, instance{stem: stem, siblings: s})
		}
	}
	return out
}

// removedFamily is the instance of a file the change removed, when the
// head still holds one sibling of it: the others are its twins.
func removedFamily(g *group, stem, removed string, files []string) []sibling {
	if slices.Contains(files, removed) {
		return nil
	}
	left := g.family(stem, files)
	if len(left) != 1 {
		return nil
	}
	return append(left, sibling{label: strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(removed, stem), "_"), ".go"), parts: []part{{path: removed}}})
}

// changedIn says whether the part's code differs between before and after,
// and in which of its declarations.
func (p part) changedIn(file string, before, after []byte) ([]string, bool) {
	if len(p.names) == 0 {
		return nil, !p.sameCode(file, before, after)
	}
	var names []string
	for _, n := range p.names {
		if !(part{path: p.path, names: []string{n}}).sameCode(file, before, after) {
			names = append(names, n)
		}
	}
	return names, len(names) > 0
}

// trailers are a commit's Twins lines, and what is wrong with any of
// them: one not in the form, one naming no group (a typo must not pass),
// one that says too little of what was done.
func trailers(c commit, groups []*group) ([]trailer, []string) {
	var out []trailer
	var problems []string
	_, body, _ := strings.Cut(c.message, "\n")
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(strings.ToLower(line), "twins") {
			continue
		}
		at := fmt.Sprintf("%.12s: %q", c.id, cut(line, 100))
		m := trailerRE.FindStringSubmatch(line)
		switch {
		case m == nil:
			if strings.HasPrefix(strings.ToLower(strings.TrimLeft(line[5:], " ")), ":") {
				problems = append(problems, at+": not in the form \"Twins: <group>: <what was done>\"")
			}
		case named(groups, m[1]) == nil:
			problems = append(problems, at+": no group is named "+m[1]+" in "+listFile)
		case len(strings.Fields(m[2])) < minWords:
			problems = append(problems, fmt.Sprintf("%s: say what was done for the other siblings, in %d words at least", at, minWords))
		default:
			out = append(out, trailer{commit: c.id, group: m[1], said: m[2]})
		}
	}
	return out, problems
}

// validate says what the list names that the head doesn't hold: a file,
// a declaration, a glob or family that matches nothing. The list can't
// rot silently.
func validate(groups []*group, files []string, read func(string) ([]byte, error)) ([]string, error) {
	var problems []string
	for _, g := range groups {
		if len(g.each) > 0 {
			if !slices.ContainsFunc(files, func(f string) bool {
				stem, ok := g.stemOf(f)
				return ok && len(g.family(stem, files)) >= 2
			}) {
				problems = append(problems, g.name+": no folder has two files of these endings: "+strings.Join(g.each, " "))
			}
			continue
		}
		for _, s := range g.siblings {
			for _, p := range s.parts {
				more, err := p.validate(files, read)
				if err != nil {
					return nil, err
				}
				for _, m := range more {
					problems = append(problems, g.name+": "+s.label+": "+m)
				}
			}
		}
	}
	return problems, nil
}

func (p part) validate(files []string, read func(string) ([]byte, error)) ([]string, error) {
	if strings.ContainsAny(p.path, globSet) {
		if !slices.ContainsFunc(files, p.matches) {
			return []string{p.path + " matches no file"}, nil
		}
		return nil, nil
	}
	if !slices.Contains(files, p.path) {
		return []string{p.path + " is not there"}, nil
	}
	if aside(p.path) {
		return []string{p.path + " is a test, a fixture or generated code, which holds no copy"}, nil
	}
	if len(p.names) == 0 {
		return nil, nil
	}
	src, err := read(p.path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range p.missing(p.path, src) {
		out = append(out, p.path+" declares no "+n)
	}
	return out, nil
}

// cut is s as a person reads it in a log: no control characters, at most
// n characters.
func cut(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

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

// finding is a group that a change touched.
type finding struct {
	g       *group
	touched map[string][]touch // by sibling label
	answer  *trailer           // the Twins line that answers for it
}

// partial says some siblings were touched and some were not.
func (f *finding) partial() bool { return len(f.touched) < len(f.g.siblings) }

// untouched are the siblings the change didn't touch.
func (f *finding) untouched() []sibling {
	return slices.DeleteFunc(slices.Clone(f.g.siblings), func(s sibling) bool { return f.touched[s.label] != nil })
}

// drop is what the change takes out of a group of the base's list: the
// group, a sibling, a part's file or declaration, a whole file narrowed
// to declarations. Without a Twins line, a list edit in the change could
// switch the check off for the code it changes.
type drop struct {
	group  string
	what   []string
	answer *trailer
}

// result is a change judged.
type result struct {
	commits  int // judged, merges left out
	findings []*finding
	drops    []*drop
	moved    map[string]string // a file's path before a rename, to its path after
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

// unanswered are the drops no Twins line answers for.
func (r result) unanswered() []*drop {
	return slices.DeleteFunc(slices.Clone(r.drops), func(d *drop) bool { return d.answer != nil })
}

func (r result) ok() bool {
	return len(r.problems) == 0 && len(r.stopped()) == 0 && len(r.unanswered()) == 0
}

// judge finds, for the commits of a change (merges left out), the groups
// whose code they changed, and answers each touched only in part with
// a Twins line from any of the commits. A Twins line may name a group of
// groups or of known, or one the list held as its commit was made (a
// group the change both added and removed).
func judge(r *repo, groups, known []*group, commits []commit) (result, error) {
	res := result{moved: map[string]string{}}
	found := map[*group]*finding{}
	for _, c := range commits {
		if c.merge() {
			continue
		}
		res.commits++
		t, problems := trailers(c, known)
		if len(problems) > 0 {
			t, problems = trailers(c, slices.Concat(known, listsAround(r, c)))
		}
		res.trailers = append(res.trailers, t...)
		res.problems = append(res.problems, problems...)
		changed, err := r.changed(c)
		if err != nil {
			return res, err
		}
		for _, f := range changed {
			if f.oldPath != f.newPath && f.oldBlob != "" && f.newBlob != "" {
				res.moved[f.oldPath] = f.newPath
			}
			if err := touches(r, groups, c, f, found); err != nil {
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
		return cmp.Compare(order[a.g], order[b.g])
	})
	for _, f := range res.findings {
		f.answer = res.answer(f.g.name)
	}
	return res, nil
}

// listsAround are the groups of the list at c and at its first parent;
// a list that isn't there or doesn't read adds none.
func listsAround(r *repo, c commit) []*group {
	var out []*group
	for _, rev := range append([]string{c.id}, c.parents[:min(1, len(c.parents))]...) {
		if groups, _, err := readList(r, rev); err == nil {
			out = append(out, groups...)
		}
	}
	return out
}

// answer is the first Twins line for the group of that name, or nil.
func (r result) answer(group string) *trailer {
	if i := slices.IndexFunc(r.trailers, func(t trailer) bool { return t.group == group }); i >= 0 {
		return &r.trailers[i]
	}
	return nil
}

// dropped says what head's list no longer holds of each group of base's:
// the group, a sibling, a part's file or declaration, or a whole file
// that head narrows to declarations. A file the change renamed is the
// same file under its new path. A list may grow freely; what it loses
// needs a Twins line.
func dropped(base, head []*group, moved map[string]string) []*drop {
	var out []*drop
	for _, bg := range base {
		hg := named(head, bg.name)
		if hg == nil {
			out = append(out, &drop{group: bg.name, what: []string{"the group"}})
			continue
		}
		var what []string
		for _, bs := range bg.siblings {
			i := slices.IndexFunc(hg.siblings, func(s sibling) bool { return s.label == bs.label })
			if i < 0 {
				what = append(what, bs.label)
				continue
			}
			for _, bp := range bs.parts {
				what = append(what, lost(bs.label, bp, hg.siblings[i].parts, moved)...)
			}
		}
		if len(what) > 0 {
			out = append(out, &drop{group: bg.name, what: what})
		}
	}
	return out
}

// lost is what parts no longer hold of the base's part bp.
func lost(label string, bp part, parts []part, moved map[string]string) []string {
	at := bp.path
	for range len(moved) { // a file renamed twice in the change
		next, ok := moved[at]
		if !ok {
			break
		}
		at = next
	}
	var names []string
	whole := false
	found := false
	for _, p := range parts {
		if p.path == bp.path || p.path == at {
			found = true
			whole = whole || len(p.names) == 0
			names = append(names, p.names...)
		}
	}
	switch {
	case !found:
		return []string{label + ": " + bp.path}
	case whole:
		return nil
	case len(bp.names) == 0:
		return []string{label + ": " + bp.path + " (the whole file)"}
	}
	var out []string
	for _, n := range bp.names {
		if !slices.Contains(names, n) {
			out = append(out, label+": "+bp.path+" "+n)
		}
	}
	return out
}

// touches records each sibling whose code the changed file f changes.
func touches(r *repo, groups []*group, c commit, f file, found map[*group]*finding) error {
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
		for _, s := range g.siblings {
			for _, p := range s.parts {
				if !p.matches(f.oldPath) && !p.matches(f.newPath) {
					continue
				}
				if err := load(); err != nil {
					return err
				}
				if names, changed := p.changedIn(name, before, after); changed {
					if found[g] == nil {
						found[g] = &finding{g: g, touched: map[string][]touch{}}
					}
					found[g].touched[s.label] = append(found[g].touched[s.label], touch{commit: c.id, file: name, names: names})
				}
			}
		}
	}
	return nil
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
// a declaration, a glob that matches nothing. The list can't rot
// silently.
func validate(groups []*group, files []string, read func(string) ([]byte, error)) ([]string, error) {
	var problems []string
	for _, g := range groups {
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

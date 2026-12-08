package main

import (
	"fmt"
	"go/build"
	"maps"
	"path"
	"slices"
	"strings"
)

// endToEnd are the end-to-end tests, which drive many packages through the
// daemon's API: one runs, after the packages the change touches, when a
// package it imports itself changed its code. Its importers' importers
// don't count, and no other package runs for what it imports: the plan
// stays the change's own size. A new suite is named here.
var endToEnd = []string{"internal/e2e"}

// change is what a change selects to stress, package folder by folder.
type change struct {
	whole   map[string][]string // the folders whose whole suite runs, with why
	named   map[string][]string // the folders whose changed tests run by name
	removed map[string][]string // tests the change deleted, run by nothing
	code    map[string]bool     // folders whose non-test code changed, for suites
	suites  map[string]string   // suites to run, with the changed package they import
	notes   []string            // what selects nothing, and why
}

// side is a change's base or head: its files and its packages.
type side struct {
	tree tree
	pkgs *packages
}

// changed works out what the change from base to head selects. paths are
// the changed files; module is go.mod's module path, to read the
// suites' imports.
func changed(base, head side, paths []string, module string, suites []string) change {
	c := change{
		whole: map[string][]string{}, named: map[string][]string{}, removed: map[string][]string{},
		code: map[string]bool{}, suites: map[string]string{},
	}
	pathSet := map[string]bool{}
	for _, p := range paths {
		pathSet[p] = true
	}
	testDirs := map[string]bool{}
	for _, p := range paths {
		dir, name := path.Split(p)
		dir = path.Clean(dir)
		if !strings.HasSuffix(name, ".go") || inTestdata(p) {
			c.fixture(head, p)
			continue
		}
		hp, bp := head.pkgs.get(dir), base.pkgs.get(dir)
		inHead, testHead := builds(hp, name)
		inBase, testBase := builds(bp, name)
		switch {
		case !inHead && !inBase:
			c.notes = append(c.notes, p+": not built for "+head.pkgs.ctx.GOOS)
		case !hasTests(hp):
			c.notes = append(c.notes, p+": its package has no tests here")
		case testHead || testBase:
			testDirs[dir] = true
		default:
			c.whole[dir] = append(c.whole[dir], "changed "+name)
			c.code[dir] = true
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(testDirs)) {
		c.tests(base, head, dir, pathSet)
	}
	for _, s := range suites {
		if _, ok := c.whole[s]; ok {
			continue
		}
		pkg := head.pkgs.get(s)
		if !hasTests(pkg) {
			continue
		}
		for _, imp := range slices.Sorted(slices.Values(slices.Concat(pkg.Imports, pkg.TestImports, pkg.XTestImports))) {
			if dir, ok := strings.CutPrefix(imp, module+"/"); ok && c.code[dir] {
				c.suites[s] = dir
				break
			}
		}
	}
	return c
}

// inTestdata says whether p is in a testdata folder, which go build
// skips and tests read.
func inTestdata(p string) bool {
	return slices.Contains(strings.Split(path.Dir(p), "/"), "testdata")
}

// fixture places a file that isn't a package's Go code: under a testdata
// folder or embedded, it selects the package whose folder holds it.
func (c *change) fixture(head side, p string) {
	for dir := path.Dir(p); ; dir = path.Dir(dir) {
		pkg := head.pkgs.get(dir)
		if pkg != nil {
			name := strings.TrimPrefix(p, dir+"/")
			embed, testEmbed := embeds(pkg, name)
			switch {
			case !inTestdata(name) && !embed && !testEmbed:
			case !hasTests(pkg):
				c.notes = append(c.notes, p+": its package has no tests here")
			case inTestdata(name) || testEmbed:
				c.whole[dir] = append(c.whole[dir], "changed "+name)
			case embed:
				c.whole[dir] = append(c.whole[dir], "changed "+name)
				c.code[dir] = true
			}
			return
		}
		if dir == "." || dir == "/" {
			if p == "go.mod" || p == "go.sum" {
				c.notes = append(c.notes, p+": a dependency's importers aren't planned (make stress-all runs them)")
			}
			return
		}
	}
}

// embeds says whether a package embeds name, a path under its folder, in
// its code or its tests.
func embeds(pkg *build.Package, name string) (code, test bool) {
	match := func(patterns []string) bool {
		for _, pat := range patterns {
			pat = strings.TrimPrefix(pat, "all:")
			if ok, _ := path.Match(pat, name); ok || name == pat || strings.HasPrefix(name, strings.TrimSuffix(pat, "/")+"/") {
				return true
			}
		}
		return false
	}
	return match(pkg.EmbedPatterns), match(pkg.TestEmbedPatterns) || match(pkg.XTestEmbedPatterns)
}

// tests compares a folder's test declarations at both sides. A test file
// the change didn't touch is read once, from the head: it is the same
// at the base.
func (c *change) tests(base, head side, dir string, changed map[string]bool) {
	read := func(s side, other tree, pkg *build.Package) (decls, error) {
		d := decls{}
		if pkg == nil {
			return d, nil
		}
		for _, name := range slices.Concat(pkg.TestGoFiles, pkg.XTestGoFiles) {
			p := path.Join(dir, name)
			t := s.tree
			if !changed[p] {
				t = other
			}
			src, err := t.read(p)
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", p, err)
			}
			if err := d.add(name, src); err != nil {
				return nil, err
			}
		}
		return d, nil
	}
	whole := func(why string) {
		c.whole[dir] = append(c.whole[dir], why)
	}
	h, err := read(head, head.tree, head.pkgs.get(dir))
	if err != nil {
		whole(err.Error())
		return
	}
	b, err := read(base, head.tree, base.pkgs.get(dir))
	if err != nil {
		whole(err.Error())
		return
	}
	d := diff(b, h)
	for _, helper := range d.helpers {
		whole("changed " + helper)
	}
	c.named[dir] = d.named
	c.removed[dir] = d.removed
	if len(d.named)+len(d.helpers) == 0 {
		note := dir + ": its tests changed only in comments, imports or spacing"
		if len(d.removed) > 0 {
			note = dir + ": removed " + strings.Join(d.removed, ", ") + ", nothing else to run"
		}
		c.notes = append(c.notes, note)
	}
}

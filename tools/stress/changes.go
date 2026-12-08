package main

import (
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
	whole  map[string][]string // the folders whose whole suite runs, with why
	named  map[string][]string // the tests the change added or changed, run by name too
	code   map[string]bool     // folders whose non-test code changed, for suites
	suites map[string]string   // suites to run, with the changed package they import
	notes  []string            // what selects nothing, and why
}

// input is a change as git tells it: the head's packages, the folders
// that hold Go files at the head, the changed paths, and the test names
// its diff of test files shows, by file.
type input struct {
	head      *packages
	dirs      []string
	paths     []string
	names     map[string][]string
	untracked map[string]bool // new files git's diff doesn't show: every test in one is new
	module    string          // go.mod's module path, to read imports
	suites    []string
}

// changed works out what a change selects: the whole suite of each
// package a changed Go file, fixture or embedded file is in, and the
// tests the diff names in its own package by name too. A package with no
// tests of its own (a fake, a test kit, generated code) runs the suites
// of the packages that import it.
func changed(in input) change {
	c := change{whole: map[string][]string{}, named: map[string][]string{}, code: map[string]bool{}, suites: map[string]string{}}
	helpers := map[string]bool{}
	for _, p := range in.paths {
		dir, name := path.Split(p)
		dir = path.Clean(dir)
		if !strings.HasSuffix(name, ".go") || inTestdata(p) {
			c.fixture(in.head, p)
			continue
		}
		pkg := in.head.get(dir)
		test := strings.HasSuffix(name, "_test.go")
		_, err := in.head.tree.read(p)
		gone := err != nil
		switch {
		case pkg == nil && gone:
			c.notes = append(c.notes, p+": removed with its package")
		case !gone && !builds(pkg, name):
			c.notes = append(c.notes, p+": not built for "+in.head.ctx.GOOS)
		case !hasTests(pkg):
			// A removed file's package is run as if the file had been
			// built: the head can't say.
			c.code[dir] = true
			helpers[dir] = true
		default:
			c.whole[dir] = append(c.whole[dir], "changed "+name)
			if !test {
				c.code[dir] = true
			} else if !gone {
				c.named[dir] = append(c.named[dir], c.testsNamed(in, p)...)
			}
		}
	}
	for dir, tests := range c.named {
		slices.Sort(tests)
		if c.named[dir] = slices.Compact(tests); len(c.named[dir]) == 0 {
			delete(c.named, dir)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(helpers)) {
		c.importers(in, dir)
	}
	for _, s := range in.suites {
		if _, ok := c.whole[s]; ok {
			continue
		}
		if dir := importsAny(in.head.get(s), in.module, c.code); dir != "" {
			c.suites[s] = dir
		}
	}
	return c
}

// testsNamed are the tests the diff names in the test file p that are
// tests at the head: a hunk's header names the test it starts in before
// the change, which may since be renamed or gone.
func (c *change) testsNamed(in input, p string) []string {
	src, err := in.head.tree.read(p)
	if err != nil {
		return nil
	}
	tests := testFuncs(src)
	if in.untracked[p] {
		return tests
	}
	var named []string
	for _, n := range in.names[p] {
		if slices.Contains(tests, n) {
			named = append(named, n)
		}
	}
	return named
}

// importers selects the whole suite of every package at the head with
// tests that imports dir, a changed package with none of its own.
func (c *change) importers(in input, dir string) {
	var found []string
	for _, d := range in.dirs {
		pkg := in.head.get(d)
		if d == dir || !hasTests(pkg) || importsAny(pkg, in.module, map[string]bool{dir: true}) == "" {
			continue
		}
		c.whole[d] = append(c.whole[d], "imports "+dir)
		found = append(found, d)
	}
	if len(found) == 0 {
		c.notes = append(c.notes, dir+": has no tests here, nor does anything that imports it")
	}
}

// importsAny is the first of dirs that pkg imports in its code or tests,
// or "".
func importsAny(pkg *build.Package, module string, dirs map[string]bool) string {
	if !hasTests(pkg) {
		return ""
	}
	for _, imp := range slices.Sorted(slices.Values(slices.Concat(pkg.Imports, pkg.TestImports, pkg.XTestImports))) {
		if dir, ok := strings.CutPrefix(imp, module+"/"); ok && dirs[dir] {
			return dir
		}
	}
	return ""
}

// inTestdata says whether p is in a testdata folder, which go build
// skips and tests read.
func inTestdata(p string) bool {
	return slices.Contains(strings.Split(path.Dir(p), "/"), "testdata")
}

// fixture places a file that isn't a package's Go code: under a testdata
// folder or embedded, it selects the package whose folder holds it.
func (c *change) fixture(head *packages, p string) {
	for dir := path.Dir(p); ; dir = path.Dir(dir) {
		pkg := head.get(dir)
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

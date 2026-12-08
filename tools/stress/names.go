package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A test function's line as a diff shows it: added, or as a hunk's header,
// the line before the hunk that git takes for the function it is in.
var (
	addedTest = regexp.MustCompile(`^\+func ((?:Test|Fuzz)[\p{L}\p{N}_]*)`)
	hunkTest  = regexp.MustCompile(`^@@ [^@]* @@ func ((?:Test|Fuzz)[\p{L}\p{N}_]*)`)
	hunkSizes = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)
)

// diffNames reads git diff -U0's output for the test functions each file's
// change is in or adds, by the file's path at the head. They are only
// candidates: a header can name a test the change renamed or removed, a
// string can hold a line that looks like a function, and the caller keeps
// those that are tests at the head.
func diffNames(diff string) map[string][]string {
	names := map[string][]string{}
	file := ""
	old, added := 0, 0 // the current hunk's lines still to come
	for line := range strings.SplitSeq(diff, "\n") {
		if old > 0 || added > 0 {
			switch {
			case strings.HasPrefix(line, "-"):
				old--
			case strings.HasPrefix(line, "+"):
				added--
				if m := addedTest.FindStringSubmatch(line); m != nil && file != "" {
					names[file] = append(names[file], m[1])
				}
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file = ""
		case strings.HasPrefix(line, "+++ "):
			file = diffPath(strings.TrimPrefix(line, "+++ "))
		case strings.HasPrefix(line, "@@ "):
			m := hunkSizes.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			old, added = hunkSize(m[1]), hunkSize(m[2])
			if h := hunkTest.FindStringSubmatch(line); h != nil && file != "" {
				names[file] = append(names[file], h[1])
			}
		}
	}
	return names
}

// hunkSize is a hunk header's line count, 1 when it's left out.
func hunkSize(s string) int {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return n
}

// diffPath is a +++ line's path without its b/ prefix, "" for /dev/null;
// git quotes a path with unusual characters.
func diffPath(p string) string {
	if strings.HasPrefix(p, `"`) {
		if u, err := strconv.Unquote(p); err == nil {
			p = u
		}
	}
	rest, ok := strings.CutPrefix(p, "b/")
	if !ok {
		return ""
	}
	return rest
}

// testFuncs are the functions go test runs by name in a test file's
// source: TestX and FuzzX, not TestMain. A file that doesn't parse has
// none: the build says why.
func testFuncs(src []byte) []string {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	var names []string
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name != "TestMain" && isTest(fn.Name.Name) {
			names = append(names, fn.Name.Name)
		}
	}
	return names
}

// isTest says whether go test runs a function of this name as a test:
// Test or Fuzz, alone or followed by anything but a lower-case letter
// (the testing package's rule).
func isTest(name string) bool {
	for _, prefix := range []string{"Test", "Fuzz"} {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		if rest == "" {
			return true
		}
		r, _ := utf8.DecodeRuneInString(rest)
		return !unicode.IsLower(r)
	}
	return false
}

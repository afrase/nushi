package main

import (
	"slices"
	"strings"
	"testing"
)

// A list is read as written, and what is wrong in it is said with its
// line.
func TestParseList(t *testing.T) {
	groups, err := parseList([]byte("# a comment\n\nstop: a stop ends the turn\n  seen: 0123abc fixed one\n" +
		"  a: x/a.go f T.m\n  a: x/a2.go g\n  b: x/b.go f\n  dart: app/x.dart top\n\nfam: one per system\n  seen: ADR 1\n  each: _linux.go _darwin.go\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[0].name != "stop" || len(groups[0].siblings) != 3 || len(groups[0].siblings[0].parts) != 2 ||
		!slices.Equal(groups[0].siblings[0].parts[0].names, []string{"f", "T.m"}) || len(groups[1].each) != 2 {
		t.Errorf("read %+v %+v", groups[0], groups[1])
	}
	for _, bad := range []struct{ list, says string }{
		{"Stop: x\n  seen: y\n  a: a.go\n  b: b.go\n", "lower case"},
		{"s: x\n  a: a.go\n  b: b.go\n", "seen"},
		{"s: x\n  seen: y\n  a: a.go\n", "two siblings"},
		{"s: x\n  seen: y\n  a: a.go\n  b: b.go\ns: z\n  seen: y\n  a: a.go\n  b: b.go\n", "named twice"},
		{"s: x\n  seen: y\n  a: x/*.go f\n  b: b.go\n", "glob"},
		{"s: x\n  seen: y\n  a: a.txt f\n  b: b.go\n", "only in Go"},
		{"s: x\n  seen: y\n  a: ../a.go\n  b: b.go\n", "clean path"},
		{"s: x\n  seen: y\n  a: a.go f-g\n  b: b.go\n", "no declaration"},
		{"s: x\n  seen: y\n  each: linux\n", "file ending"},
		{"  a: a.go\n", "before any group"},
		{"s:\n", "want"},
	} {
		if _, err := parseList([]byte(bad.list)); err == nil || !strings.Contains(err.Error(), bad.says) {
			t.Errorf("%q: got %v, want it to say %q", bad.list, err, bad.says)
		}
	}
}

// A glob matches whole files, never tests, fixtures or generated code;
// a family's files are found by stem.
func TestMatches(t *testing.T) {
	p := part{path: "internal/x/*.go"}
	for file, want := range map[string]bool{
		"internal/x/a.go": true, "internal/x/a_test.go": false, "internal/x/y/a.go": false,
		"internal/x/testdata/a.go": false, "internal/x/a.pb.go": false,
	} {
		if got := p.matches(file); got != want {
			t.Errorf("%s: %v, want %v", file, got, want)
		}
	}
	g := &group{each: []string{"_darwin.go", "_linux.go", "_windows.go"}}
	files := []string{"a/k_darwin.go", "a/k_linux.go", "a/k.go", "a/k_linux_test.go"}
	stem, ok := g.stemOf("a/k_linux.go")
	if !ok || stem != "a/k" {
		t.Fatalf("stem %q %v", stem, ok)
	}
	if s := g.family(stem, files); len(s) != 2 || s[0].label != "darwin" || s[1].label != "linux" {
		t.Errorf("family %+v", s)
	}
	if _, ok := g.stemOf("a/k_linux_test.go"); ok {
		t.Error("a test is in a family")
	}
}

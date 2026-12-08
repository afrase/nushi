package main

import (
	"slices"
	"testing"
)

// A declaration is found by its name: a Go method as Type.method (a
// pointer or generic receiver too), a spec in a grouped declaration, a
// Dart top-level function written over lines, a Makefile rule among
// several targets.
func TestDeclarations(t *testing.T) {
	goSrc := []byte("package p\n\nvar (\n\ta = 1\n\tb, c = 2, 3\n)\n\ntype T[K any] struct{}\n\n" +
		"func (t *T[K]) m() int { return 1 }\n\nfunc m() int { return 2 }\n")
	for name, want := range map[string]bool{"a": true, "c": true, "T": true, "T.m": true, "m": true, "T.n": false, "n": false} {
		if got := goHas(goSrc, name); got != want {
			t.Errorf("Go %s: %v, want %v", name, got, want)
		}
	}
	dartSrc := []byte("import 'x.dart';\n\n/// Kind.\nKind kindOf(String s) => switch (s) {\n  'a' => Kind.a,\n  _ => Kind.b,\n};\n\n" +
		"final pattern = RegExp('x');\n\nclass Box {\n  int size() => 1;\n}\n")
	for name, want := range map[string]bool{"kindOf": true, "pattern": true, "Box": true, "size": false, "import": false} {
		if got := len(dartCode(dartSrc, []string{name})) > 0; got != want {
			t.Errorf("Dart %s: %v, want %v", name, got, want)
		}
	}
	if got := dartCode(dartSrc, []string{"kindOf"}); len(got) != 1 || got[0] != "KindkindOf(Strings)=>switch(s){'a'=>Kind.a,_=>Kind.b,};" {
		t.Errorf("Dart kindOf's code: %q", got)
	}
	mk := []byte("X := 1\n\n# a and b\na b: x\n\tdo a\n\nc:\n\tdo c\n")
	if got := makeCode(mk, []string{"b"}); !slices.Equal(got, []string{"ab:xdoa"}) {
		t.Errorf("Makefile b: %q", got)
	}
	if got := makeCode(mk, []string{"X"}); len(got) != 0 {
		t.Errorf("a variable is a rule: %q", got)
	}
}

// Go code is the same through comments and gofmt, and differs by a
// token, a directive or a cgo preamble.
func TestGoSame(t *testing.T) {
	base := "package p\n\n/*\n#include <a.h>\n*/\nimport \"C\"\n\n//go:embed x\nvar x string\n\nfunc f(a, b int) int {\n\treturn a + b\n}\n"
	for after, same := range map[string]bool{
		"package p\n\n/*\n#include <a.h>\n*/\nimport \"C\"\n\n// x is it.\n//go:embed x\nvar x string\n\n// f adds.\nfunc f(a,\n\tb int) int { return a + b /* sum */ }\n": true,
		"package p\n\n/*\n#include <a.h>\n*/\nimport \"C\"\n\n//go:embed x\nvar x string\n\nfunc f(a, b int) int {\n\treturn a - b\n}\n":                                   false,
		"package p\n\n/*\n#include <a.h>\n*/\nimport \"C\"\n\n//go:embed y\nvar x string\n\nfunc f(a, b int) int {\n\treturn a + b\n}\n":                                   false,
		"package p\n\n/*\n#include <b.h>\n*/\nimport \"C\"\n\n//go:embed x\nvar x string\n\nfunc f(a, b int) int {\n\treturn a + b\n}\n":                                   false,
	} {
		got, ok := goSame([]byte(base), []byte(after), nil)
		if !ok || got != same {
			t.Errorf("same %v (parsed %v), want %v:\n%s", got, ok, same, after)
		}
	}
	if got, ok := goSame([]byte(base), []byte("package p\n\nfunc f(a, b int) int { return a + b }\n"), []string{"f"}); !ok || !got {
		t.Error("f is the same, the rest of the file aside")
	}
	if _, ok := goSame([]byte(base), []byte("package p\nfunc {"), nil); ok {
		t.Error("a file that doesn't parse was read")
	}
}

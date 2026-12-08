package main

import (
	"go/build"
	"io/fs"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// mapTree is a tree in memory: file paths to their text.
type mapTree map[string]string

func (m mapTree) read(name string) ([]byte, error) {
	if s, ok := m[name]; ok {
		return []byte(s), nil
	}
	return nil, fs.ErrNotExist
}

func (m mapTree) list(dir string) ([]fs.FileInfo, error) {
	prefix := dir + "/"
	if dir == "." {
		prefix = ""
	}
	seen := map[string]bool{}
	for p := range m {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		name, _, sub := strings.Cut(rest, "/")
		seen[name] = seen[name] || sub
	}
	if len(seen) == 0 {
		return nil, fs.ErrNotExist
	}
	var infos []fs.FileInfo
	for _, name := range slices.Sorted(maps.Keys(seen)) {
		infos = append(infos, fileInfo{name: name, dir: seen[name]})
	}
	return infos, nil
}

// linux is the build every case is planned for.
func linux() build.Context {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = "linux", "amd64", false
	return ctx
}

const module = "example.com/m"

// base is a small module: a package with code, tests, a helper and a
// fixture, and an end-to-end suite that imports it.
var base = mapTree{
	"go.mod":                "module " + module + "\n",
	"a/a.go":                "package a\n\nfunc A() int { return 1 }\n",
	"a/a_test.go":           "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { if A() != 1 { t.Fatal(1) } }\n\n// TestB is B.\nfunc TestB(t *testing.T) { helper(t) }\n",
	"a/helper_test.go":      "package a\n\nimport \"testing\"\n\nfunc helper(t *testing.T) { t.Helper() }\n",
	"a/a_darwin_test.go":    "package a\n\nimport \"testing\"\n\nfunc TestMac(t *testing.T) {}\n",
	"a/a_linux.go":          "package a\n\nconst onLinux = true\n",
	"a/testdata/in.json":    "{}\n",
	"a/README.md":           "A.\n",
	"b/b.go":                "package b\n",
	"e2e/e2e_test.go":       "package e2e\n\nimport (\n\t\"testing\"\n\n\t\"" + module + "/a\"\n)\n\nfunc TestE2E(t *testing.T) { a.A() }\n",
	"docs/x.md":             "x\n",
	"tagged/t.go":           "package tagged\n",
	"tagged/tagged_test.go": "//go:build darwin\n\npackage tagged\n\nimport \"testing\"\n\nfunc TestTagged(t *testing.T) {}\n",
}

// select1 is what changing base by edits and removals selects.
func select1(t *testing.T, edits map[string]string, removed ...string) change {
	t.Helper()
	head := maps.Clone(base)
	maps.Copy(head, edits)
	for _, r := range removed {
		delete(head, r)
	}
	var paths []string
	for p := range keysOf(base, head) {
		if base[p] != head[p] || !has(base, p) || !has(head, p) {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return changed(side{base, newPackages(base, linux())}, side{head, newPackages(head, linux())}, paths, module, []string{"e2e"})
}

func keysOf(a, b mapTree) map[string]bool {
	k := map[string]bool{}
	for p := range a {
		k[p] = true
	}
	for p := range b {
		k[p] = true
	}
	return k
}

func has(m mapTree, p string) bool {
	_, ok := m[p]
	return ok
}

// selected is a change's selection, short: "a: whole", "a: TestB".
func selected(c change) []string {
	var got []string
	for _, dir := range slices.Sorted(maps.Keys(c.whole)) {
		got = append(got, dir+": whole")
	}
	for _, dir := range slices.Sorted(maps.Keys(c.named)) {
		if _, ok := c.whole[dir]; !ok && len(c.named[dir]) > 0 {
			got = append(got, dir+": "+strings.Join(c.named[dir], ","))
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(c.suites)) {
		got = append(got, dir+": suite over "+c.suites[dir])
	}
	return got
}

func TestWhatAChangeSelects(t *testing.T) {
	aTest := base["a/a_test.go"]
	cases := []struct {
		name    string
		edits   map[string]string
		removed []string
		want    []string
		note    string // a note that must be there
	}{
		{name: "a changed test runs by name",
			edits: map[string]string{"a/a_test.go": strings.Replace(aTest, "helper(t) }", "helper(t); t.Log(2) }", 1)},
			want:  []string{"a: TestB"}},
		{name: "an added test runs by name",
			edits: map[string]string{"a/new_test.go": "package a\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) {}\n"},
			want:  []string{"a: TestNew"}},
		{name: "a test in the external package runs by name",
			edits: map[string]string{"a/x_test.go": "package a_test\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {}\n"},
			want:  []string{"a: TestX"}},
		{name: "a changed helper runs the package",
			edits: map[string]string{"a/helper_test.go": "package a\n\nimport \"testing\"\n\nfunc helper(t *testing.T) { t.Helper(); t.Log(1) }\n"},
			want:  []string{"a: whole"}},
		{name: "a new TestMain runs the package",
			edits: map[string]string{"a/main_test.go": "package a\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { m.Run() }\n"},
			want:  []string{"a: whole"}},
		{name: "changed code runs the package and the suite over it",
			edits: map[string]string{"a/a.go": "package a\n\nfunc A() int { return 2 - 1 }\n"},
			want:  []string{"a: whole", "e2e: suite over a"}},
		{name: "code for this system runs the package",
			edits: map[string]string{"a/a_linux.go": "package a\n\nconst onLinux = 1 == 1\n"},
			want:  []string{"a: whole", "e2e: suite over a"}},
		{name: "a deleted test runs nothing",
			edits: map[string]string{"a/a_test.go": strings.Split(aTest, "// TestB")[0]},
			want:  nil, note: "removed TestB"},
		{name: "a renamed test file runs nothing",
			edits:   map[string]string{"a/renamed_test.go": aTest},
			removed: []string{"a/a_test.go"},
			want:    nil, note: "only in comments"},
		{name: "a renamed file with a changed test runs that test",
			edits:   map[string]string{"a/renamed_test.go": strings.Replace(aTest, "A() != 1", "A() > 1", 1)},
			removed: []string{"a/a_test.go"},
			want:    []string{"a: TestA"}},
		{name: "a comment or spacing runs nothing",
			edits: map[string]string{"a/a_test.go": strings.Replace(aTest, "// TestB is B.", "// TestB is the second.\n", 1)},
			want:  nil, note: "only in comments"},
		{name: "another system's test file runs nothing",
			edits: map[string]string{"a/a_darwin_test.go": "package a\n\nimport \"testing\"\n\nfunc TestMac(t *testing.T) { t.Log(1) }\n"},
			want:  nil, note: "a/a_darwin_test.go: not built for linux"},
		{name: "a build tag for another system runs nothing",
			edits: map[string]string{"tagged/tagged_test.go": strings.Replace(base["tagged/tagged_test.go"], "{}", "{ t.Log(1) }", 1)},
			want:  nil, note: "tagged/tagged_test.go: not built for linux"},
		{name: "a fixture runs its package",
			edits: map[string]string{"a/testdata/in.json": "{\"a\": 1}\n"},
			want:  []string{"a: whole"}},
		{name: "a change touching no Go runs nothing",
			edits: map[string]string{"docs/x.md": "y\n", "a/README.md": "B.\n"},
			want:  nil},
		{name: "go.mod runs nothing, and says so",
			edits: map[string]string{"go.mod": "module " + module + "\n\ngo 1.27\n"},
			want:  nil, note: "go.mod: a dependency's importers aren't planned"},
		{name: "a package with no tests runs nothing",
			edits: map[string]string{"b/b.go": "package b\n\nvar B = 1\n"},
			want:  nil, note: "b/b.go: its package has no tests here"},
		{name: "the suite's own test runs by name, not as a suite",
			edits: map[string]string{"e2e/e2e_test.go": strings.Replace(base["e2e/e2e_test.go"], "a.A() }", "_ = a.A() }", 1)},
			want:  []string{"e2e: TestE2E"}},
		{name: "a test that doesn't parse runs the package",
			edits: map[string]string{"a/a_test.go": aTest + "\nfunc {\n"},
			want:  []string{"a: whole"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := select1(t, tc.edits, tc.removed...)
			if got := selected(c); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("selected %q, want %q (notes %q)", got, tc.want, c.notes)
			}
			if tc.note != "" && !slices.ContainsFunc(c.notes, func(n string) bool { return strings.Contains(n, tc.note) }) {
				t.Errorf("notes %q, want one with %q", c.notes, tc.note)
			}
		})
	}
}

// A changed code file's reason names it; a helper's names it and its file.
func TestWhyAPackageRuns(t *testing.T) {
	c := select1(t, map[string]string{
		"a/a.go":           "package a\n\nfunc A() int { return 2 - 1 }\n",
		"a/helper_test.go": "package a\n\nimport \"testing\"\n\nfunc helper(t *testing.T) {}\n",
	})
	want := []string{"changed a.go", "changed func helper in helper_test.go"}
	if got := c.whole["a"]; !reflect.DeepEqual(got, want) {
		t.Errorf("why = %q, want %q", got, want)
	}
}

func TestIsTest(t *testing.T) {
	for name, want := range map[string]bool{
		"Test": true, "TestA": true, "Test_a": true, "Testing": false, "FuzzX": true, "Example": true,
		"ExampleA_b": true, "Examples": false, "helper": false, "TestMain": true,
	} {
		if got := isTest(name); got != want {
			t.Errorf("isTest(%q) = %v", name, got)
		}
	}
}

func TestEmbeds(t *testing.T) {
	pkg := &build.Package{EmbedPatterns: []string{"web/*", "all:static"}, TestEmbedPatterns: []string{"golden.txt"}}
	for name, want := range map[string][2]bool{
		"web/index.html":      {true, false},
		"static/a/b.css":      {true, false},
		"golden.txt":          {false, true},
		"README.md":           {false, false},
		path.Join("web", "x"): {true, false},
	} {
		code, test := embeds(pkg, name)
		if code != want[0] || test != want[1] {
			t.Errorf("embeds(%q) = %v, %v; want %v", name, code, test, want)
		}
	}
}

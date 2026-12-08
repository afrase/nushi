package main

import (
	"go/build"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// linux is the build every case is planned for, as go test -race builds.
func linux() build.Context {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = "linux", "amd64", false
	ctx.BuildTags = []string{"race"}
	return ctx
}

const module = "example.com/m"

// base is a small module: a package with code, tests, a helper and a
// fixture, a test kit with no tests, and an end-to-end suite that
// imports both.
var base = map[string]string{
	"go.mod":                "module " + module + "\n",
	"a/a.go":                "package a\n\nfunc A() int { return 1 }\n",
	"a/a_test.go":           "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal(1)\n\t}\n}\n\n// TestB is B.\nfunc TestB(t *testing.T) {\n\thelper(t)\n}\n",
	"a/helper_test.go":      "package a\n\nimport \"testing\"\n\nfunc helper(t *testing.T) { t.Helper() }\n",
	"a/a_darwin_test.go":    "package a\n\nimport \"testing\"\n\nfunc TestMac(t *testing.T) {}\n",
	"a/a_linux.go":          "package a\n\nconst onLinux = true\n",
	"a/testdata/in.json":    "{}\n",
	"a/README.md":           "A.\n",
	"b/b.go":                "package b\n",
	"kit/kit.go":            "package kit\n\nfunc Fake() {}\n",
	"e2e/e2e_test.go":       "package e2e\n\nimport (\n\t\"testing\"\n\n\t\"" + module + "/a\"\n\t\"" + module + "/kit\"\n)\n\nfunc TestE2E(t *testing.T) {\n\ta.A()\n\tkit.Fake()\n}\n",
	"docs/x.md":             "x\n",
	"tagged/t.go":           "package tagged\n",
	"tagged/tagged_test.go": "//go:build darwin\n\npackage tagged\n\nimport \"testing\"\n\nfunc TestTagged(t *testing.T) {}\n",
}

// select1 is what changing base by edits and removals selects, read from
// a repository with the two as commits, as -plan -head reads it.
func select1(t *testing.T, edits map[string]string, removed ...string) change {
	t.Helper()
	dir := t.TempDir()
	commit := func(files map[string]string, msg string) {
		testcheck.Git(t, dir, "rm", "-rqf", "--ignore-unmatch", ".")
		for p, text := range files {
			testcheck.Write(t, filepath.Join(dir, filepath.FromSlash(p)), text)
		}
		testcheck.Git(t, dir, "add", "-A")
		testcheck.Git(t, dir, "commit", "-qm", msg, "--allow-empty")
	}
	testcheck.Git(t, dir, "init", "-q")
	commit(base, "base")
	head := maps.Clone(base)
	maps.Copy(head, edits)
	for _, r := range removed {
		delete(head, r)
	}
	commit(head, "head")
	in, _, err := readChange(repo{root: dir}, "HEAD~1", "HEAD")
	testcheck.NoErr(t, err)
	in.head = newPackages(in.head.tree, linux())
	in.module, in.suites = module, []string{"e2e"}
	return changed(in)
}

// selected is a change's selection, short: "a: whole", "a: TestB".
func selected(c change) []string {
	var got []string
	for _, dir := range slices.Sorted(maps.Keys(c.whole)) {
		got = append(got, dir+": whole")
	}
	for _, dir := range slices.Sorted(maps.Keys(c.named)) {
		got = append(got, dir+": "+strings.Join(c.named[dir], ","))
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
		{name: "a changed test runs its package, and itself by name",
			edits: map[string]string{"a/a_test.go": strings.Replace(aTest, "helper(t)\n", "helper(t)\n\tt.Log(2)\n", 1)},
			want:  []string{"a: whole", "a: TestB"}},
		{name: "an added test runs by name",
			edits: map[string]string{"a/new_test.go": "package a\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) {}\n"},
			want:  []string{"a: whole", "a: TestNew"}},
		{name: "a test in the external package runs by name",
			edits: map[string]string{"a/x_test.go": "package a_test\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {}\n"},
			want:  []string{"a: whole", "a: TestX"}},
		{name: "a new test with a changed helper runs by name too",
			edits: map[string]string{
				"a/helper_test.go": "package a\n\nimport \"testing\"\n\nfunc helper(t *testing.T) { t.Helper(); t.Log(1) }\n",
				"a/new_test.go":    "package a\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) { helper(t) }\n",
			},
			want: []string{"a: whole", "a: TestNew"}},
		{name: "a changed helper runs the package",
			edits: map[string]string{"a/helper_test.go": "package a\n\nimport \"testing\"\n\nfunc helper(t *testing.T) { t.Helper(); t.Log(1) }\n"},
			want:  []string{"a: whole"}},
		{name: "a new TestMain runs the package, not by name",
			edits: map[string]string{"a/main_test.go": "package a\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { m.Run() }\n"},
			want:  []string{"a: whole"}},
		{name: "a renamed test runs by its new name",
			edits: map[string]string{"a/a_test.go": strings.Replace(strings.Replace(aTest, "TestA(", "TestAOne(", 1), "t.Fatal(1)", "t.Fatal(2)", 1)},
			want:  []string{"a: whole", "a: TestAOne"}},
		{name: "a test's text in a string isn't a test",
			edits: map[string]string{"a/a_test.go": aTest + "\nconst src = `\nfunc TestFake(t *testing.T) {}\n`\n"},
			want:  []string{"a: whole", "a: TestB"}},
		{name: "changed code runs the package and the suite over it",
			edits: map[string]string{"a/a.go": "package a\n\nfunc A() int { return 2 - 1 }\n"},
			want:  []string{"a: whole", "e2e: suite over a"}},
		{name: "code for this system runs the package",
			edits: map[string]string{"a/a_linux.go": "package a\n\nconst onLinux = 1 == 1\n"},
			want:  []string{"a: whole", "e2e: suite over a"}},
		{name: "a test kit with no tests runs what imports it",
			edits: map[string]string{"kit/kit.go": "package kit\n\nfunc Fake() { _ = 1 }\n"},
			want:  []string{"e2e: whole"}},
		{name: "a deleted test runs the package, and the test before it",
			edits: map[string]string{"a/a_test.go": strings.Split(aTest, "// TestB")[0]},
			want:  []string{"a: whole", "a: TestA"}},
		{name: "a moved test file runs its tests by name",
			edits:   map[string]string{"a/renamed_test.go": aTest},
			removed: []string{"a/a_test.go"},
			want:    []string{"a: whole", "a: TestA,TestB"}},
		{name: "another system's test file runs nothing",
			edits: map[string]string{"a/a_darwin_test.go": "package a\n\nimport \"testing\"\n\nfunc TestMac(t *testing.T) { t.Log(1) }\n"},
			want:  nil, note: "a/a_darwin_test.go: not built for linux"},
		{name: "a build tag for another system runs nothing",
			edits: map[string]string{"tagged/tagged_test.go": strings.Replace(base["tagged/tagged_test.go"], "{}", "{ t.Log(1) }", 1)},
			want:  nil, note: "tagged/tagged_test.go: not built for linux"},
		{name: "a test -race doesn't build runs nothing",
			edits: map[string]string{"a/norace_test.go": "//go:build !race\n\npackage a\n\nimport \"testing\"\n\nfunc TestNoRace(t *testing.T) {}\n"},
			want:  nil, note: "a/norace_test.go: not built for linux"},
		{name: "a fixture runs its package",
			edits: map[string]string{"a/testdata/in.json": "{\"a\": 1}\n"},
			want:  []string{"a: whole"}},
		{name: "a change touching no Go runs nothing",
			edits: map[string]string{"docs/x.md": "y\n", "a/README.md": "B.\n"},
			want:  nil},
		{name: "go.mod runs nothing, and says so",
			edits: map[string]string{"go.mod": "module " + module + "\n\ngo 1.27\n"},
			want:  nil, note: "go.mod: a dependency's importers aren't planned"},
		{name: "a package nothing tests runs nothing, and says so",
			edits: map[string]string{"b/b.go": "package b\n\nvar B = 1\n"},
			want:  nil, note: "b: has no tests here, nor does anything that imports it"},
		{name: "the suite's own test runs by name, not as a suite",
			edits: map[string]string{"e2e/e2e_test.go": strings.Replace(base["e2e/e2e_test.go"], "a.A()", "_ = a.A()", 1)},
			want:  []string{"e2e: whole", "e2e: TestE2E"}},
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

// A changed file's reason names it; an importer's names what it imports.
func TestWhyAPackageRuns(t *testing.T) {
	c := select1(t, map[string]string{
		"a/a.go":     "package a\n\nfunc A() int { return 2 - 1 }\n",
		"kit/kit.go": "package kit\n\nfunc Fake() { _ = 2 }\n",
	})
	for dir, want := range map[string][]string{"a": {"changed a.go"}, "e2e": {"imports kit"}} {
		if got := c.whole[dir]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: why = %q, want %q", dir, got, want)
		}
	}
}

// The diff's test names: added, and from the hunk's header, by the file's
// path at the head; a line in a hunk that looks like a header isn't one.
func TestDiffNames(t *testing.T) {
	diff := `diff --git a/x/x_test.go b/x/x_test.go
index 1..2 100644
--- a/x/x_test.go
+++ b/x/x_test.go
@@ -3 +3 @@ func TestOld(t *testing.T) {
-	a()
+	b()
@@ -9,0 +10,3 @@ func helper() {
+func TestAdded(t *testing.T) {
+++ b/not/a/file.go
+}
diff --git a/y/gone_test.go b/y/gone_test.go
deleted file mode 100644
--- a/y/gone_test.go
+++ /dev/null
@@ -1,2 +0,0 @@
-func TestGone(t *testing.T) {
-}
diff --git "a/z/odd\tname_test.go" "b/z/odd\tname_test.go"
--- "a/z/odd\tname_test.go"
+++ "b/z/odd\tname_test.go"
@@ -1 +1 @@
-func TestZ(t *testing.T) {}
+func TestZ(t *testing.T) { t.Log(1) }
`
	want := map[string][]string{"x/x_test.go": {"TestOld", "TestAdded"}, "z/odd\tname_test.go": {"TestZ"}}
	if got := diffNames(diff); !reflect.DeepEqual(got, want) {
		t.Errorf("names = %q\nwant %q", got, want)
	}
}

func TestTestFuncs(t *testing.T) {
	src := "package a\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {}\nfunc TestA(t *testing.T) {}\nfunc Testing() {}\n" +
		"func FuzzB(f *testing.F) {}\nfunc ExampleA() {}\nfunc (s *x) TestM(t *testing.T) {}\n\nconst s = `\nfunc TestFake(t *testing.T) {}\n`\n"
	if got := testFuncs([]byte(src)); !reflect.DeepEqual(got, []string{"TestA", "FuzzB"}) {
		t.Errorf("tests = %q", got)
	}
}

func TestIsTest(t *testing.T) {
	for name, want := range map[string]bool{
		"Test": true, "TestA": true, "Test_a": true, "Testing": false, "FuzzX": true, "Example": false,
		"helper": false, "TestMain": true,
	} {
		if got := isTest(name); got != want {
			t.Errorf("isTest(%q) = %v", name, got)
		}
	}
}

func TestGoDirs(t *testing.T) {
	got := goDirs([]string{"a/a.go", "a/b.go", "a/testdata/x.go", "_old/o.go", ".hidden/h.go", "main.go", "b/README.md", "c/vendor/v.go", "d/e/e.go"})
	if want := []string{".", "a", "d/e"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dirs = %q, want %q", got, want)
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

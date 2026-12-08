package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// testList is an invented list: two bridges' stop, two Makefile rules,
// and two systems' whole files.
const testList = `stop: a stop ends the turn
  seen: abc123 fixed one bridge only
  one: one/stop.go stop Bridge.cancel
  two: two/stop.go stop
  two: two/turn.go next
lint: lint for another system runs one linter
  seen: def456
  linux: Makefile lint-linux
  windows: Makefile lint-windows
keys: one thing per system
  seen: an ADR
  darwin: sys/k_darwin.go
  linux: sys/k_linux.go
`

// files are the repository the tests start from.
var files = map[string]string{
	listFile: testList,
	"one/stop.go": `package one

// Bridge is one bridge.
type Bridge struct{}

// stop stops.
func stop() int { return 1 }

func (b *Bridge) cancel(seq int) bool { return seq > 0 }

func other() int { return 3 }
`,
	"two/stop.go":      "package two\n\nfunc stop() int { return 1 }\n",
	"two/turn.go":      "package two\n\nfunc next() int { return 2 }\n",
	"two/stop_test.go": "package two\n\nfunc helper() {}\n",
	"Makefile":         "# lint\nlint-linux:\n\tgolangci-lint run\n\nlint-windows:\n\tgolangci-lint run\n\ntest:\n\tgo test\n",
	"sys/k_darwin.go":  "package sys\n\nfunc k() int { return 1 }\n",
	"sys/k_linux.go":   "package sys\n\nfunc k() int { return 1 }\n",
	"app/view.dart":    "int shown(int a) =>\n    a + 1;\n\nint hidden() => 2;\n",
}

// newRepo makes a repository of files with one commit on main, and is in
// it for the test.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testcheck.Git(t, dir, "init", "-q")
	for name, text := range files {
		write(t, dir, name, text)
	}
	commitAll(t, dir, "base")
	testcheck.Git(t, dir, "branch", "base")
	t.Chdir(dir)
	return dir
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir, message string) {
	t.Helper()
	testcheck.Git(t, dir, "add", "-A")
	testcheck.Git(t, dir, "commit", "-q", "--allow-empty", "-m", message)
}

// edit replaces from with to in a file of dir.
func edit(t *testing.T, dir, name, from, to string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(from)) {
		t.Fatalf("%s holds no %q", name, from)
	}
	write(t, dir, name, strings.Replace(string(b), from, to, 1))
}

// twins runs the command on base..HEAD, with its exit code and output.
func twins(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := run(append([]string{"-base", "base"}, args...), &out, &errs)
	return code, out.String() + errs.String()
}

func want(t *testing.T, code, wantCode int, out string, says ...string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("exit %d, want %d:\n%s", code, wantCode, out)
	}
	for _, s := range says {
		if !strings.Contains(out, s) {
			t.Errorf("the output doesn't say %q:\n%s", s, out)
		}
	}
}

func TestOneSiblingWithoutALineFails(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, "one/stop.go", "return seq > 0", "return seq >= 0")
	commitAll(t, dir, "one: cancel the turn at 0")
	code, out := twins(t)
	want(t, code, 1, out,
		"twins: stop: the change touches some copies", "one: one/stop.go (Bridge.cancel) in",
		"two: two/stop.go stop; two/turn.go next", "Twins: stop: <what was done for two, in a few words>", "twins: failed")
}

func TestALineAnswers(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, "one/stop.go", "return 1", "return 4")
	commitAll(t, dir, "one: stop says 4")
	commitAll(t, dir, "docs: say why\n\nTwins: stop: two checked, it already says 4\nCo-Authored-By: someone <x@y>")
	code, out := twins(t, "-summary", filepath.Join(dir, "summary.md"))
	want(t, code, 0, out, "twins: stop: ", "says: two checked, it already says 4", "twins: ok: 2 commits")
	summary, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if err != nil || !strings.Contains(string(summary), "| stop | one | two |") {
		t.Errorf("summary %v:\n%s", err, summary)
	}
}

func TestEverySiblingTouchedPasses(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, "one/stop.go", "return 1", "return 4")
	commitAll(t, dir, "one: 4")
	edit(t, dir, "two/turn.go", "return 2", "return 5")
	commitAll(t, dir, "two: 5")
	code, out := twins(t)
	want(t, code, 0, out, "twins: stop: every sibling touched", "twins: ok")
}

// Comments, spacing and line breaks are no change to the code; nor is
// code outside the declarations named, or a test.
func TestCommentsAndFormatDontCount(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, "one/stop.go", "// stop stops.", "// stop stops the bridge,\n// now said at length.")
	edit(t, dir, "one/stop.go", "func (b *Bridge) cancel(seq int) bool { return seq > 0 }",
		"// cancel cancels.\nfunc (b *Bridge) cancel(seq int) bool {\n\treturn seq > 0 // still\n}")
	edit(t, dir, "one/stop.go", "return 3", "return 33")
	edit(t, dir, "two/stop_test.go", "{}", "{ _ = 1 }")
	edit(t, dir, "Makefile", "test:\n\tgo test", "test:\n\tgo test -race")
	edit(t, dir, "Makefile", "lint-linux:\n\tgolangci-lint run", "lint-linux:\n\t# one linter\n\tgolangci-lint   run")
	edit(t, dir, "app/view.dart", "int hidden() => 2;", "int hidden() => 3;")
	edit(t, dir, "app/view.dart", "int shown(int a) =>\n    a + 1;", "/// Shown.\nint shown(int a) => a + 1;")
	commitAll(t, dir, "comments and other code")
	code, out := twins(t)
	want(t, code, 0, out, "twins: ok: 1 commits from", "0 groups touched")
}

// A build line is a comment that is code.
func TestBuildConstraintCounts(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, "sys/k_linux.go", "package sys", "//go:build linux && amd64\n\npackage sys")
	commitAll(t, dir, "sys: amd64 only")
	code, out := twins(t)
	want(t, code, 1, out, "twins: keys: the change touches", "darwin: sys/k_darwin.go")
}

func TestMakefileRule(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, "Makefile", "lint-linux:\n\tgolangci-lint run", "lint-linux:\n\tgo vet\n\tgolangci-lint run")
	commitAll(t, dir, "lint-linux vets")
	code, out := twins(t)
	want(t, code, 1, out, "twins: lint: the change touches", "windows: Makefile lint-windows")
}

func TestWrongLinesFail(t *testing.T) {
	for line, says := range map[string]string{
		"Twins: stp: two checked, nothing to do": "no group is named stp",
		"Twins: stop: done":                      "in 3 words at least",
		"twins : stop - two checked, nothing":    "not in the form",
	} {
		t.Run(says, func(t *testing.T) {
			dir := newRepo(t)
			edit(t, dir, "one/stop.go", "return seq > 0", "return seq >= 0")
			edit(t, dir, "two/stop.go", "return 1", "return 4")
			commitAll(t, dir, "both\n\n"+line)
			code, out := twins(t)
			want(t, code, 1, out, says)
		})
	}
}

// A file moved whole changes no code; the list moves with it.
func TestRenameKeepsTheCode(t *testing.T) {
	dir := newRepo(t)
	testcheck.Git(t, dir, "mv", "two/turn.go", "two/turns.go")
	edit(t, dir, listFile, "two/turn.go next", "two/turns.go next")
	commitAll(t, dir, "two: a file's name")
	code, out := twins(t)
	want(t, code, 0, out, "twins: ok", "0 groups touched")
}

// A merge is never judged: its own changes need no line, and the
// branch's commits are judged as they are.
func TestMergeIsNotJudged(t *testing.T) {
	dir := newRepo(t)
	testcheck.Git(t, dir, "checkout", "-q", "-b", "side")
	edit(t, dir, "two/stop.go", "return 1", "return 7")
	commitAll(t, dir, "two: 7\n\nTwins: stop: one is fixed on main")
	testcheck.Git(t, dir, "checkout", "-q", "main")
	edit(t, dir, "one/stop.go", "return 3", "return 9")
	commitAll(t, dir, "one: other code")
	testcheck.Git(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	edit(t, dir, "one/stop.go", "return 1", "return 7") // the merge's own change
	commitAll(t, dir, "Merge side")
	code, out := twins(t)
	want(t, code, 0, out, "twins: stop: ", "says: one is fixed on main", "twins: ok: 2 commits")
}

// A sibling's file removed while the list still names it fails: the list
// can't rot.
func TestMemberGoneFails(t *testing.T) {
	dir := newRepo(t)
	testcheck.Git(t, dir, "rm", "-q", "two/turn.go")
	commitAll(t, dir, "two: no next\n\nTwins: stop: one has no next to remove")
	code, out := twins(t)
	want(t, code, 1, out, "names what isn't there: stop: two: two/turn.go is not there", "1 list entries are gone")
	edit(t, dir, "one/stop.go", "func other() int { return 3 }", "")
	edit(t, dir, listFile, "  two: two/turn.go next\n", "")
	edit(t, dir, listFile, "one/stop.go stop Bridge.cancel", "one/stop.go stop Bridge.cancel other")
	commitAll(t, dir, "twins: the list without next")
	code, out = twins(t)
	want(t, code, 1, out, "stop: one: one/stop.go declares no other")
}

// No list at the base or the head: nothing to judge.
func TestNoListPasses(t *testing.T) {
	dir := newRepo(t)
	testcheck.Git(t, dir, "rm", "-q", listFile)
	commitAll(t, dir, "no list")
	testcheck.Git(t, dir, "branch", "-f", "base")
	edit(t, dir, "one/stop.go", "return seq > 0", "return seq >= 0")
	commitAll(t, dir, "one: cancel the turn at 0")
	code, out := twins(t)
	want(t, code, 0, out, "has no tools/twins/twins.txt")
}

// A list edit in the change can't switch the check off for the code it
// changes: what the edit takes out of a group needs a Twins line for
// that group, whether the group stays or goes.
func TestListEditNeedsALine(t *testing.T) {
	for _, c := range []struct {
		name, from, to string
		says           []string
	}{
		{"a part named for other code", "one/stop.go stop Bridge.cancel", "one/stop.go stop other",
			[]string{"one: one/stop.go Bridge.cancel"}},
		{"a sibling gone", "  one: one/stop.go stop Bridge.cancel\n", "  three: two/stop.go stop\n",
			[]string{"twins: stop: the change takes this out", "      one\n"}},
		{"the group gone", strings.SplitAfter(testList, "two/turn.go next\n")[0], "",
			[]string{"twins: stop: the change takes this out", "the group"}},
		{"a whole file narrowed", "darwin: sys/k_darwin.go", "darwin: sys/k_darwin.go k",
			[]string{"twins: keys: the change takes this out", "darwin: sys/k_darwin.go (the whole file)"}},
		{"the list gone", testList, "",
			[]string{"twins: stop: the change takes this out", "twins: lint: the change", "twins: keys: the change"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := newRepo(t)
			edit(t, dir, "one/stop.go", "return seq > 0", "return seq >= 0")
			edit(t, dir, listFile, c.from, c.to)
			commitAll(t, dir, "one: cancel the turn at 0")
			code, out := twins(t)
			want(t, code, 1, out, append(c.says, "Twins: ", "<why it goes, in a few words>", "twins: failed")...)
			commitAll(t, dir, "twins: say why\n\nTwins: stop: two has no cancel, one moved to other\n"+
				"Twins: lint: the linters are one rule now\nTwins: keys: k is the only copy left")
			code, out = twins(t)
			want(t, code, 0, out, "taken out of the list", "says: ", "twins: ok")
		})
	}
}

// A group the change adds and removes again may be named by the commit
// that removes it: the list held it as that commit was made.
func TestGroupAddedAndRemoved(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, listFile, "keys: one thing per system", "extra: a rule kept twice\n  seen: ghi789\n  one: one/stop.go other\n  two: two/stop.go stop\nkeys: one thing per system")
	commitAll(t, dir, "twins: an extra group")
	edit(t, dir, listFile, "extra: a rule kept twice\n  seen: ghi789\n  one: one/stop.go other\n  two: two/stop.go stop\n", "")
	commitAll(t, dir, "twins: no extra group\n\nTwins: extra: merged into one copy since")
	code, out := twins(t)
	want(t, code, 0, out, "twins: ok")
	commitAll(t, dir, "a typo\n\nTwins: extar: merged into one copy since")
	code, out = twins(t)
	want(t, code, 1, out, "no group is named extar")
}

// A base list this tool can't read (the change alters the list's form)
// is said, and the change is still judged by the head's.
func TestUnreadableBaseList(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, listFile, "keys: one thing per system", "a line of the old form\nkeys: one thing per system")
	commitAll(t, dir, "an old list")
	testcheck.Git(t, dir, "branch", "-f", "base")
	edit(t, dir, listFile, "a line of the old form\n", "")
	edit(t, dir, "one/stop.go", "return seq > 0", "return seq >= 0")
	commitAll(t, dir, "one: cancel the turn at 0")
	code, out := twins(t)
	want(t, code, 1, out, "the base's list doesn't read with this tool", "twins: stop: the change touches some copies")
}

// A list that grows, or follows a file the change renamed, takes nothing
// out.
func TestListGrowsOrFollowsARename(t *testing.T) {
	dir := newRepo(t)
	testcheck.Git(t, dir, "mv", "one/stop.go", "one/stops.go")
	edit(t, dir, listFile, "one/stop.go stop Bridge.cancel", "one/stops.go stop Bridge.cancel other")
	edit(t, dir, listFile, "darwin: sys/k_darwin.go", "darwin: sys/k_darwin.go\n  three: app/view.dart shown")
	commitAll(t, dir, "one: a file's name")
	testcheck.Git(t, dir, "mv", "one/stops.go", "one/stopped.go")
	edit(t, dir, listFile, "one/stops.go", "one/stopped.go")
	commitAll(t, dir, "one: another name")
	code, out := twins(t)
	want(t, code, 0, out, "twins: ok", "0 groups touched")
}

// -history judges each commit alone and exits 0.
func TestHistory(t *testing.T) {
	dir := newRepo(t)
	edit(t, dir, "one/stop.go", "return 1", "return 4")
	commitAll(t, dir, "one: 4")
	edit(t, dir, "two/stop.go", "return 1", "return 4")
	commitAll(t, dir, "two: 4")
	code, out := twins(t, "-history", "5")
	want(t, code, 0, out, "would stop", "one: 4", "two: 4", "twins: 2 of 3 commits would stop")
}

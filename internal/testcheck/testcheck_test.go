package testcheck

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// ended is a test that records how Lacks ended it, without ending this one.
type ended struct {
	testing.TB
	fatal, skip string
}

func (e *ended) Helper()                        {}
func (e *ended) Fatalf(format string, a ...any) { e.fatal = fmt.Sprintf(format, a...) }
func (e *ended) Skip(a ...any)                  { e.skip = a[0].(string) }

// Lacks fails in CI and skips elsewhere, saying what was missing.
func TestLacks(t *testing.T) {
	t.Setenv("CI", "true")
	e := &ended{TB: t}
	Lacks(e, "no gio here")
	if e.fatal != "in CI, whose jobs should have it: no gio here" {
		t.Errorf("in CI it failed with %q", e.fatal)
	}
	t.Setenv("CI", "")
	e = &ended{TB: t}
	Lacks(e, "no gio here")
	if e.fatal != "" || e.skip != "no gio here" {
		t.Errorf("outside CI: fatal %q, skip %q", e.fatal, e.skip)
	}
}

// Self's GORACE turns the race detector's exit sleep off and keeps the
// options this program was given.
func TestSelfEndsWithoutTheExitSleep(t *testing.T) {
	for given, want := range map[string]string{
		"":                "GORACE=atexit_sleep_ms=0",
		"halt_on_error=1": "GORACE=halt_on_error=1 atexit_sleep_ms=0",
	} {
		t.Setenv("GORACE", given)
		path, gorace := Self(t)
		if path == "" || gorace != want {
			t.Errorf("GORACE %q: %q, %q", given, path, gorace)
		}
	}
}

// homes names every variable the daemon's code or its tests read for an
// agent's or a CLI's own folder, and nothing else: XDG's own aside, which
// RunInTempHome sets or unsets by name.
func TestHomesAreEveryHomeTheCodeReads(t *testing.T) {
	name := regexp.MustCompile(`"([A-Z][A-Z0-9_]*(?:_HOME|_CONFIG_DIR|_AGENT_DIR|_TMPDIR))"`)
	found := map[string]bool{}
	for _, root := range []string{"../../internal", "../../cmd"} {
		code := os.DirFS(root)
		NoErr(t, fs.WalkDir(code, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				if err == nil && d.IsDir() && d.Name() == "testcheck" {
					return fs.SkipDir // the list itself
				}
				return err
			}
			b, err := fs.ReadFile(code, path)
			if err != nil {
				return err
			}
			for _, m := range name.FindAllStringSubmatch(string(b), -1) {
				if !strings.HasPrefix(m[1], "XDG_") {
					found[m[1]] = true
				}
			}
			return nil
		}))
	}
	if len(found) == 0 {
		t.Fatal("no home variables found")
	}
	for n := range found {
		if !slices.Contains(homes, n) {
			t.Errorf("%s is read but not in homes", n)
		}
	}
	for _, n := range homes {
		if !found[n] {
			t.Errorf("%s is in homes but nothing reads it", n)
		}
	}
}

// The assistant's ~/.nushi is named in one place, its where.go, so
// nothing else reaches the real one, and no code reads the user's home
// folder through os/user, which ignores the HOME a test sets.
func TestOnlyTheAssistantNamesNushisFolder(t *testing.T) {
	nushi := regexp.MustCompile(`"(?:[^"\\\n]|\\.)*\.nushi(?:"|/|\\)`)
	named := false
	for _, root := range []string{"../../internal", "../../cmd"} {
		code := os.DirFS(root)
		NoErr(t, fs.WalkDir(code, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := fs.ReadFile(code, path)
			if err != nil {
				return err
			}
			switch {
			case !nushi.Match(b):
			case path == "features/assistant/where.go":
				named = true
			default:
				t.Errorf("%s/%s names ~/.nushi: only the assistant's where.go may", root, path)
			}
			if strings.Contains(string(b), `"os/user"`) {
				t.Errorf("%s/%s imports os/user", root, path)
			}
			return nil
		}))
	}
	if !named {
		t.Error("where.go doesn't name ~/.nushi: the scan finds nothing")
	}
}

// Git in a test's folder stays there when the tests run with another
// repository's GIT_ variables, as from a hook or rebase --exec: git init
// would set that repository's core.bare, and a commit go to it.
func TestGitLeavesTheCallersRepositoryAlone(t *testing.T) {
	caller, dir := t.TempDir(), t.TempDir()
	Git(t, caller, "init", "-q")
	// Without the maintenance a commit starts, whose lock file comes and goes.
	Git(t, caller, "-c", "maintenance.auto=false", "commit", "-q", "--allow-empty", "-m", "theirs")
	files := func() map[string]string {
		all := map[string]string{}
		in := os.DirFS(caller)
		NoErr(t, fs.WalkDir(in, ".", func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			b, err := fs.ReadFile(in, path)
			all[path] = string(b)
			return err
		}))
		return all
	}
	before := files()

	git := filepath.Join(caller, ".git")
	t.Setenv("GIT_DIR", git)
	t.Setenv("GIT_COMMON_DIR", git)
	t.Setenv("GIT_WORK_TREE", caller)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(git, "index"))
	t.Setenv("GIT_OBJECT_DIRECTORY", filepath.Join(git, "objects"))
	t.Setenv("GIT_AUTHOR_DATE", "2026-01-02T03:04:05Z")
	Git(t, dir, "init", "-q")
	Write(t, filepath.Join(dir, "file"), "ours")
	Git(t, dir, "add", ".")
	Git(t, dir, "commit", "-q", "-m", "ours")

	if after := files(); !maps.Equal(after, before) {
		t.Errorf("the caller's repository changed: it had %q, and has %q",
			slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
	if got := Git(t, dir, "log", "--format=%s %aI", "--name-only"); got != "ours 2026-01-02T03:04:05Z\n\nfile" {
		t.Errorf("the test's repository has %q", got)
	}
}

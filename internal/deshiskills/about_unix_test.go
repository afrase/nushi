//go:build unix

package deshiskills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The line under each group names the places that the library looks in.
func TestAboutNamesTheRoots(t *testing.T) {
	b := newBakery(t)
	deeper := filepath.Join(b.folder, "pages", "rye")
	testcheck.NoErr(t, os.MkdirAll(deeper, 0o700))
	for folder, want := range map[string]string{
		b.folder: "Deshi looks in .agents/skills in this folder.",
		deeper:   "Deshi looks in .agents/skills here and up to the repository root.",
		b.home:   "None in your home folder: the skills there are yours.",
	} {
		about := b.list(folder).About
		if about["project"] != want {
			t.Errorf("%s: the project's line is %q", folder, about["project"])
		}

	}
}

// What a worktree has from the main checkout is said, and a place that can't be read.
func TestAboutAWorktree(t *testing.T) {
	b := newBakery(t)
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(b.folder, ".git")))
	testcheck.Git(t, b.folder, "init", "-q")
	testcheck.Git(t, b.folder, "commit", "-q", "--allow-empty", "-m", "Start")
	tree := filepath.Join(b.home, "bakery-rye")
	testcheck.Git(t, b.folder, "worktree", "add", "-q", tree)
	b.skill("bakery/.agents/skills/label")
	b.want(tree, "shared label in ~/bakery/.agents/skills/label: on")
	about := b.list(tree).About
	if want := "None in this folder. This worktree uses " + b.folder + "/.agents/skills from the main checkout."; about["project"] != want {
		t.Errorf("the project's line is %q", about["project"])
	}

	yours := filepath.Join(b.home, ".agents")
	testcheck.NoErr(t, os.MkdirAll(yours, 0o700))
	testcheck.NoErr(t, os.Symlink(filepath.Join(b.home, "attic"), filepath.Join(yours, "skills")))
	about = b.list(b.folder).About
	if line := about["project"]; !strings.Contains(line, ". Can’t read "+yours+"/skills: ") || !strings.HasSuffix(line, ".") {
		t.Errorf("with a dead link the project's line is %q", line)
	}
}

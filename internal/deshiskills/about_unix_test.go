//go:build unix

package deshiskills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func (b *bakery) checked(folder string) (about map[string]string, all []testcheck.Root) {
	b.t.Helper()
	lib, err := b.Host.Library()
	testcheck.NoErr(b.t, err)
	places, err := lib.SkillPlaces(folder)
	testcheck.NoErr(b.t, err)
	for _, r := range roots(folder, places) {
		words := r.words
		if r.main {
			words = r.Folder
		}
		all = append(all, testcheck.Root{Path: r.Folder, Source: r.source, Words: words})
	}
	return b.list(folder).About, all
}

// The line under each group names the places that the library looks in.
func TestAboutNamesTheRoots(t *testing.T) {
	b := newBakery(t)
	deeper := filepath.Join(b.folder, "pages", "rye")
	testcheck.NoErr(t, os.MkdirAll(deeper, 0o700))
	for folder, want := range map[string]string{
		b.folder: "In this folder only: Claude’s .claude/skills.",
		deeper:   "In this folder: Claude’s .claude/skills here and in the folders above it, up to the repository’s root.",
		b.home:   "None in your home folder: the skills there are yours.",
	} {
		about, all := b.checked(folder)
		testcheck.NamesRoots(t, about, all)
		if about["project"] != want {
			t.Errorf("%s: the project's line is %q", folder, about["project"])
		}
		if want := "In every folder: skills in Claude’s " + filepath.Join(b.home, ".claude", "skills") + "."; about["user"] != want {
			t.Errorf("%s: yours is %q", folder, about["user"])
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
	b.skill("bakery/.claude/skills/label")
	b.skill("bakery-rye/.agents/skills/proof")
	b.want(tree, "project label in ~/bakery/.claude/skills/label: on", "shared proof in ~/bakery-rye/.agents/skills/proof: on")
	about, all := b.checked(tree)
	testcheck.NamesRoots(t, about, all)
	if want := "None in this folder. From the main checkout, as this worktree has none: " + b.folder + "/.claude/skills."; about["project"] != want {
		t.Errorf("the project's line is %q", about["project"])
	}

	yours := filepath.Join(b.home, ".claude")
	testcheck.NoErr(t, os.MkdirAll(yours, 0o700))
	testcheck.NoErr(t, os.Symlink(filepath.Join(b.home, "attic"), filepath.Join(yours, "skills")))
	about, all = b.checked(b.folder)
	testcheck.NamesRoots(t, about, all)
	if line := about["project"]; !strings.Contains(line, ". Can’t read "+yours+"/skills: ") || !strings.HasSuffix(line, ".") {
		t.Errorf("with a dead link the project's line is %q", line)
	}
}

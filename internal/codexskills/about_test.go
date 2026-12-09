package codexskills

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// checked is rs as testcheck.NamesRoots takes them.
func checked(rs []root) []testcheck.Root {
	var out []testcheck.Root
	for _, r := range rs {
		out = append(out, testcheck.Root{Path: r.path, Source: r.source, Words: r.words})
	}
	return out
}

// The line under each group names Codex's roots: your Codex folder (its
// path where CODEX_HOME moves it), its own, and the project's
// .codex/skills up to the repository's root, or the folder's own at that
// root and outside git.
func TestAboutNamesTheRoots(t *testing.T) {
	_, home, top, deeper := setup(t)
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	inGit := "In this folder: .codex/skills here and in the folders above it, up to the repository’s root."
	for _, c := range []struct {
		name, folder, codexHome string
		user, project           string
	}{
		{"in git", deeper, filepath.Join(home, ".codex"), "In every folder: skills in your Codex folder.", inGit},
		{"at the repository's root", top, filepath.Join(home, ".codex"), "In every folder: skills in your Codex folder.",
			"In this folder only: .codex/skills."},
		{"outside git", outside, filepath.Join(home, ".codex"), "In every folder: skills in your Codex folder.",
			"In this folder only: .codex/skills."},
		{"a moved Codex folder", deeper, filepath.Join(home, "elsewhere"),
			"In every folder: skills in " + filepath.Join(home, "elsewhere", "skills") + ".", inGit},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CODEX_HOME", c.codexHome)
			got := about(c.folder)
			if got["user"] != c.user || got["project"] != c.project || got["system"] != "Installed with Codex, which puts them back." {
				t.Errorf("about: %q", got)
			}
			testcheck.NamesRoots(t, got, checked(places(c.folder)))
			if l, _ := (Codex{}).List(context.Background(), c.folder); !maps.Equal(l.About, got) {
				t.Errorf("List's about %q", l.About)
			}
		})
	}
}

// A project's linked .codex isn't listed (ADR 0052), but Codex reads it,
// so the line still names it.
func TestAboutNamesALinkedRoot(t *testing.T) {
	setup(t)
	folder, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Link(t, t.TempDir(), filepath.Join(folder, ".codex"))
	if slices.ContainsFunc(roots(folder), func(r root) bool { return r.source == "project" }) {
		t.Fatal("a linked root listed")
	}
	got := about(folder)
	if got["project"] != "In this folder only: .codex/skills." {
		t.Errorf("project %q", got["project"])
	}
	testcheck.NamesRoots(t, got, checked(places(folder)))
}

package antigravityskills

import (
	"context"
	"maps"
	"os"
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

// The line under each group names agy's roots: yours in ~/.gemini in the
// order agy reads them, its own, and the project's places up to the
// repository's root, or the folder's own outside git.
func TestAboutNamesTheRoots(t *testing.T) {
	home, top, sub := setup(t)
	loose := filepath.Join(home, "notes")
	testcheck.NoErr(t, os.MkdirAll(loose, 0o700))
	user := "In every folder: skills in " + filepath.Join(home, ".gemini") +
		"’s config/skills, antigravity-cli/skills, skills and antigravity/skills."
	for _, c := range []struct{ name, folder, project string }{
		{"in git", sub, "In this folder: .agent/skills, _agents/skills and _agent/skills, here and in the folders above it, " +
			"up to the repository’s root."},
		{"at the repository's root", top, "In this folder: .agent/skills, _agents/skills and _agent/skills, here and in the " +
			"folders above it, up to the repository’s root."},
		{"outside git", loose, "In this folder only: .agent/skills, _agents/skills and _agent/skills."},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := about(c.folder)
			if got["user"] != user || got["project"] != c.project || got["system"] != "Bundled with Antigravity, which puts them back." {
				t.Errorf("about: %q", got)
			}
			testcheck.NamesRoots(t, got, checked(places(c.folder)))
			if l, _ := (Antigravity{}).List(context.Background(), c.folder); !maps.Equal(l.About, got) {
				t.Errorf("List's about %q", l.About)
			}
		})
	}
}

// A project's linked .agent isn't listed (ADR 0052), but agy reads it, so
// the line still names it.
func TestAboutNamesALinkedRoot(t *testing.T) {
	home, _, _ := setup(t)
	folder := filepath.Join(home, "notes")
	testcheck.Link(t, t.TempDir(), filepath.Join(folder, ".agent"))
	if slices.ContainsFunc(roots(folder), func(r root) bool { return r.path == filepath.Join(folder, ".agent", "skills") }) {
		t.Fatal("a linked root listed")
	}
	got := about(folder)
	if want := "In this folder only: .agent/skills, _agents/skills and _agent/skills."; got["project"] != want {
		t.Errorf("project %q", got["project"])
	}
	testcheck.NamesRoots(t, got, checked(places(folder)))
}

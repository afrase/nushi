package testcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Root is a skills reader's root as NamesRoots checks it: its folder, its
// source, and how the reader's About names it.
type Root struct{ Path, Source, Words string }

// NamesRoots fails t unless about (a skills reader's model.Skills.About)
// names each of roots by its words in its source's line, but the shared
// ones (whose group has a line of its own), and has a line only for a
// source some root has, or the project's, which says when there's none.
// A root added without words fails it.
func NamesRoots(t *testing.T, about map[string]string, roots []Root) {
	t.Helper()
	has := map[string]bool{"project": true}
	for _, r := range roots {
		if r.Source == "shared" {
			continue
		}
		has[r.Source] = true
		if r.Words == "" || !strings.Contains(about[r.Source], r.Words) {
			t.Errorf("%s root %s: %q doesn't name it (%q)", r.Source, r.Path, about[r.Source], r.Words)
		}
	}
	for source, line := range about {
		if !has[source] {
			t.Errorf("a line for %s, which no root has: %q", source, line)
		}
	}
}

// Link makes link, and the folders above it, a symlink to target: a
// project's linked skills folder, which a reader doesn't list but its
// About still names.
func Link(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

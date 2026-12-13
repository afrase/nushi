package gitstore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func TestRestoreTreeAfterTheTreeWasRemoved(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	ctx := t.Context()
	first := committed(t, s, tree, "Start", map[string]string{
		"SOUL.md": "# About me\n", "MEMORY.md": "# Memory\n\nMika likes tea.\n", "schedules/dream.md": "when: daily 03:00\n",
	})
	second := committed(t, s, tree, "Dream", map[string]string{"MEMORY.md": "# Memory\n\nMika likes green tea.\n"})
	testcheck.NoErr(t, os.RemoveAll(tree))

	testcheck.NoErr(t, s.RestoreTree(ctx, first))
	for name, want := range map[string]string{
		"SOUL.md": "# About me\n", "MEMORY.md": "# Memory\n\nMika likes tea.\n", "schedules/dream.md": "when: daily 03:00\n",
	} {
		if got, err := os.ReadFile(filepath.Join(tree, name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	if hash, _, _ := s.Head(ctx); hash != second {
		t.Fatalf("RestoreTree moved HEAD to %q; want %q", hash, second)
	}
	if _, changed := commit(t, s, "Home put back"); !changed {
		t.Fatal("going back to an older commit recorded nothing")
	}
	noneRan(t, marker)
}

func TestRestoreTreeLeavesOtherFiles(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	first := committed(t, s, tree, "Start", map[string]string{"SOUL.md": "# About me\n"})
	committed(t, s, tree, "Dream", map[string]string{"TODO.md": "# To do\n", "SOUL.md": "# About me\n\nLikes tea.\n"})
	testcheck.Write(t, filepath.Join(tree, "draft.md"), "not committed\n")

	testcheck.NoErr(t, s.RestoreTree(t.Context(), first))
	for name, want := range map[string]string{"SOUL.md": "# About me\n", "TODO.md": "# To do\n", "draft.md": "not committed\n"} {
		if got, err := os.ReadFile(filepath.Join(tree, name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	if err := s.RestoreTree(t.Context(), "--output=x"); err == nil {
		t.Fatal("RestoreTree took an option for a commit")
	}
	noneRan(t, marker)
}

func TestDeleted(t *testing.T) {
	needGit(t)
	data, _ := hostile(t)
	s, _, tree := open(t, data)
	ctx := t.Context()
	check := func(when string, wantDeleted, wantTracked int) {
		t.Helper()
		deleted, tracked, err := s.Deleted(ctx)
		testcheck.NoErr(t, err)
		if deleted != wantDeleted || tracked != wantTracked {
			t.Fatalf("%s: Deleted = %d of %d; want %d of %d", when, deleted, tracked, wantDeleted, wantTracked)
		}
	}
	check("no commit yet", 0, 0)
	committed(t, s, tree, "Start", map[string]string{
		"SOUL.md": "# About me\n", "MEMORY.md": "# Memory\n", "chat/2026-12-13.md": "Ben: hi\n",
	})
	testcheck.Write(t, filepath.Join(tree, "draft.md"), "not committed\n")
	check("nothing removed", 0, 3)
	testcheck.NoErr(t, os.Remove(filepath.Join(tree, "MEMORY.md")))
	check("one removed", 1, 3)
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(tree, "chat")))
	check("a folder removed", 2, 3)
	testcheck.NoErr(t, os.RemoveAll(tree))
	check("the tree removed", 3, 3)
	testcheck.NoErr(t, os.MkdirAll(tree, 0o700))
	check("the tree made again, empty", 3, 3)
}

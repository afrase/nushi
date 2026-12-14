package gitstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// The assistant's home moved to another folder (ADR 0168's amendment of
// 2026-12-14), copied: the store opened on the new tree
// names it in its config, and the copy commits nothing, its index's
// stale stat data aside. The history before stays.
func TestAMovedTreeIsFollowedAndCommitsNothing(t *testing.T) {
	needGit(t)
	data := t.TempDir()
	s, gitDir, tree := open(t, data)
	testcheck.Write(t, filepath.Join(tree, "MEMORY.md"), "# Memory\n\n- The kettle whistles.\n")
	testcheck.Write(t, filepath.Join(tree, "chat", "2026-12-13.md"), "## 09:00 You\n\nTea?\n")
	head, _ := commit(t, s, "Start")

	moved := filepath.Join(t.TempDir(), "assistant")
	testcheck.NoErr(t, os.CopyFS(moved, os.DirFS(tree)))
	testcheck.NoErr(t, os.RemoveAll(tree))
	s, err := Open(t.Context(), gitDir, moved, []string{"/AGENTS.md", "/CLAUDE.md", "/.claude/"})
	testcheck.NoErr(t, err)
	resolved, err := filepath.EvalSymlinks(moved)
	testcheck.NoErr(t, err)
	if got := strings.TrimSpace(testcheck.Git(t, moved, "--git-dir="+gitDir, "config", "core.worktree")); got != moved && got != resolved {
		t.Errorf("core.worktree = %q, want %q", got, moved)
	}
	if hash, changed := commit(t, s, "After the move"); changed || hash != head {
		t.Errorf("the copy committed: %s %v", hash, changed)
	}
	if _, err := os.Lstat(tree); err == nil {
		t.Error("the old tree was made again")
	}
}

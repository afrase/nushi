package gitstore

import (
	"crypto/sha1" //nolint:gosec // git's object names, not a secret
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// blobName is the name git gives a file holding content.
func blobName(content string) string {
	sum := sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(content), content)) //nolint:gosec // git's object names
	return hex.EncodeToString(sum[:])
}

func TestCommitPacksBeforeItReturns(t *testing.T) {
	needGit(t)
	s, gitDir, tree := open(t, t.TempDir())
	// gc --auto guesses the loose objects from objects/17 alone: with
	// gc.auto 1 it packs once that folder holds two.
	inStore(t, gitDir, tree, "config", "gc.auto", "1")
	n := 0
	for i := 0; n < 2; i++ {
		content := fmt.Sprintf("loaf %d\n", i)
		if strings.HasPrefix(blobName(content), "17") {
			testcheck.Write(t, filepath.Join(tree, fmt.Sprintf("bread%d.md", i)), content)
			n++
		}
	}
	commit(t, s, "Bakery")

	// The packing ran inside the commit, not in a git left running after
	// it: its loose objects are gone as Commit returns.
	if _, err := os.Stat(filepath.Join(gitDir, "objects", "17")); !errors.Is(err, fs.ErrNotExist) {
		entries, _ := os.ReadDir(filepath.Join(gitDir, "objects", "17"))
		t.Fatalf("objects/17 holds %d loose objects after Commit (%v)", len(entries), err)
	}
	packs, err := filepath.Glob(filepath.Join(gitDir, "objects", "pack", "*.pack"))
	testcheck.NoErr(t, err)
	if len(packs) == 0 {
		t.Fatal("no pack after Commit")
	}
	// git's own maintenance, detached after each commit, is off.
	if got, err := s.read(t.Context(), "config", "--get", "maintenance.auto"); err != nil || strings.TrimSpace(string(got)) != "false" {
		t.Fatalf("the store's maintenance.auto is %q (%v), want false", got, err)
	}
}

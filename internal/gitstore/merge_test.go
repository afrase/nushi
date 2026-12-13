package gitstore

import (
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func TestMergeFile(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, _ := open(t, data)
	ctx := t.Context()
	base := "# Memory\n\nMika likes tea.\nBen walks at noon.\nCai moved to Atlas.\n"

	// Undo's shape: the dream's change (base to theirs) taken back while
	// a later line was added on disk (ours).
	ours := base + "Dana starts Monday.\n"
	theirs := "# Memory\n\nMika likes green tea.\nBen walks at noon.\nCai moved to Atlas.\n"
	merged, clean, err := s.MergeFile(ctx, []byte(ours), []byte(base), []byte(theirs))
	testcheck.NoErr(t, err)
	want := "# Memory\n\nMika likes green tea.\nBen walks at noon.\nCai moved to Atlas.\nDana starts Monday.\n"
	if !clean || string(merged) != want {
		t.Fatalf("MergeFile = %q, %v; want %q, clean", merged, clean, want)
	}

	// Both sides changed the same line.
	ours = strings.Replace(base, "Mika likes tea.", "Mika likes coffee.", 1)
	merged, clean, err = s.MergeFile(ctx, []byte(ours), []byte(base), []byte(theirs))
	testcheck.NoErr(t, err)
	if clean || !strings.Contains(string(merged), "<<<<<<< current") || !strings.Contains(string(merged), ">>>>>>> other") ||
		strings.Contains(string(merged), "||||||| base") {
		t.Fatalf("MergeFile of a clash = %q, %v; want git's markers, not clean", merged, clean)
	}

	// A missing side is empty text: the file added since base, taken back.
	merged, clean, err = s.MergeFile(ctx, []byte("Dana starts Monday.\n"), []byte("Dana starts Monday.\n"), nil)
	testcheck.NoErr(t, err)
	if !clean || len(merged) != 0 {
		t.Fatalf("MergeFile to nothing = %q, %v", merged, clean)
	}

	if _, _, err := s.MergeFile(ctx, []byte("\x00\x01"), []byte("a\n"), []byte("b\n")); err == nil {
		t.Fatal("MergeFile merged binary text")
	}
	noneRan(t, marker)
}

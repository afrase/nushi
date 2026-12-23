//go:build unix

package filesave

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func TestSaveKeepsTheMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "run.sh")
	testcheck.Write(t, path, "echo\n")
	testcheck.NoErr(t, os.Chmod(path, 0o751))
	var s Saver
	if _, err := s.Save(filepath.Join(dir, "run.sh"), []byte("echo hi\n"), Sum([]byte("echo\n")), false); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	testcheck.NoErr(t, err)
	if fi.Mode().Perm() != 0o751 {
		t.Errorf("mode %v, want 0751", fi.Mode().Perm())
	}
}

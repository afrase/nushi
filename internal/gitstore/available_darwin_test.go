package gitstore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// fakes puts a git and an xcode-select in a folder of their own, PATH
// only that folder: git notes each run in ran, xcode-select exits with
// status.
func fakes(t *testing.T, status string) (git, xcodeSelect, ran string) {
	t.Helper()
	dir := t.TempDir()
	git, xcodeSelect, ran = filepath.Join(dir, "git"), filepath.Join(dir, "xcode-select"), filepath.Join(dir, "ran")
	testcheck.Write(t, git, "#!/bin/sh\necho \"$@\" >> '"+ran+"'\n")
	testcheck.Write(t, xcodeSelect, "#!/bin/sh\nexit "+status+"\n")
	for _, path := range []string{git, xcodeSelect} {
		testcheck.NoErr(t, os.Chmod(path, 0o700))
	}
	t.Setenv("PATH", dir)
	return git, xcodeSelect, ran
}

func TestAvailableAsksXcodeSelectBeforeTheStub(t *testing.T) {
	git, xcodeSelect, ran := fakes(t, "2")
	if err := available(t.Context(), git, xcodeSelect); !errors.Is(err, ErrNoGit) {
		t.Fatalf("available = %v, want ErrNoGit", err)
	}
	if _, err := os.Stat(ran); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the stub ran, which would open the install dialog: %v", err)
	}

	git, xcodeSelect, ran = fakes(t, "0")
	testcheck.NoErr(t, available(t.Context(), git, xcodeSelect))
	if b, err := os.ReadFile(ran); err != nil || string(b) != "--version\n" {
		t.Fatalf("git ran with %q, %v; want --version", b, err)
	}
}

func TestAvailableSkipsXcodeSelectForAnotherGit(t *testing.T) {
	git, xcodeSelect, ran := fakes(t, "2")
	testcheck.NoErr(t, available(t.Context(), "/usr/bin/git", xcodeSelect))
	if b, err := os.ReadFile(ran); err != nil || string(b) != "--version\n" {
		t.Fatalf("%s ran with %q, %v; want --version", git, b, err)
	}
}

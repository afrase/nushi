package gitstore

import (
	"errors"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func TestAvailableWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := Available(t.Context()); !errors.Is(err, ErrNoGit) {
		t.Fatalf("Available = %v, want ErrNoGit", err)
	}
}

func TestAvailableWithGit(t *testing.T) {
	needGit(t)
	testcheck.NoErr(t, Available(t.Context()))
}

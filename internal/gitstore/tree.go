package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// RestoreTree puts the tree's tracked files back as they were at commit,
// over what is there, making the tree folder first when it is gone (git
// runs in it). Files commit doesn't hold are left as they are, tracked or
// not, and HEAD stays: the next Commit records what changed.
func (s *Store) RestoreTree(ctx context.Context, commit string) error {
	if err := checkRev(commit); err != nil {
		return err
	}
	if err := os.MkdirAll(s.tree, 0o700); err != nil {
		return fmt.Errorf("making the git store's tree: %w", err)
	}
	home, done, err := throwawayHome()
	if err != nil {
		return err
	}
	defer done()
	_, err = s.git(ctx, home, "checkout", "--quiet", "--end-of-options", commit, "--", ".")
	return err
}

// Deleted is how many tracked files are missing from the tree, and how
// many files are tracked. With the tree folder itself gone, every tracked
// file is missing.
func (s *Store) Deleted(ctx context.Context) (deleted, tracked int, err error) {
	home, done, err := throwawayHome()
	if err != nil {
		return 0, 0, err
	}
	defer done()
	if _, err := os.Lstat(s.tree); errors.Is(err, fs.ErrNotExist) {
		out, err := s.run(ctx, home, s.gitDir, "ls-files", "-z")
		if err != nil {
			return 0, 0, err
		}
		n := count(out)
		return n, n, nil
	}
	out, err := s.git(ctx, home, "ls-files", "-z")
	if err != nil {
		return 0, 0, err
	}
	tracked = count(out)
	out, err = s.git(ctx, home, "ls-files", "-z", "--deleted")
	if err != nil {
		return 0, 0, err
	}
	return count(out), tracked, nil
}

// count is how many NUL-ended names out holds.
func count(out []byte) int { return bytes.Count(out, []byte{0}) }

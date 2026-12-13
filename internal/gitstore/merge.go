package gitstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// MergeFile merges three versions of one file as git merge-file does:
// what changed from base to theirs is applied to ours. clean is false
// when the two changed the same lines; merged then holds git's conflict
// markers. Binary text is an error. The three are written to files in
// the call's throwaway home, removed with it, and git runs there.
func (s *Store) MergeFile(ctx context.Context, ours, base, theirs []byte) (merged []byte, clean bool, err error) {
	home, done, err := throwawayHome()
	if err != nil {
		return nil, false, err
	}
	defer done()
	names := []string{"ours", "base", "theirs"}
	for i, data := range [][]byte{ours, base, theirs} {
		if err := os.WriteFile(filepath.Join(home, names[i]), data, 0o600); err != nil {
			return nil, false, fmt.Errorf("writing a file to merge: %w", err)
		}
	}
	// The labels name the sides in conflict markers instead of the temp
	// files' paths.
	out, err := s.run(ctx, home, home, "merge-file", "-p",
		"-L", "current", "-L", "base", "-L", "other", "--", names[0], names[1], names[2])
	// merge-file exits with its conflicts' count, at most 127, and with a
	// negative status (255) when it can't merge at all.
	if exit, ok := errors.AsType[*exitError](err); ok && exit.code > 0 && exit.code < 128 {
		return out, false, nil
	} else if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The store's reads run git in the store's folder, not the tree, so they
// work while the tree is gone (the home deleted, and the store asked for
// its last copy). Each passes its revisions after --end-of-options and its
// paths as :(literal) pathspecs, so a path or a revision is never read as
// an option or as pathspec magic.

// Head is the commit HEAD names and when it was committed: "" and the
// zero time for a store with no commit yet.
func (s *Store) Head(ctx context.Context) (hash string, when time.Time, err error) {
	out, err := s.read(ctx, "rev-list", "--ignore-missing", "-n", "1", "--timestamp", "--end-of-options", "HEAD")
	if err != nil {
		return "", time.Time{}, err
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return "", time.Time{}, nil
	}
	stamp, hash, ok := strings.Cut(line, " ")
	secs, perr := strconv.ParseInt(stamp, 10, 64)
	if !ok || perr != nil {
		return "", time.Time{}, fmt.Errorf("git rev-list: unexpected output %q", line)
	}
	return hash, time.Unix(secs, 0), nil
}

// When is when commit was committed: the time of a commit Log gave, as
// Head gives HEAD's. An unknown commit is an error.
func (s *Store) When(ctx context.Context, commit string) (time.Time, error) {
	if err := checkRev(commit); err != nil {
		return time.Time{}, err
	}
	out, err := s.read(ctx, "rev-list", "-n", "1", "--timestamp", "--end-of-options", commit)
	if err != nil {
		return time.Time{}, err
	}
	line := strings.TrimSpace(string(out))
	stamp, _, ok := strings.Cut(line, " ")
	secs, perr := strconv.ParseInt(stamp, 10, 64)
	if !ok || perr != nil {
		return time.Time{}, fmt.Errorf("git rev-list: unexpected output %q", line)
	}
	return time.Unix(secs, 0), nil
}

// Show is the file at path (slash-separated, from the tree's root) as it
// was at commit; ok is false when commit holds no file there (a folder
// there is no file either). An unknown commit is an error.
func (s *Store) Show(ctx context.Context, commit, path string) (data []byte, ok bool, err error) {
	if err := checkRev(commit); err != nil {
		return nil, false, err
	}
	if path == "" {
		return nil, false, errors.New("git store: no path to show")
	}
	out, err := s.read(ctx, "ls-tree", "-z", "--full-tree", "--end-of-options", commit, "--", literal(path))
	if err != nil {
		return nil, false, err
	}
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		// <mode> SP <type> SP <object> TAB <path>
		meta, name, found := bytes.Cut(entry, []byte{'\t'})
		fields := strings.Fields(string(meta))
		if !found || string(name) != path || len(fields) != 3 {
			continue
		}
		if fields[1] != "blob" {
			return nil, false, nil
		}
		data, err := s.read(ctx, "cat-file", "blob", fields[2])
		if err != nil {
			return nil, false, err
		}
		return data, true, nil
	}
	return nil, false, nil
}

// Log is the commits that changed path, newest first, at most limit of
// them (every one when limit is 0 or less); path "" is every commit. A store with
// no commit yet has none.
func (s *Store) Log(ctx context.Context, path string, limit int) ([]string, error) {
	args := []string{"rev-list", "--ignore-missing"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	args = append(args, "--end-of-options", "HEAD")
	if path != "" {
		args = append(args, "--", literal(path))
	}
	out, err := s.read(ctx, args...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}

// Change is one file a diff changed: its path, the lines it added and
// removed, at most the cap Changes was given between them, in the order
// the diff has them, and More, how many more lines it added or removed
// past the cap. A binary file has no lines and More 0.
type Change struct {
	Path           string
	Added, Removed []string
	More           int
}

// Changes is every file that differs between the commits from and to,
// by path, with at most maxLines of each one's added and removed lines
// (none when maxLines is 0 or less, which runs no patch at all). Renames
// are a removal and an addition; no textconv or external diff runs.
func (s *Store) Changes(ctx context.Context, from, to string, maxLines int) ([]Change, error) {
	for _, rev := range []string{from, to} {
		if err := checkRev(rev); err != nil {
			return nil, err
		}
	}
	diff := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames"}
	out, err := s.read(ctx, append(diff, "--numstat", "-z", "--end-of-options", from, to)...)
	if err != nil {
		return nil, err
	}
	changes, totals, err := parseNumstat(out)
	if err != nil {
		return nil, err
	}
	if maxLines <= 0 {
		for i := range changes {
			changes[i].More = totals[i]
		}
		return changes, nil
	}
	patch, err := s.read(ctx, append(diff, "-U0", "--end-of-options", from, to)...)
	if err != nil {
		return nil, err
	}
	if err := fillLines(changes, totals, patch, maxLines); err != nil {
		return nil, err
	}
	return changes, nil
}

// parseNumstat reads diff --numstat -z: each file's added and removed
// counts ("-" for a binary file), a tab, its path and a NUL. totals is
// each file's added and removed lines together.
func parseNumstat(out []byte) (changes []Change, totals []int, err error) {
	for record := range bytes.SplitSeq(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		parts := bytes.SplitN(record, []byte{'\t'}, 3)
		if len(parts) != 3 {
			return nil, nil, fmt.Errorf("git diff: unexpected numstat %q", record)
		}
		total := 0
		if string(parts[0]) != "-" {
			added, aerr := strconv.Atoi(string(parts[0]))
			removed, rerr := strconv.Atoi(string(parts[1]))
			if aerr != nil || rerr != nil {
				return nil, nil, fmt.Errorf("git diff: unexpected numstat %q", record)
			}
			total = added + removed
		}
		changes = append(changes, Change{Path: string(parts[2])})
		totals = append(totals, total)
	}
	return changes, totals, nil
}

// fillLines puts the added and removed lines of a -U0 patch into changes,
// at most maxLines a file. The patch has one section a file, in numstat's
// order, each starting at its "diff --git" line; its paths aren't read
// (git quotes some), numstat's are.
func fillLines(changes []Change, totals []int, patch []byte, maxLines int) error {
	i, inHunk := -1, false
	for line := range bytes.SplitSeq(patch, []byte{'\n'}) {
		switch {
		case bytes.HasPrefix(line, []byte("diff --git ")):
			i, inHunk = i+1, false
			if i >= len(changes) {
				return errors.New("git diff: the patch has more files than its numstat")
			}
		case i < 0:
		case bytes.HasPrefix(line, []byte("@@")):
			inHunk = true
		case !inHunk || len(line) == 0:
		case line[0] == '+' || line[0] == '-':
			c := &changes[i]
			if len(c.Added)+len(c.Removed) >= maxLines {
				continue
			}
			if line[0] == '+' {
				c.Added = append(c.Added, string(line[1:]))
			} else {
				c.Removed = append(c.Removed, string(line[1:]))
			}
		}
	}
	if i != len(changes)-1 {
		return errors.New("git diff: the patch has fewer files than its numstat")
	}
	for i := range changes {
		changes[i].More = max(totals[i]-len(changes[i].Added)-len(changes[i].Removed), 0)
	}
	return nil
}

// Lines is how many lines the tracked text files hold at commit, leaving
// out every file under a path in skip ("chat/" or "chat" is the folder
// and everything in it). Binary files hold none.
func (s *Store) Lines(ctx context.Context, commit string, skip ...string) (int, error) {
	if err := checkRev(commit); err != nil {
		return 0, err
	}
	// -c counts the lines matching the empty pattern: every line, the last
	// one too when it has no newline. -z puts a NUL after each file's name.
	out, err := s.read(ctx, "grep", "-I", "-z", "-c", "-e", "", "--end-of-options", commit)
	if exit, ok := errors.AsType[*exitError](err); ok && exit.code == 1 {
		return 0, nil // no line in any file
	} else if err != nil {
		return 0, err
	}
	// Each file is "<commit>:<path>" NUL "<count>" LF; a path may hold a
	// newline, so the name is read up to its NUL first.
	prefix, rest, total := commit+":", string(out), 0
	for rest != "" {
		name, after, ok := strings.Cut(rest, "\x00")
		count, next, ok2 := strings.Cut(after, "\n")
		n, cerr := strconv.Atoi(count)
		if !ok || !ok2 || cerr != nil || !strings.HasPrefix(name, prefix) {
			return 0, fmt.Errorf("git grep: unexpected output %q", rest)
		}
		if !under(strings.TrimPrefix(name, prefix), skip) {
			total += n
		}
		rest = next
	}
	return total, nil
}

// under says whether path is one of folders or inside one.
func under(path string, folders []string) bool {
	for _, f := range folders {
		f = strings.TrimSuffix(f, "/")
		if f != "" && (path == f || strings.HasPrefix(path, f+"/")) {
			return true
		}
	}
	return false
}

// checkRev refuses a revision git could read as an option, or none.
func checkRev(rev string) error {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return fmt.Errorf("git store: not a commit: %q", rev)
	}
	return nil
}

// literal is path as a pathspec that matches only itself.
func literal(path string) string { return ":(literal)" + path }

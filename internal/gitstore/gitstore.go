// Package gitstore keeps a folder's history in a git store outside it: the
// store's git directory and its work tree are apart, so the folder holds no
// .git and git run inside it finds no repository of the store's. Every git
// call runs with none of the user's git setup: no global or system config,
// hooks, signing, fsmonitor, templates or git variables from the
// environment, and a home of its own. internal/git is not used, because it
// serves the user's repositories and keeps their config on purpose; its
// command's hardening is copied here (the git-hardening twins).
package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/afrase/nushi/internal/atomicfile"
	"github.com/afrase/nushi/internal/procgroup"
)

// The name and email on every commit the store makes: Nushi's own, never
// the user's.
const (
	authorName  = "Nushi"
	authorEmail = "nushi@localhost"
)

// Store is a git store at gitDir whose work tree is tree. Its calls are not
// safe to run at once: the caller holds its own lock around every call.
type Store struct{ gitDir, tree string }

// Open makes the store at gitDir for the folder tree if it is missing (and
// tree too), writes exclude into the store's info/exclude, one pattern a
// line, stops tracking the files it now names, and removes stale locks
// (index.lock, HEAD.lock, the refs'). The caller holds its own lock
// around every call.
func Open(ctx context.Context, gitDir, tree string, exclude []string) (*Store, error) {
	for _, dir := range []string{gitDir, tree} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("making the git store: %w", err)
		}
	}
	s := &Store{gitDir: gitDir, tree: tree}
	if err := clearLocks(gitDir); err != nil {
		return nil, err
	}
	home, done, err := throwawayHome()
	if err != nil {
		return nil, err
	}
	defer done()
	// init on an existing store only adds what is missing, so it also
	// finishes a store a crash left half made. With no template, the store
	// gets no sample hooks or info folder of git's.
	if _, err := s.git(ctx, home, "-c", "init.defaultBranch=main", "init", "--quiet", "--template="); err != nil {
		return nil, err
	}
	info := filepath.Join(gitDir, "info")
	if err := os.MkdirAll(info, 0o700); err != nil {
		return nil, fmt.Errorf("making the git store: %w", err)
	}
	var b strings.Builder
	b.WriteString("# Written by Nushi each time it opens the store.\n")
	for _, pattern := range exclude {
		b.WriteString(pattern + "\n")
	}
	excludes := filepath.Join(info, "exclude")
	if err := atomicfile.Replace(excludes, []byte(b.String()), 0o600); err != nil {
		return nil, fmt.Errorf("writing the git store's excludes: %w", err)
	}
	if err := s.untrack(ctx, home, excludes); err != nil {
		return nil, err
	}
	return s, nil
}

// untrack takes the tracked files the exclude list at excludes names out
// of the index, leaving them in the tree: a file committed before the
// list named it (a beta 1 home's .mcp.json) would otherwise stay tracked
// for good, as git keeps tracking what it already tracks. The next commit
// records them as removed; older commits keep them. Only Nushi's list
// counts, not a .gitignore the agent wrote in the tree.
func (s *Store) untrack(ctx context.Context, home, excludes string) error {
	out, err := s.git(ctx, home, "ls-files", "-z", "--cached", "--ignored", "--exclude-from="+excludes)
	if err != nil {
		return err
	}
	var names []string
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	// update-index reads plain paths, never pathspecs.
	_, err = s.git(ctx, home, append([]string{"update-index", "--force-remove", "--"}, names...)...)
	return err
}

// clearLocks removes the locks a crash in the middle of a commit leaves
// behind: index.lock, which fails every later call that writes the
// index, and HEAD.lock and refs/**/*.lock, taken while the branch moves,
// which fail every later commit. One daemon holds the data folder (ADR
// 0056) and the caller's lock covers every call, so a lock found here is
// always stale.
func clearLocks(gitDir string) error {
	locks := []string{filepath.Join(gitDir, "index.lock"), filepath.Join(gitDir, "HEAD.lock")}
	err := filepath.WalkDir(filepath.Join(gitDir, "refs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), ".lock") {
			locks = append(locks, path)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("looking for the git store's stale locks: %w", err)
	}
	for _, lock := range locks {
		if err := os.Remove(lock); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing the git store's stale lock: %w", err)
		}
	}
	return nil
}

// Commit adds everything in the tree that isn't excluded and commits it
// with msg. hash is the commit HEAD names afterwards: the new one when
// changed, else the one before ("" when the store has none yet).
func (s *Store) Commit(ctx context.Context, msg string) (hash string, changed bool, err error) {
	home, done, err := throwawayHome()
	if err != nil {
		return "", false, err
	}
	defer done()
	if _, err := s.git(ctx, home, "add", "--all"); err != nil {
		return "", false, err
	}
	// --quiet exits 1 when the index differs from HEAD, or from nothing
	// before the first commit.
	_, err = s.git(ctx, home, "diff", "--cached", "--quiet", "--no-ext-diff", "--no-textconv")
	if exit, ok := errors.AsType[*exitError](err); ok && exit.code == 1 {
		changed = true
	} else if err != nil {
		return "", false, err
	}
	if changed {
		if _, err := s.git(ctx, home, "commit", "--quiet", "--no-verify", "--no-gpg-sign", "-m", msg); err != nil {
			return "", false, err
		}
	}
	out, err := s.git(ctx, home, "rev-parse", "--verify", "--quiet", "HEAD")
	if exit, ok := errors.AsType[*exitError](err); ok && exit.code == 1 && !changed {
		return "", false, nil // nothing committed yet
	} else if err != nil {
		return "", false, err
	}
	if changed {
		// gc --auto packs the loose objects once there are many (gc.auto,
		// 6700), here and to its end: the maintenance git starts after a
		// commit runs detached, escapes ctx's kill, outlives the daemon's
		// close and holds the store's maintenance.lock while the next call
		// runs, and its tasks differ between git versions. It runs once
		// the commit's hash is read, so a gc that fails, or that ctx's end
		// cuts, leaves the commit and its hash be: the next one tries
		// again.
		_, _ = s.git(ctx, home, "gc", "--auto", "--quiet")
	}
	return strings.TrimSpace(string(out)), changed, nil
}

// exitError is git ending with a status other than 0: what it said, and
// its status.
type exitError struct {
	what string
	code int
	msg  string
}

func (e *exitError) Error() string { return fmt.Sprintf("git %s: %s", e.what, e.msg) }

// git runs git on the store with args, in the tree, and returns what it
// printed.
func (s *Store) git(ctx context.Context, home string, args ...string) ([]byte, error) {
	return s.run(ctx, home, s.tree, args...)
}

// run runs git on the store with args in the folder dir and returns what
// it printed: on an *exitError too, as git merge-file prints its result
// and exits with its conflicts' count. A read runs in the store's folder,
// so it works while the tree is gone.
func (s *Store) run(ctx context.Context, home, dir string, args ...string) ([]byte, error) {
	cmd := command(ctx, s.gitDir, s.tree, home, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && ctx.Err() == nil {
			return stdout.Bytes(), &exitError{what: subcommand(args), code: exit.ExitCode(), msg: strings.TrimSpace(stderr.String())}
		}
		return nil, fmt.Errorf("git %s: %w", subcommand(args), errors.Join(ctx.Err(), err))
	}
	return stdout.Bytes(), nil
}

// read runs git on the store with args in the store's folder, with a
// throwaway home of its own, and returns what it printed.
func (s *Store) read(ctx context.Context, args ...string) ([]byte, error) {
	home, done, err := throwawayHome()
	if err != nil {
		return nil, err
	}
	defer done()
	return s.run(ctx, home, s.gitDir, args...)
}

// subcommand is the git subcommand args run, past their -c settings.
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" {
			i++
			continue
		}
		return args[i]
	}
	return ""
}

// command is git run on the store at gitDir with the work tree tree, in
// tree, as internal/git's command hardens it and more: the environment's
// git variables dropped (a GIT_CONFIG_PARAMETERS, GIT_INDEX_FILE or
// GIT_AUTHOR_NAME the daemon inherited would reach in), no global or
// system config, home and XDG_CONFIG_HOME a throwaway folder (no
// excludesFile, attributes or credentials of the user's), hooks, signing,
// fsmonitor and lazy fetching off, git's messages in English, no optional
// locks, git's automatic maintenance off (Commit packs the store itself),
// what it writes synced to disk, and Nushi's own name on commits. It is killed with what it started when
// ctx ends.
func command(ctx context.Context, gitDir, tree, home string, args ...string) *exec.Cmd {
	global := []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false",
		"-c", "commit.gpgsign=false", "-c", "log.showSignature=false",
		"-c", "maintenance.auto=false", "-c", "gc.autoDetach=false"}
	if atomicfile.Durable() {
		// What a call writes is on disk when it returns, as the home's
		// files are: git's default syncs no loose object, ref or index
		// (and on macOS only writes the rest out), so a power cut could
		// leave an empty ref or index that fails every later commit. batch
		// flushes the disk once for a call's objects; refs and the index
		// each get a full fsync.
		global = append(global, "-c", "core.fsync=all", "-c", "core.fsyncMethod=batch")
	}
	cmd := exec.CommandContext(ctx, "git", append(global, args...)...) //nolint:gosec // the store's own calls, words of ours
	cmd.Dir = tree
	cmd.Env = append(withoutGitVariables(os.Environ()),
		"GIT_DIR="+gitDir, "GIT_WORK_TREE="+tree,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=0",
		"HOME="+home, "XDG_CONFIG_HOME="+home,
		"LC_ALL=", "LANGUAGE=", "LC_MESSAGES=C",
		"GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1",
		"GIT_AUTHOR_NAME="+authorName, "GIT_AUTHOR_EMAIL="+authorEmail,
		"GIT_COMMITTER_NAME="+authorName, "GIT_COMMITTER_EMAIL="+authorEmail)
	procgroup.Bound(cmd)
	return cmd
}

// withoutGitVariables is env without the variables git reads by the GIT_
// prefix, matched in any case for Windows.
func withoutGitVariables(env []string) []string {
	kept := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(strings.ToUpper(kv), "GIT_") {
			kept = append(kept, kv)
		}
	}
	return kept
}

// throwawayHome makes an empty folder for git's HOME, and done removes it.
func throwawayHome() (home string, done func(), err error) {
	home, err = os.MkdirTemp("", "nushi-gitstore-")
	if err != nil {
		return "", nil, fmt.Errorf("making git's home: %w", err)
	}
	return home, func() { _ = os.RemoveAll(home) }, nil
}

// answers says whether the git at path runs and tells its version.
func answers(ctx context.Context, path string) bool {
	cmd := exec.CommandContext(ctx, path, "--version")
	procgroup.Bound(cmd)
	return cmd.Run() == nil
}

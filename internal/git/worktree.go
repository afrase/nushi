package git

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/openflag"
	"github.com/afrase/nushi/internal/realpath"
)

// Worktrees makes and removes git worktrees.
type Worktrees struct{}

// Add makes a worktree of folder's repository at <repo>/.worktrees/<name>,
// on a new branch (branch, else nushi/<name>) from folder's HEAD, or at
// from (a ref: a remote's branch, which the new branch then tracks, or
// another), and keeps .worktrees/ out of git through the repository's
// info/exclude. It returns the worktree and the folder in it that matches
// folder (the same subfolder). A name already taken (folder or branch, or
// a path taken says is) fails with fs.ErrExist, and a folder the commit
// doesn't have (one git doesn't track) with ErrNotCommitted, both before
// anything is checked out.
func (Worktrees) Add(ctx context.Context, folder, name, branch, from string, taken func(path string) bool) (model.Worktree, string, error) {
	var wt model.Worktree
	repo, err := mainWorktree(ctx, folder)
	if err != nil {
		return wt, "", err
	}
	prefix, err := run(ctx, folder, "rev-parse", "--show-prefix")
	if err != nil {
		return wt, "", err
	}
	sub := strings.TrimSuffix(strings.TrimSpace(string(prefix)), "/")
	top := strings.TrimSuffix(filepath.Clean(folder), "/"+sub)
	if resolved, err := filepath.EvalSymlinks(top); err == nil && resolved == repo {
		repo = top // the folder's spelling: git resolves symlinks
	}
	wt = model.Worktree{Repo: repo, Path: filepath.Join(repo, ".worktrees", name), Branch: cmp.Or(branch, "nushi/"+name)}
	if err := worktreesFolder(repo); err != nil {
		return wt, "", err
	}
	if _, err := os.Lstat(wt.Path); err == nil || taken != nil && taken(wt.Path) {
		return wt, "", fmt.Errorf("%s: %w", wt.Path, fs.ErrExist)
	}
	if hasBranch(ctx, folder, wt.Branch) {
		return wt, "", fmt.Errorf("branch %s: %w", wt.Branch, fs.ErrExist)
	}
	add := []string{"worktree", "add", "-q"}
	if from == "" {
		head, err := verify(ctx, folder, "HEAD")
		if err != nil {
			return wt, "", errors.New("the repository has no commits yet")
		}
		wt.BaseCommit, wt.Base = head, head // detached
		if out, err := run(ctx, folder, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
			wt.Base = strings.TrimSpace(string(out))
		}
		add = append(add, "-b", wt.Branch, wt.Path, wt.BaseCommit)
	} else {
		if !strings.HasPrefix(from, "refs/") {
			return wt, "", fmt.Errorf("%q isn't a ref", from)
		}
		at, err := verify(ctx, folder, from+"^{commit}")
		if err != nil {
			return wt, "", fmt.Errorf("%s isn't in the repository", from)
		}
		// Work is counted from what was fetched: what the branch has past
		// it is what pushing would add.
		wt.BaseCommit, wt.Base = at, from
		if strings.HasPrefix(from, "refs/remotes/") {
			add = append(add, "--track")
		}
		add = append(add, "-b", wt.Branch, wt.Path, from)
	}
	if sub != "" { // a folder of the commit's (a submodule is a commit there, not a folder)
		if out, err := run(ctx, folder, "cat-file", "-t", wt.BaseCommit+":"+sub); err != nil || strings.TrimSpace(string(out)) != "tree" {
			return wt, "", fmt.Errorf("%s: %w", sub, ErrNotCommitted)
		}
	}
	if err := Exclude(ctx, folder, "/.worktrees/"); err != nil {
		return wt, "", err
	}
	if _, err := run(ctx, folder, add...); err != nil {
		return wt, "", err
	}
	return wt, filepath.Join(wt.Path, sub), nil
}

// ErrNotCommitted is a folder a commit doesn't have: one git doesn't track,
// which a worktree made from the commit wouldn't have.
var ErrNotCommitted = errors.New("the folder isn't in the commit")

// worktreesFolder makes <repo>/.worktrees, or checks the one there is a
// folder of the repository's own: a repository could bring a link there
// that sends worktrees anywhere (into ~/.claude/skills, say).
func worktreesFolder(repo string) error {
	dir := filepath.Join(repo, ".worktrees")
	fi, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = os.Mkdir(dir, 0o755) //nolint:gosec // a worktree's folder, as git makes it
	case err == nil && !fi.IsDir(): // a link too: Lstat doesn't follow it
		err = fmt.Errorf("%s is not a folder (a link?): Nushi won't make worktrees through it", dir)
	}
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	top, terr := filepath.EvalSymlinks(repo)
	if err != nil || terr != nil || resolved != filepath.Join(top, ".worktrees") {
		return fmt.Errorf("%s isn't in the repository's own folder", dir)
	}
	return nil
}

// shownChanges is how many of a worktree's changes Inspect keeps by name.
const shownChanges = 8

// Inspect says what removing a worktree and deleting its branch would lose:
// how much, and the first few changes by name.
func (Worktrees) Inspect(ctx context.Context, wt model.Worktree) (model.WorktreeState, error) {
	var st model.WorktreeState
	if _, err := os.Stat(wt.Path); errors.Is(err, fs.ErrNotExist) {
		st.Gone = true
	} else if changes, err := removalEntries(ctx, wt.Path); err != nil {
		return st, err
	} else if ignored, err := run(ctx, wt.Path, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory"); err != nil {
		return st, err
	} else {
		st.Changed, st.Ignored = len(changes), len(split(ignored))
		st.Changes = changes[:min(shownChanges, len(changes))]
	}
	var err error
	if st.Detached, err = detachedCommits(ctx, wt); err != nil && !st.Gone { // gone with its repository, say
		return st, err
	}
	if !hasBranch(ctx, wt.Repo, wt.Branch) {
		st.BranchGone = true
		return st, nil
	}
	st.Commits, err = countCommits(ctx, wt.Repo, "refs/heads/"+wt.Branch, "--not", baseOf(ctx, wt))
	return st, err
}

// detachedCommits counts the commits only a worktree's detached HEAD
// holds, on no branch, remote or tag nor its base (a pull request's is a
// ref none of those cover): git's record of the worktree, HEAD's reflog
// included, goes with it. The record says them for a folder that's gone too.
func detachedCommits(ctx context.Context, wt model.Worktree) (int, error) {
	list, err := worktreeEntries(ctx, wt.Repo)
	if err != nil {
		return 0, err
	}
	// The folder it's in, resolved: its own may be gone.
	at := func(path string) string {
		return filepath.Join(realpath.Of(filepath.Dir(path)), filepath.Base(path))
	}
	for _, e := range list {
		if e.Branch == "" && !e.bare && at(e.Path) == at(wt.Path) {
			return countCommits(ctx, wt.Repo, e.Head, "--not", "--branches", "--remotes", "--tags", baseOf(ctx, wt))
		}
	}
	return 0, nil
}

// countCommits is how many commits git rev-list finds for args.
func countCommits(ctx context.Context, repo string, args ...string) (int, error) {
	out, err := run(ctx, repo, append([]string{"rev-list", "--count"}, args...)...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

// Unmerged counts the commits of a worktree's branch that neither its base
// nor head has, head being a merged pull request's head commit; without
// that commit here, all its base lacks.
func (Worktrees) Unmerged(ctx context.Context, wt model.Worktree, head string) (int, error) {
	if !ObjectID(head) {
		return 0, fmt.Errorf("%q is not a commit", head)
	}
	return countCommits(ctx, wt.Repo, "--ignore-missing", "refs/heads/"+wt.Branch, "--not", baseOf(ctx, wt), head)
}

// baseOf is what a worktree's work is counted from: its base branch, or
// the commit it started from once that branch is gone (merged and
// deleted, say).
func baseOf(ctx context.Context, wt model.Worktree) string {
	if _, err := verify(ctx, wt.Repo, wt.Base+"^{commit}"); err != nil && wt.BaseCommit != "" {
		return wt.BaseCommit
	}
	return wt.Base
}

// Remove removes a worktree (git worktree remove), with force even if it
// has changes. Of a worktree whose folder is gone, git's record of it goes
// (only its: not those of others whose folders are missing too, as prune
// would), unless git has none left.
func (Worktrees) Remove(ctx context.Context, wt model.Worktree, force bool) error {
	_, gone := os.Stat(wt.Path)
	args := []string{"worktree", "remove", wt.Path}
	if force {
		args = append(args, "--force")
	}
	_, err := run(ctx, wt.Repo, args...)
	if errors.Is(gone, fs.ErrNotExist) && err != nil && strings.Contains(err.Error(), "is not a working tree") {
		return nil
	}
	return err
}

// DeleteBranch deletes a worktree's branch, merged or not.
func (Worktrees) DeleteBranch(ctx context.Context, wt model.Worktree) error {
	_, err := run(ctx, wt.Repo, "branch", "-D", "--", wt.Branch)
	return err
}

// BranchUse says who else has a worktree's branch: whether the worktree
// still has it checked out, another worktree has, it tracks a remote's
// branch, or a remote has one of its name (it was pushed), and the names a
// branch can't be renamed to (Taken). It reads only the repository's own
// refs and config, in two runs of git; it asks no remote.
func (Worktrees) BranchUse(ctx context.Context, wt model.Worktree) (model.BranchUse, error) {
	var u model.BranchUse
	list, err := worktreeEntries(ctx, wt.Repo)
	if err != nil {
		return u, err
	}
	here := realpath.Of(wt.Path)
	for _, e := range list {
		if e.Branch == wt.Branch {
			on := realpath.Of(e.Path) == here
			u.OnIt, u.Elsewhere = u.OnIt || on, u.Elsewhere || !on
		}
	}
	refs, err := run(ctx, wt.Repo, "for-each-ref", "--format=%(refname)%00%(upstream)", "refs/heads", "refs/remotes")
	if err != nil {
		return u, err
	}
	for line := range strings.Lines(string(refs)) {
		ref, upstream, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\x00")
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			u.Branches = append(u.Branches, name)
			u.Upstream = u.Upstream || name == wt.Branch && upstream != ""
		} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
			u.Remotes = append(u.Remotes, name)
		}
	}
	u.Pushed = u.RemoteHas(wt.Branch)
	return u, nil
}

// RenameBranch gives a worktree's branch the name to (git branch -m), which
// the worktrees that have it checked out follow; their folders stay. A
// name git doesn't take is refused, and a branch of the repository's
// already named so fails with fs.ErrExist. A remote's branch of that name
// is the caller's to check (BranchUse's Taken): git doesn't refuse it.
func (Worktrees) RenameBranch(ctx context.Context, wt model.Worktree, to string) error {
	if err := CheckBranch(to); err != nil {
		return err
	}
	if _, err := run(ctx, wt.Repo, "branch", "-m", "--", wt.Branch, to); err != nil {
		if hasBranch(ctx, wt.Repo, to) { // git's refusal, in any language
			return fmt.Errorf("a branch named %s: %w", to, fs.ErrExist)
		}
		return err
	}
	return nil
}

// CheckBranch refuses a name git wouldn't take for a branch in repo:
// CheckBranch's rules, then git check-ref-format --branch.
func (Worktrees) CheckBranch(ctx context.Context, repo, name string) error {
	if err := CheckBranch(name); err != nil {
		return err
	}
	if _, err := run(ctx, repo, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("%q isn't a name git takes for a branch", name)
	}
	return nil
}

// mainWorktree returns the folder of the main worktree of folder's
// repository: the repository's own folder.
func mainWorktree(ctx context.Context, folder string) (string, error) {
	list, err := worktreeEntries(ctx, folder)
	switch {
	case err != nil:
		return "", err
	case len(list) == 0 || list[0].bare: // the first entry is the main worktree
		return "", errors.New("a bare repository has no main worktree")
	}
	return list[0].Path, nil
}

// excludeMu keeps two Excludes from losing each other's line.
var excludeMu sync.Mutex

// Exclude adds a line (a pattern) to the repository's info/exclude, once.
// It writes only a regular file in a real folder: a repository could bring
// a link there to any file of the user's.
func Exclude(ctx context.Context, folder, line string) error {
	// Not --path-format=absolute: that resolves a link at the end.
	out, err := run(ctx, folder, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	path := strings.TrimSpace(string(out))
	if !filepath.IsAbs(path) {
		path = filepath.Join(folder, path)
	}
	excludeMu.Lock()
	defer excludeMu.Unlock()
	dir := filepath.Dir(path)
	if fi, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // a repository's info folder, as git makes it
			return err
		}
	} else if err != nil || !fi.IsDir() {
		return fmt.Errorf("%s is not a folder (a link?)", dir)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND|openflag.NoFollow|openflag.NonBlock, 0o644) //nolint:gosec // info/exclude, as git makes it
	if err != nil {
		return fmt.Errorf("%s: %w (a link?)", path, err)
	}
	defer f.Close() //nolint:errcheck // for the paths that only read; the write's below
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return err
	}
	for l := range strings.Lines(string(b)) {
		if strings.TrimSpace(l) == line {
			return nil
		}
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		line = "\n" + line
	}
	_, err = f.WriteString(line + "\n")
	return errors.Join(err, f.Close())
}

// CheckBranch refuses a name git wouldn't take for a new branch (git
// check-ref-format's rules), or one that reads as an option.
func CheckBranch(name string) error {
	bad := name == "" || name == "@" || name == "HEAD" || len(name) > 200 || strings.HasPrefix(name, "-") ||
		strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") ||
		strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{") ||
		strings.ContainsAny(name, " ~^:?*[\\\x7f")
	for _, r := range name {
		bad = bad || r < ' '
	}
	for part := range strings.SplitSeq(name, "/") {
		bad = bad || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock")
	}
	if bad {
		return fmt.Errorf("%q isn't a name git takes for a branch", name)
	}
	return nil
}

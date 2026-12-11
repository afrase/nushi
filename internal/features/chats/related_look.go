package chats

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/afrase/nushi/internal/git"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// relatedLook is one look's view of git.
type relatedLook struct {
	c      *chat
	folder string
	common string                         // the repository's common folder
	head   string                         // the commit folder has out
	main   string                         // the repository's main folder, as git lists it
	tips   []string                       // the default branch's commits (DefaultTips)
	moved  bool                           // tips aren't the last look's
	listed map[string]model.WorktreeEntry // git's worktrees, by path
	last   string                         // the last step's id: a record removed now went before what comes after
	at     int64                          // when this look read the steps: one still running then counts as after last
	before string                         // the last look's last: one made again unseen went after it
	since  int64                          // the last look's at
}

// relatedRead is the chat's steps and its workflows' claims as a look
// read them, and when.
type relatedRead struct {
	steps  []relatedStep
	claims []workflowClaim
	at     int64
}

// related is known brought up to date with git's list of folder's
// repository, and the worktrees found in it for the subagents: steps and
// given (a worktree by the call that started its subagent) say whose.
func (c *chat) related(ctx context.Context, folder string, known []model.RelatedWorktree, read relatedRead, given map[string]string) ([]model.RelatedWorktree, error) {
	steps := read.steps
	list, err := c.worktrees.List(ctx, folder)
	if err != nil {
		return nil, err
	}
	common, _, err := c.worktrees.Locate(ctx, folder)
	if err != nil {
		return nil, err
	}
	c.gate.setCommon(common, folder)
	c.gate.setListed(list)
	r := relatedLook{c: c, folder: folder, common: common, tips: c.worktrees.DefaultTips(ctx, folder), listed: map[string]model.WorktreeEntry{}}
	r.before, r.last, r.since, r.at = c.lookedStep, c.lookedStep, c.lookedAt, read.at
	if len(steps) > 0 {
		r.last = steps[len(steps)-1].id
	}
	r.moved = !slices.Equal(r.tips, c.lookedTips)
	for _, e := range list {
		r.listed[e.Path] = e
		if e.Current {
			r.head = e.Head
		}
		if e.Main {
			r.main = e.Path
		}
	}
	next, again, err := r.refreshAll(ctx, known)
	if err != nil {
		return nil, err
	}
	owned, err := c.svc.ownedWorktrees(c.id)
	if err != nil {
		return nil, err
	}
	for i, o := range owned {
		owned[i] = realpath.Of(o) // once a look, not once for each worktree git lists
	}
	home, _ := os.UserHomeDir()
	j := newClaimsJudge(where{folder: folder, main: r.main, home: home}, steps, given, read.claims, c.gate.resolver())
	j.handOver(next)
	held := counted(next)
	told := false // a cap's refusal is logged once a look
	for _, e := range list {
		if held.full() {
			break
		}
		cut, back := again[e.Path]
		if e.Main || e.Current || !back && slices.ContainsFunc(next, func(k model.RelatedWorktree) bool { return k.Path == e.Path }) || isOwned(e.Path, owned) {
			continue
		}
		call, run, refused := j.owner(cut, e.Path, held)
		if refused != "" && !told {
			told = true
			c.log().Info("a related worktree left out: its kind is at its cap", "kind", refused, "cap", maxRelated)
		}
		if call == "" {
			continue
		}
		if !plainText(e.Path, e.Branch) {
			c.log().Warn("leaving out a worktree that isn't valid UTF-8", "call", call)
			continue
		}
		if ok, err := r.verified(ctx, e.Path); err != nil {
			return nil, err
		} else if ok {
			k := r.found(ctx, e, call)
			k.RunID, k.Own = run, j.ownCall(call)
			next = append(next, k)
			held = counted(next)
		}
	}
	c.lookedTips, c.lookedStep, c.lookedAt = r.tips, r.last, r.at // the bases are moved on to them
	return forgetHidden(next), nil
}

// claimsJudge weighs, in one look, the claims on a listed worktree with no
// record: the subagents' steps and Claude's word on their worktrees
// (given), and the workflows' claims, resolving through one resolver
// (the gate's), each folder once.
type claimsJudge struct {
	where  where
	steps  []relatedStep
	given  map[string]string
	claims []workflowClaim
	reals  *realPaths
	of     func(string) string // realpath.Of, through the same resolver
}

// newClaimsJudge is a claimsJudge for a look of the chat in at.folder.
func newClaimsJudge(at where, steps []relatedStep, given map[string]string, claims []workflowClaim, resolve func(string) (string, error)) claimsJudge {
	of := func(p string) string {
		if p == "" {
			return ""
		}
		if r, err := resolve(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return claimsJudge{at, steps, given, claims, newRealPaths(resolve), of}
}

// refreshAll is known brought up to date with what git lists, and the
// paths made again (refresh's back), each with what may own its new
// record. Only a path's latest record is looked at: those before it went
// for good, and only it can be present. A record counted for no cap (a
// removed one with nothing to show, hidden or not) that git lists again
// as the same worktree comes back only under its kind's cap (keepCapped).
func (r relatedLook) refreshAll(ctx context.Context, known []model.RelatedWorktree) ([]model.RelatedWorktree, map[string]madeAgain, error) {
	next := slices.Clone(known)
	latest := map[string]int{}
	for i := range next {
		latest[next[i].Path] = i
	}
	var returning []int
	again := map[string]madeAgain{}
	for i := range next {
		if latest[next[i].Path] == i {
			remade, err := r.refresh(ctx, &next[i])
			if err != nil {
				return nil, nil, err
			}
			if remade {
				again[next[i].Path] = madeAgain{after: next[i].RemovedAfter, at: next[i].RemovedAt, before: callsAt(next, next[i].Path), made: madeAt(next[i].Path)}
			}
			if nothingToShow(known[i]) && next[i].State == model.RelatedPresent {
				returning = append(returning, i)
			}
		} else {
			next[i].State = model.RelatedRemoved // an older daemon refreshed every record of a path, so more than one could be left present
		}
		if r.moved || next[i].LastHead != known[i].LastHead || !git.ObjectID(next[i].BaseCommit) {
			r.moveBase(ctx, &next[i]) // else it would find the base it found last time
		}
	}
	keepCapped(next, known, returning)
	return next, again, nil
}

// keepCapped puts back, as known had them, the records of returning
// (indexes into next, in list order) that counted for no cap and that git
// listed again as the same worktree, past their kind's cap: each comes
// back only while its kind, the rest of next counted, has room, so its
// return never takes a kind past maxRelated. One kept back is judged
// again at the next look.
func keepCapped(next, known []model.RelatedWorktree, returning []int) {
	if len(returning) == 0 {
		return
	}
	refreshed := make([]model.RelatedWorktree, len(returning))
	for n, i := range returning {
		refreshed[n], next[i] = next[i], known[i]
	}
	h := counted(next)
	for n, i := range returning {
		if h.roomFor(refreshed[n]) {
			next[i], h = refreshed[n], h.with(refreshed[n])
		}
	}
}

// verified says a path git listed is what it says: the top of a work tree
// of the chat's repository, by real path. Only ctx ending is an error: any
// other answer of git's there says it isn't.
func (r relatedLook) verified(ctx context.Context, path string) (bool, error) {
	common, top, err := r.c.worktrees.Locate(ctx, path)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return false, ctxErr
	}
	return err == nil && common == r.common && top == realpath.Of(path), nil
}

// refresh brings a path's latest record up to date: removed unless git
// lists it and it passes, else its branch and head as they are now. A
// branch renamed to what isn't valid UTF-8 doesn't pass. A removed one
// whose path git lists again on another branch, or at a head that isn't
// its last or after it, is another worktree made there (issue #118): it
// stays removed, with its last commit, and back says so, for a new record.
// So is a present one whose .git file changed since it was first seen
// (Made), which a look saw no gap in: it goes removed as it was at the
// last look, after which it went.
func (r relatedLook) refresh(ctx context.Context, k *model.RelatedWorktree) (back bool, err error) {
	e, ok := r.listed[k.Path]
	ok = ok && plainText(e.Path, e.Branch)
	if ok {
		if ok, err = r.verified(ctx, k.Path); err != nil {
			return false, err
		}
	}
	if !ok {
		if k.State != model.RelatedRemoved {
			k.State, k.RemovedAfter, k.RemovedAt = model.RelatedRemoved, r.last, r.at
		}
		return false, nil
	}
	made := madeAt(k.Path)
	if k.State == model.RelatedRemoved || k.Made != 0 && made != 0 && made != k.Made {
		same, err := r.sameWork(ctx, *k, e)
		if err != nil || !same {
			if err == nil && k.State != model.RelatedRemoved {
				k.State, k.RemovedAfter, k.RemovedAt = model.RelatedRemoved, r.before, r.since
			}
			return !same && err == nil, err
		}
	}
	k.State, k.Branch, k.RemovedAfter, k.RemovedAt = model.RelatedPresent, cmp.Or(e.Branch, k.Branch), "", 0
	if made != 0 {
		k.Made = made
	}
	if git.ObjectID(e.Head) {
		k.LastHead = e.Head
	}
	return false, nil
}

// sameWork says the worktree git lists as e, at a removed record k's path,
// is k's back again: on its branch, at its last head or one after it. A
// head git can't place (k's collected) is not after it; only ctx ending is
// an error.
func (r relatedLook) sameWork(ctx context.Context, k model.RelatedWorktree, e model.WorktreeEntry) (bool, error) {
	if e.Branch != k.Branch {
		return false, nil
	}
	if !git.ObjectID(k.LastHead) || !git.ObjectID(e.Head) || e.Head == k.LastHead {
		return true, nil // nothing to tell them apart by but the branch
	}
	base, err := r.c.worktrees.MergeBase(ctx, r.folder, e.Head, k.LastHead)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return false, ctxErr
	}
	return err == nil && base == k.LastHead, nil
}

// callsAt are the tool calls of list's records of path, the latest last.
func callsAt(list []model.RelatedWorktree, path string) []string {
	var calls []string
	for _, k := range list {
		if k.Path == path {
			calls = append(calls, k.CallID)
		}
	}
	return calls
}

// moveBase moves k's base on to where its head left the default branch,
// when that is later: the chat's folder can have an old branch out while
// an agent's worktree starts from origin/main, and a base taken from that
// branch counts every commit since as the worktree's (issue #16). Records
// kept from before are put right the same way. A head on the default
// branch (merged there) keeps its base, so its work and "merged" stay. One
// whose first look found no base (git failed then) gets one now.
func (r relatedLook) moveBase(ctx context.Context, k *model.RelatedWorktree) {
	if len(r.tips) == 0 || !git.ObjectID(k.LastHead) || k.LastHead == k.BaseCommit {
		return
	}
	from := r.tips
	if git.ObjectID(k.BaseCommit) {
		from = append([]string{k.BaseCommit}, r.tips...)
	}
	base, err := r.c.worktrees.MergeBase(ctx, r.folder, k.LastHead, from...)
	if err == nil && base != k.LastHead && git.ObjectID(base) {
		k.BaseCommit = base
	}
}

// found is the record of a worktree seen for the first time. Its base is
// where it left the chat's branch or the default branch, the later.
func (r relatedLook) found(ctx context.Context, e model.WorktreeEntry, call string) model.RelatedWorktree {
	k := model.RelatedWorktree{Path: e.Path, Branch: e.Branch, CallID: call, State: model.RelatedPresent, Made: madeAt(e.Path)}
	if git.ObjectID(e.Head) {
		k.LastHead = e.Head
		from := slices.Clone(r.tips)
		if git.ObjectID(r.head) {
			from = append(from, r.head)
		}
		if len(from) > 0 {
			if base, err := r.c.worktrees.MergeBase(ctx, r.folder, e.Head, from...); err == nil {
				k.BaseCommit = base
			}
		}
	}
	return k
}

// madeAt is when the .git file of the worktree at path last changed, in
// Unix nanoseconds: git writes it when it makes the worktree, and when it
// moves it or a repair changes it (ADR 0081 lists which), not when a
// branch is switched in it. One stat, no git; 0 when it can't be read.
func madeAt(path string) int64 {
	fi, err := os.Lstat(filepath.Join(path, ".git"))
	if err != nil {
		return 0
	}
	return fi.ModTime().UnixNano()
}

// isOwned says path is one of owned (real paths), or holds one: a chat
// that works in a folder of the worktree has it.
func isOwned(path string, owned []string) bool {
	path = realpath.Of(path)
	return slices.ContainsFunc(owned, func(o string) bool { return realpath.Under(o, path) })
}

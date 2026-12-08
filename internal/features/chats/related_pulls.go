package chats

import (
	"context"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/git"
	"github.com/afrase/nushi/internal/model"
)

// markMerged says which of list git shows on the chat's branch or base
// (base). A worktree with no commits of its own isn't merged, though its
// head is on the branch: there was nothing to merge. If git can't say,
// they stay as they were.
func (c *chat) markMerged(ctx context.Context, folder, base string, list []model.RelatedWorktree) {
	var tips []string
	for _, k := range list {
		if k.BaseCommit != "" && k.LastHead != k.BaseCommit && git.ObjectID(k.LastHead) {
			tips = append(tips, k.LastHead)
		}
	}
	merged, err := c.worktrees.Merged(ctx, folder, base, tips)
	if err != nil {
		c.log().Debug("looking at what's merged", "err", err)
		return
	}
	for i := range list {
		k := &list[i]
		k.Merged = k.LastHead != k.BaseCommit && slices.Contains(merged, k.LastHead)
	}
}

const (
	// maxPullAsks is the most worktrees one look asks GitHub about: records
	// kept from before it asked are asked over the next looks, not at once.
	maxPullAsks = 8
	// pullsBackoff is how long looks leave GitHub alone after it failed
	// (no network, a rate limit), rather than ask at every look.
	pullsBackoff = 5 * time.Minute
	// pullsOpenFirst is how long a worktree whose pull request is open
	// waits before it's asked again; each wait after is twice the last, up
	// to pullsOpenMax. A pull request can wait days for review, and looks
	// come every few seconds while subagents work: asking at each would use
	// up the sign-in's hourly limit, which the chats' pull request cards
	// share.
	pullsOpenFirst = 5 * time.Minute
	pullsOpenMax   = time.Hour
)

// pullOpen is a related worktree whose pull request GitHub said was open:
// when it may be asked again, and how long it waited last.
type pullOpen struct {
	next time.Time
	wait time.Duration
}

// pullKey is k's in pullsOpen: its path, branch and last head, as a path
// made again is another record (issue #118), on another branch or on the
// same one redone, and each waits on its own.
func pullKey(k *model.RelatedWorktree) string {
	return k.Path + "\x00" + k.Branch + "\x00" + k.LastHead
}

// askPulls asks GitHub whether the worktrees of list that went away with
// commits of their own that git doesn't show merged had their branch
// merged by a pull request opened since the chat began (a squash merge;
// issue 83). The answer is kept, but for a pull request still open, which
// is asked again once its wait ([pullOpen]) is over, after those not yet
// asked and those waiting longest first: open ones can't take every ask,
// nor some of them every turn. One GitHub couldn't give is asked again at
// a later look, after [pullsBackoff]. Without GitHub nothing is asked. It
// runs under c.looking.
func (c *chat) askPulls(ctx context.Context, folder string, since time.Time, list []model.RelatedWorktree) {
	now := time.Now()
	if c.svc.gitHub == nil || now.Before(c.pullsAfter) {
		return
	}
	var ask, open []*model.RelatedWorktree
	for i := range list {
		k := &list[i]
		o, waits := c.pullsOpen[pullKey(k)]
		switch {
		case k.State != model.RelatedRemoved || k.Merged || k.PullAsked || k.Branch == "" || k.BaseCommit == "" || k.LastHead == k.BaseCommit:
		case !waits:
			ask = append(ask, k)
		case !now.Before(o.next):
			open = append(open, k)
		}
	}
	slices.SortStableFunc(open, func(a, b *model.RelatedWorktree) int {
		return c.pullsOpen[pullKey(a)].next.Compare(c.pullsOpen[pullKey(b)].next)
	})
	if c.pullsOpen == nil {
		c.pullsOpen = map[string]pullOpen{}
	}
	ask = append(ask, open...)
	answered := map[string]string{} // by branch: records of one branch are asked about once a look
	for _, k := range ask[:min(maxPullAsks, len(ask))] {
		state, ok := answered[k.Branch]
		if !ok {
			var err error
			if state, err = c.svc.gitHub.BranchPull(ctx, folder, k.Branch, since); err != nil {
				c.log().Debug("asking GitHub about a related worktree's branch", "err", err)
				c.pullsAfter = time.Now().Add(pullsBackoff)
				return
			}
			answered[k.Branch] = state
		}
		if state == "open" {
			o := c.pullsOpen[pullKey(k)]
			o.wait = min(max(2*o.wait, pullsOpenFirst), pullsOpenMax)
			o.next = now.Add(o.wait)
			c.pullsOpen[pullKey(k)] = o
			continue
		}
		delete(c.pullsOpen, pullKey(k))
		k.PullAsked, k.PullMerged = true, state == "merged"
	}
}

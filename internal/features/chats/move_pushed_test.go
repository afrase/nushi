package chats

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// publishedWorktrees says each folder's published branch, by folder.
type publishedWorktrees struct {
	stuckWorktrees
	published map[string]string
}

func (w publishedWorktrees) PublishedBranch(_ context.Context, folder string) string {
	return w.published[folder]
}

// A chat with messages moved where its branch is published takes that
// branch as pushed, so its pull request is found (ADR 0150's amendment of
// 2026-12-11); a branch with no copy on the remote, or the remote's
// default branch (git's PublishedBranch says none for either), isn't
// taken, nor is one a chat with no messages moves onto: that is a new
// chat opened there (ADR 0059's amendment).
func TestMoveTakesAPublishedBranchAsPushed(t *testing.T) {
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(`{"sessionId":"s1"}`), &agent.session))
	pushedTo, unpublished, fresh := t.TempDir(), t.TempDir(), t.TempDir()
	wts := publishedWorktrees{published: map[string]string{pushedTo: "feed-pagination", fresh: "search-cache"}}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Worktrees: wts})
	t.Cleanup(svc.Close)
	pushed := func(id string) string {
		s, err := svc.Session(id)
		testcheck.NoErr(t, err)
		return fmt.Sprint(branches(s.Pushed))
	}

	c := startChat(t, svc, t.TempDir())
	c.kind.Moves = true
	turn(t, svc, c, "make the feed page")
	testcheck.NoErr(t, svc.Move(t.Context(), c.id, unpublished, false))
	if got := pushed(c.id); got != "[]" {
		t.Fatalf("moved where the branch isn't published: %s", got)
	}
	testcheck.NoErr(t, svc.Move(t.Context(), c.id, pushedTo, false))
	if got := pushed(c.id); got != "[feed-pagination]" {
		t.Fatalf("moved onto a published branch: %s", got)
	}

	empty := startChat(t, svc, t.TempDir())
	testcheck.NoErr(t, svc.Move(t.Context(), empty.id, fresh, false))
	if got := pushed(empty.id); got != "[]" {
		t.Fatalf("a chat with no messages took it: %s", got)
	}
}

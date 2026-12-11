package chats

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// A kind at its cap (maxRelated) costs a look nothing more: a listed
// worktree with no record is not judged against that kind's claims, so a
// run's written files are not resolved once the runs are full, nor a
// worktree's path for the subagents' steps once theirs are, but where the
// other kind claims it.

// resolving counts, by path, what the chat's looks resolve through the
// gate's seam, which the look's resolving shares.
type resolving struct {
	mu    sync.Mutex
	paths []string
}

// countResolves has c's looks resolve through r.
func countResolves(c *chat) *resolving {
	r := &resolving{}
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	c.gate.resolve = func(p string) (string, error) {
		r.mu.Lock()
		r.paths = append(r.paths, p)
		r.mu.Unlock()
		return filepath.EvalSymlinks(p)
	}
	return r
}

// starting is how many of the paths resolved since the last call start
// with prefix.
func (r *resolving) starting(prefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, p := range r.paths {
		if strings.HasPrefix(p, prefix) {
			n++
		}
	}
	r.paths = nil
	return n
}

// committedWorktrees makes n worktrees of repo with a commit each.
func committedWorktrees(t *testing.T, f *fakeCheckouts, repo, prefix string, n int) []string {
	t.Helper()
	var paths []string
	for i := range n {
		wt, _ := f.addWorktree(repo, fmt.Sprint(prefix, i))
		f.commit(t, wt, fmt.Sprint(prefix, " work ", i))
		paths = append(paths, wt)
	}
	return paths
}

// addRun adds a finished Workflow call, run run, that Claude gave
// worktrees and whose subagents wrote written.
func addRun(c *chat, call, run, folder string, worktrees []string, written []model.WrittenFile) {
	var given []model.WorkflowWorktree
	for _, p := range worktrees {
		given = append(given, model.WorkflowWorktree{Path: p, Since: time.Now()})
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.addLocked(model.Item{ID: call, Kind: model.ToolCall, Status: "completed", Title: "Workflow",
		Workflow: &model.Workflow{RunID: run, Folder: folder, State: model.RunDone, Worktrees: given, Written: written}})
}

// The runs full: a worktree a run wrote 100 files in is not listed, and
// none of the files' folders is resolved; with room, it is listed, and
// they are.
func TestRelatedAFullRunsCapResolvesNoClaims(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprint("full ", full), func(t *testing.T) {
			repo, f := fakeRepoOnDisk(t) // the gate lets a look run for a chat with no record
			svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
			if full {
				addRun(c, "wf1", "wf_1a", repo, committedWorktrees(t, f, repo, "run-", maxRelated), nil)
				if got := related(t, svc, c); len(got) != maxRelated {
					t.Fatalf("%d records; want the runs' cap", len(got))
				}
			}
			extra := linkedOnDisk(t, repo, f, "extra")
			f.commit(t, extra, "extra work")
			var written []model.WrittenFile
			for i := range 100 {
				written = append(written, model.WrittenFile{Path: filepath.Join(extra, fmt.Sprint("pkg", i), "f.go"), Changed: time.Now()})
			}
			addRun(c, "wf2", "wf_2b", repo, nil, written)
			r := countResolves(c)
			got := related(t, svc, c)
			listed := len(got) > 0 && got[len(got)-1].Path == extra
			if n := r.starting(filepath.Join(extra, "pkg")); listed == full || (n == 0) != full {
				t.Errorf("listed %v, %d of its files' folders resolved; want listed and resolved only with room", listed, n)
			}
		})
	}
}

// The subagents full: a worktree a subagent's step names, and no run
// claims, is not listed, and its path is not resolved; with room, it is
// listed, and it is. Full, a run's word on it too leaves it out still: a
// subagent's claim comes first.
func TestRelatedAFullSubagentsCapResolvesNothing(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprint("full ", full), func(t *testing.T) {
			repo, f := fakeRepo(t)
			svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
			if full {
				startSubagent(t, c, "a1")
				for i, p := range committedWorktrees(t, f, repo, "sub-", maxRelated) {
					step(t, c, "a1", fmt.Sprint("a1-s", i), shell(t, "ls "+p))
				}
				eventually(t, c, func() bool { return !c.relating })
				if got := related(t, svc, c); len(got) != maxRelated {
					t.Fatalf("%d records; want the subagents' cap", len(got))
				}
			}
			extra := committedWorktrees(t, f, repo, "extra-", 1)[0]
			r := countResolves(c) // the looks the step brings, and the one after
			startSubagent(t, c, "a2")
			step(t, c, "a2", "a2-s1", shell(t, "ls "+extra))
			eventually(t, c, func() bool { return !c.relating })
			got := related(t, svc, c)
			listed := len(got) > 0 && got[len(got)-1].Path == extra
			if n := r.starting(extra); listed == full || (n == 0) != full {
				t.Errorf("listed %v, its path resolved %d times; want listed and resolved only with room", listed, n)
			}
			if !full {
				return
			}
			// A run's word on it too: still the subagent's, so left out.
			addRun(c, "wf1", "wf_1a", repo, []string{extra}, nil)
			if got := related(t, svc, c); len(got) != maxRelated {
				t.Errorf("%d records; want the subagents' cap alone, the worktree a subagent's", len(got))
			}
		})
	}
}

// A hidden run's record shown again by a subagent's later record at its
// path still counts toward no cap: it is removed with nothing to show, so
// it costs no git at a look. With the runs at 63, the run's claim on a
// worktree git lists after it takes the 64th place in the same look.
func TestRelatedAHiddenRecordShownAgainCountsForNoCap(t *testing.T) {
	repo, f := fakeRepo(t)
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	p, _ := f.addWorktree(repo, "p")
	addRun(c, "wf0", "wf_0a", repo, []string{p}, nil)
	related(t, svc, c)
	f.remove(p)
	if got := related(t, svc, c); len(got) != 0 {
		t.Fatalf("sent: %+v; want none, the run's empty record hidden", got)
	}
	addRun(c, "wf1", "wf_1a", repo, committedWorktrees(t, f, repo, "run-", maxRelated-1), nil)
	if got := related(t, svc, c); len(got) != maxRelated-1 {
		t.Fatalf("%d records; want %d", len(got), maxRelated-1)
	}
	next, _ := f.addWorktree(repo, "next")
	f.commit(t, next, "the next run's work")
	f.with(func() { // p made again, listed before next
		e := model.WorktreeEntry{Path: p, Branch: "p-2", Head: f.entries[0].Head}
		f.entries = append(f.entries[:len(f.entries)-1:len(f.entries)-1], e, f.entries[len(f.entries)-1])
	})
	addRun(c, "wf2", "wf_2b", repo, []string{next}, nil)
	startSubagent(t, c, "a1")
	step(t, c, "a1", "a1-s1", shell(t, "ls "+p))
	eventually(t, c, func() bool { return !c.relating })
	got := related(t, svc, c)
	if !slices.ContainsFunc(got, func(k model.RelatedWorktree) bool { return k.Path == next }) {
		t.Error("next left out: the record shown again was counted, though it has nothing to show")
	}
	if !slices.ContainsFunc(got, func(k model.RelatedWorktree) bool { return k.Path == p && k.State == model.RelatedRemoved }) {
		t.Error("the run's old record at p isn't sent once a later one at its path is")
	}
	if n := counted(got); n.runs != maxRelated || n.subagents != 1 {
		t.Errorf("sent %+v; want the runs' cap and a1's", n)
	}
}

// A hidden run's record that git lists again as the same worktree, on its
// branch at its head, comes back only under the runs' cap: with the runs
// at their 64 it stays hidden, and it comes back at the look after one of
// them goes hidden itself, in its place among the records.
func TestRelatedAHiddenRecordListedAgainKeepsTheCap(t *testing.T) {
	repo, f := fakeRepo(t)
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	p, head := f.addWorktree(repo, "p")
	addRun(c, "wf0", "wf_0a", repo, []string{p}, nil)
	related(t, svc, c)
	f.remove(p)
	if got := related(t, svc, c); len(got) != 0 {
		t.Fatalf("sent: %+v; want none, the run's empty record hidden", got)
	}
	empty, _ := f.addWorktree(repo, "empty") // a run's with no commit: hidden once removed
	addRun(c, "wf1", "wf_1a", repo, append(committedWorktrees(t, f, repo, "run-", maxRelated-1), empty), nil)
	if got := related(t, svc, c); len(got) != maxRelated {
		t.Fatalf("%d records; want the runs' cap", len(got))
	}
	f.with(func() { // p made again on its branch at its head: the same worktree
		f.entries = append(f.entries, model.WorktreeEntry{Path: p, Branch: "p", Head: head})
	})
	isP := func(k model.RelatedWorktree) bool { return k.Path == p }
	got := related(t, svc, c)
	if n := counted(got); n.runs != maxRelated || slices.ContainsFunc(got, isP) {
		t.Fatalf("sent %d runs' records, p among them: %v; want the cap, p still hidden", n.runs, slices.ContainsFunc(got, isP))
	}
	if kept := stored(c); !isP(kept[0]) || kept[0].State != model.RelatedRemoved {
		t.Fatalf("kept first: %+v; want p's, removed and hidden", kept[0])
	}
	f.remove(empty)
	got = related(t, svc, c)
	if n := counted(got); n.runs != maxRelated || !isP(got[0]) || got[0].State != model.RelatedPresent || got[0].CallID != "wf0" {
		t.Errorf("sent %d runs' records, first %+v; want the cap, p back first, present, wf0's", n.runs, got[0])
	}
}

// The chat's own agent's records have a cap of their own: with the
// subagents' full, the worktree its agent made from the repository's top
// is still found.
func TestRelatedTheChatsOwnPastTheSubagentsCap(t *testing.T) {
	repo, folder, f := linkedRepo(t)
	svc, c := relatedChat(t, testHarness{Name: "claude"}, folder, &memSessions{}, f)
	startSubagent(t, c, "a1")
	for i, p := range committedWorktrees(t, f, repo, "sub-", maxRelated) {
		step(t, c, "a1", fmt.Sprint("a1-s", i), shell(t, "ls "+p))
	}
	if got := lookSettled(t, svc, c); len(got) != maxRelated {
		t.Fatalf("%d records; want the subagents' cap", len(got))
	}
	made := filepath.Join(repo, ".worktrees", "tidy-feed")
	f.worktreeAt(made, "tidy-feed")
	ownCommand(t, c, "own1", "cd "+repo+" && git worktree add .worktrees/tidy-feed -b tidy-feed")
	got := lookSettled(t, svc, c)
	if k := byPath(got)[made]; len(got) != maxRelated+1 || k.CallID != "own1" || !k.Own {
		t.Errorf("%d records, %+v; want the subagents' cap and own1's", len(got), k)
	}
	if n := counted(got); n.subagents != maxRelated || n.own != 1 {
		t.Errorf("counted %+v", n)
	}
}

// The chat's own agent's records stop at their own cap.
func TestRelatedTheChatsOwnCap(t *testing.T) {
	repo, f := fakeRepo(t)
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	var adds []string
	for i := range maxRelated + 1 {
		wt, _ := f.addWorktree(repo, fmt.Sprint("own-", i))
		adds = append(adds, "git worktree add "+wt)
	}
	ownCommand(t, c, "own1", strings.Join(adds, " && "))
	got := related(t, svc, c)
	if n := counted(got); len(got) != maxRelated || n.own != maxRelated {
		t.Errorf("%d records, counted %+v; want the own cap's %d", len(got), n, maxRelated)
	}
}

// Of the claims on a worktree with no record, owner says which kind's cap
// turned one away: the chat's own agent's at its cap, and a full kind
// whose claim comes before a later kind's.
func TestRelatedOwnerSaysWhichCapRefused(t *testing.T) {
	path := "/r/.worktrees/tidy-feed"
	own := ownStep(&model.Item{ID: "own1", Kind: model.ToolCall, ToolKind: "execute", Input: `{"command":"git worktree add ` + path + `"}`})
	sub := relatedStep{id: "s1", call: "a1", shell: "ls " + path}
	judge := func(steps ...relatedStep) claimsJudge {
		return newClaimsJudge(where{folder: "/r"}, steps, nil, nil, func(p string) (string, error) { return p, nil })
	}
	for _, tc := range []struct {
		name          string
		steps         []relatedStep
		h             held
		call, refused string
	}{
		{"own with room", []relatedStep{own}, held{}, "own1", ""},
		{"own at its cap", []relatedStep{own}, held{own: maxRelated}, "", "own"},
		{"own with the subagents full", []relatedStep{own}, held{subagents: maxRelated}, "own1", ""},
		{"a subagent's first, its kind full", []relatedStep{own, sub}, held{subagents: maxRelated}, "", "subagents"},
		{"a subagent's with room", []relatedStep{own, sub}, held{own: maxRelated}, "a1", ""},
		{"none", nil, held{own: maxRelated}, "", ""},
	} {
		call, _, refused := judge(tc.steps...).owner(madeAgain{}, path, tc.h)
		if call != tc.call || refused != tc.refused {
			t.Errorf("%s: %q, refused %q; want %q, %q", tc.name, call, refused, tc.call, tc.refused)
		}
	}
}

// A removed record with nothing to show counts toward no cap, a
// subagent's or the chat's own agent's: with 64 subagents' records, one
// of them removed with no commit of its own, another subagent's worktree
// is found.
func TestRelatedNothingToShowCountsForNoCap(t *testing.T) {
	repo, f := fakeRepo(t)
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	startSubagent(t, c, "a1")
	empty, _ := f.addWorktree(repo, "empty")
	step(t, c, "a1", "a1-e", shell(t, "ls "+empty))
	for i, p := range committedWorktrees(t, f, repo, "sub-", maxRelated-1) {
		step(t, c, "a1", fmt.Sprint("a1-s", i), shell(t, "ls "+p))
	}
	if got := lookSettled(t, svc, c); len(got) != maxRelated {
		t.Fatalf("%d records; want the subagents' cap", len(got))
	}
	f.remove(empty)
	extra := committedWorktrees(t, f, repo, "extra-", 1)[0]
	step(t, c, "a1", "a1-x", shell(t, "ls "+extra))
	got := lookSettled(t, svc, c)
	if _, ok := byPath(got)[extra]; !ok || len(got) != maxRelated+1 {
		t.Errorf("%d records, extra listed %v; want the removed empty one counted for nothing", len(got), ok)
	}
	if n := counted(got); n.subagents != maxRelated {
		t.Errorf("counted %+v; want the cap's %d, the removed empty one left out", n, maxRelated)
	}
	if k := byPath(got)[empty]; k.State != model.RelatedRemoved || !nothingToShow(k) {
		t.Errorf("the empty one: %+v; want it kept, removed with nothing to show", k)
	}
}

// A record the chat's own agent holds goes to a subagent that names its
// worktree only while the subagents have room: with theirs full it stays
// the agent's, so an orchestrator's batches of worktrees, each made and
// then handed to a new subagent, never take the subagents past their cap.
func TestRelatedHandOverKeepsTheSubagentsCap(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprint("full ", full), func(t *testing.T) {
			repo, f := fakeRepo(t)
			svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
			startSubagent(t, c, "a1")
			if full {
				for i, p := range committedWorktrees(t, f, repo, "sub-", maxRelated) {
					step(t, c, "a1", fmt.Sprint("a1-s", i), shell(t, "ls "+p))
				}
				if got := lookSettled(t, svc, c); len(got) != maxRelated {
					t.Fatalf("%d records; want the subagents' cap", len(got))
				}
			}
			mine, _ := f.addWorktree(repo, "mine")
			ownCommand(t, c, "own1", "git worktree add "+mine)
			if k := byPath(lookSettled(t, svc, c))[mine]; k.CallID != "own1" || !k.Own {
				t.Fatalf("mine: %+v; want own1's", k)
			}
			startSubagent(t, c, "a2")
			step(t, c, "a2", "a2-s1", shell(t, "ls "+mine))
			got := lookSettled(t, svc, c)
			k, n := byPath(got)[mine], counted(got)
			if full && (k.CallID != "own1" || !k.Own || n.subagents != maxRelated || n.own != 1) {
				t.Errorf("mine: %+v, counted %+v; want it own1's still, the subagents at their cap", k, n)
			}
			if !full && (k.CallID != "a2" || k.Own || n.subagents != 1 || n.own != 0) {
				t.Errorf("mine: %+v, counted %+v; want it handed to a2", k, n)
			}
		})
	}
}

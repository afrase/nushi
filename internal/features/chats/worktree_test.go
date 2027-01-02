package chats

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/testcheck"
)

// droppedWorktrees simulates Git checks and records which worktrees it
// creates and which branches it deletes.
type droppedWorktrees struct {
	addingWorktrees
	state    model.WorktreeState
	stateErr error
	use      model.BranchUse
	useErr   error
	made     []model.Worktree
	branches []string
	forced   bool
	// added runs after each successful Add, if set.
	added func(folder string)
}

func (w *droppedWorktrees) Add(ctx context.Context, folder, name, branch, from string, taken func(string) bool) (model.Worktree, string, error) {
	wt, in, err := w.addingWorktrees.Add(ctx, folder, name, cmp.Or(branch, "nushi/"+name), from, taken)
	if err == nil {
		w.made = append(w.made, wt)
		if w.added != nil {
			w.added(in)
		}
	}
	return wt, in, err
}

func (w *droppedWorktrees) Inspect(context.Context, model.Worktree) (model.WorktreeState, error) {
	return w.state, w.stateErr
}

func (w *droppedWorktrees) BranchUse(context.Context, model.Worktree) (model.BranchUse, error) {
	return w.use, w.useErr
}

func (w *droppedWorktrees) Remove(ctx context.Context, wt model.Worktree, force bool) error {
	w.forced = w.forced || force
	return w.addingWorktrees.Remove(ctx, wt, force)
}

func (w *droppedWorktrees) DeleteBranch(_ context.Context, wt model.Worktree) error {
	w.branches = append(w.branches, wt.Branch)
	return nil
}

// dropped checks worktree removal and branch deletion separately.
func (w *droppedWorktrees) dropped(t *testing.T, name string, worktree, branch bool) {
	t.Helper()
	if len(w.made) != 1 {
		t.Fatalf("%s: made %+v", name, w.made)
	}
	var removed, branches []string
	if worktree {
		removed = []string{w.made[0].Path}
	}
	if branch {
		branches = []string{w.made[0].Branch}
	}
	if !slices.Equal(w.removed, removed) || !slices.Equal(w.branches, branches) || w.forced {
		t.Errorf("%s: removed %q, want %q; deleted branches %q, want %q; forced %v", name, w.removed, removed, w.branches, branches, w.forced)
	}
}

// terminalsIn has a terminal in each of its folders.
type terminalsIn struct {
	fakeTerminals
	in []string
}

func (f *terminalsIn) Within(dir string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.in, func(folder string) bool { return realpath.Within(folder, dir) })
}

// worksIn records another chat in folder.
func (m *memSessions) worksIn(folder string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stored = append(m.stored, model.ChatRecord{ID: "other", Folder: folder})
}

// The agent refuses the requested model after a delay. No chat or prompt
// should result. Cleanup must account for new activity during the wait.
func TestARefusedStartKeepsAWorktreeInUse(t *testing.T) {
	type world struct {
		*oven
		wts       *droppedWorktrees
		terminals *terminalsIn
		servers   *fakeServers
	}
	for _, tc := range []struct {
		name             string
		meanwhile        func(w world, sub string)
		worktree, branch bool // which go
	}{
		{"unused", func(world, string) {}, true, true},
		{"its branch gone", func(w world, _ string) { w.wts.state.BranchGone = true }, true, false},
		{"another chat in a subfolder", func(w world, sub string) { w.sessions.worksIn(sub) }, false, false},
		{"chats that don't read", func(w world, _ string) {
			w.sessions.mu.Lock()
			defer w.sessions.mu.Unlock()
			w.sessions.readErr = errors.New("no permission")
		}, false, false},
		{"a chat whose record doesn't read", func(w world, _ string) {
			w.sessions.mu.Lock()
			defer w.sessions.mu.Unlock()
			w.sessions.unreadable = []string{"other"}
		}, false, false},
		{"a chat whose folder didn't read", func(w world, _ string) { w.sessions.worksIn("") }, false, false},
		{"a chat elsewhere", func(w world, sub string) { w.sessions.worksIn(filepath.Join(filepath.Dir(sub)+"-2", "web")) }, true, true},
		{"a terminal", func(w world, sub string) {
			w.terminals.mu.Lock()
			defer w.terminals.mu.Unlock()
			w.terminals.in = []string{sub}
		}, false, false},
		{"a dev server", func(w world, sub string) {
			w.servers.mu.Lock()
			defer w.servers.mu.Unlock()
			w.servers.in = []string{sub}
		}, false, false},
		{"its branch in another worktree", func(w world, _ string) { w.wts.use.Elsewhere = true }, false, false},
		{"a branch git can't tell of", func(w world, _ string) { w.wts.useErr = errors.New("no refs") }, false, false},
		{"uncommitted changes", func(w world, _ string) { w.wts.state.Changed = 1 }, false, false},
		{"a worktree git can't tell of", func(w world, _ string) { w.wts.stateErr = errors.New("no index") }, false, false},
	} {
		w := world{newOven(t, &memModes{}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Minute}),
			&droppedWorktrees{dir: t.TempDir()}, &terminalsIn{}, &fakeServers{}}
		w.session.ConfigOptions = loneOption()
		w.setErr = errors.New("no flour")
		w.svc.worktrees = w.wts
		w.svc.UseTerminals(w.terminals)
		w.svc.UseServers(w.servers)
		folder, done := t.TempDir(), make(chan startAnswer, 1)
		go func() {
			id, err := w.svc.StartOn(t.Context(), "oven", folder, StartOptions{Worktree: true, Model: "wheat"})
			done <- startAnswer{model.ChatStarted{ID: id}, err}
		}()
		c := w.waiting(t, done)
		c.mu.Lock()
		sub := filepath.Join(c.record.Folder, "web")
		c.mu.Unlock()
		tc.meanwhile(w, sub)
		send(c, acp.SessionUpdate{SessionUpdate: "config_option_update", ConfigOptionUpdate: &acp.ConfigOptionUpdate{ConfigOptions: ovenOptions("plain", "")}})
		a := <-done
		if pick, ok := errors.AsType[*model.PickError](a.err); !ok || pick.Why != model.PickRefused || a.made.ID != "" {
			t.Errorf("%s: started %q, %v", tc.name, a.made.ID, a.err)
		}
		w.wts.dropped(t, tc.name, tc.worktree, tc.branch)
		w.leftNothing(t, tc.name)
		w.fakeAgent.mu.Lock()
		if len(w.prompts) != 0 {
			t.Errorf("%s: prompted %q", tc.name, w.prompts)
		}
		w.fakeAgent.mu.Unlock()
		w.servers.mu.Lock()
		if len(w.servers.stopped) != 0 {
			t.Errorf("%s: stopped the servers in %q", tc.name, w.servers.stopped)
		}
		w.servers.mu.Unlock()
	}
}

// Trust refusal, session failure, a refused first message and a failed
// move must all leave a new worktree in place if another chat uses it.
func TestAWorktreeTakenBackStaysWhileInUse(t *testing.T) {
	failed := errors.New("no")
	for _, tc := range []struct {
		name string
		fail func(t *testing.T, svc *Service, agent *fakeAgent) error
	}{
		{"not trusted", func(t *testing.T, svc *Service, _ *fakeAgent) error {
			t.Helper()
			_, err := svc.StartOn(t.Context(), "", t.TempDir(), StartOptions{Worktree: true, Check: func(string) error { return failed }})
			return err
		}},
		{"no session", func(t *testing.T, svc *Service, agent *fakeAgent) error {
			t.Helper()
			agent.newErr = failed
			_, err := svc.Start(t.Context(), "", t.TempDir(), true)
			return err
		}},
		{"its first message refused", func(t *testing.T, svc *Service, _ *fakeAgent) error {
			t.Helper()
			id, err := svc.Start(t.Context(), "", t.TempDir(), true)
			testcheck.NoErr(t, err)
			testcheck.NoErr(t, svc.Unstart(t.Context(), id))
			return failed
		}},
		{"a move", func(t *testing.T, svc *Service, agent *fakeAgent) error {
			t.Helper()
			c := startChat(t, svc, t.TempDir())
			agent.mu.Lock()
			agent.newErr = failed
			agent.mu.Unlock()
			err := svc.Move(t.Context(), c.id, t.TempDir(), true)
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.record.Worktree != nil || len(c.record.EarlierWorktrees) != 0 {
				t.Errorf("the chat that didn't move has %+v, %+v", c.record.Worktree, c.record.EarlierWorktrees)
			}
			return err
		}},
	} {
		for _, used := range []bool{false, true} {
			name := tc.name
			agent, sessions := &fakeAgent{}, &memSessions{}
			wts := &droppedWorktrees{dir: t.TempDir()}
			if used {
				name += ", in use"
				wts.added = func(folder string) { sessions.worksIn(filepath.Join(folder, "web")) }
			}
			svc := newService(t, []Kind{{Harness: testHarness{Name: "fake"}, Launch: agent.launch}}, Options{Worktrees: wts, Sessions: sessions})
			if err := tc.fail(t, svc, agent); !errors.Is(err, failed) {
				t.Errorf("%s: %v", name, err)
			}
			wts.dropped(t, name, !used, !used)
		}
	}
}

// After an empty chat moves, Delete still needs the old worktree record
// if the worktree or its branch remains.
func TestAMoveKeepsOnRecordTheWorktreeThatStays(t *testing.T) {
	for _, tc := range []struct {
		name             string
		state            model.WorktreeState
		use              model.BranchUse
		worktree, branch bool // which go
	}{
		{"unused", model.WorktreeState{}, model.BranchUse{OnIt: true}, true, true},
		{"its branch gone", model.WorktreeState{BranchGone: true}, model.BranchUse{}, true, false},
		{"its branch in another worktree", model.WorktreeState{}, model.BranchUse{Elsewhere: true}, false, false},
	} {
		wts := &droppedWorktrees{dir: t.TempDir(), state: tc.state, use: tc.use}
		agent := &fakeAgent{}
		svc := newService(t, []Kind{{Harness: testHarness{Name: "fake"}, Launch: agent.launch}}, Options{Worktrees: wts})
		id, err := svc.Start(t.Context(), "", t.TempDir(), true)
		testcheck.NoErr(t, err)
		testcheck.NoErr(t, svc.Move(t.Context(), id, t.TempDir(), false))
		wts.dropped(t, tc.name, tc.worktree, tc.branch)
		c := svc.opened(id)
		c.mu.Lock()
		now, earlier := c.record.Worktree, slices.Clone(c.record.EarlierWorktrees)
		c.mu.Unlock()
		if now != nil || (len(earlier) == 0) != tc.worktree || len(earlier) > 0 && earlier[0].Path != wts.made[0].Path {
			t.Errorf("%s: the chat is in %+v, earlier %+v", tc.name, now, earlier)
		}
	}
}

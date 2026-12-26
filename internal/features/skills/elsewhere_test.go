package skills

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A project whose .agents/skills is a link to its .claude/skills has one set of
// skills. An agent that doesn't follow the link has them once on its page, as its
// own, which it can delete, and not again as shared ones.
func TestOneSetOfSkillsThroughALink(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	repo := filepath.Join(dir, "bakery")
	proof := filepath.Join(repo, ".claude", "skills", "proof")
	testcheck.Write(t, filepath.Join(proof, "SKILL.md"), "Weigh it.")
	testcheck.Link(t, filepath.Dir(proof), filepath.Join(repo, ".agents", "skills"))
	calls := &[]string{}
	claude := &fakeClaude{name: "claude", calls: calls, list: model.Skills{Skills: []model.Skill{{Name: "proof", Source: "project", Path: proof, State: "on"}}}}
	deshi := &fakeReader{name: "deshi", calls: calls, list: model.Skills{Skills: []model.Skill{
		{Name: "proof", Source: "shared", Path: filepath.Join(repo, ".agents", "skills", "proof"), State: "on"}}}}
	svc := New([]string{"codex", "claude", "deshi"}, map[string]Reader{"codex": &fakeReader{name: "codex", calls: calls}, "claude": claude, "deshi": deshi},
		func([]string, []string, string) error { return nil }, func(_ context.Context, _, _ []string, path string) error {
			*calls = append(*calls, "trash "+path)
			return nil
		})
	for agent, want := range map[string][]string{"codex": {}, "claude": {"project proof"}, "deshi": {"shared proof deshi:on"}} {
		l, err := svc.List(t.Context(), agent, repo)
		testcheck.NoErr(t, err)
		if got := show(l.Skills); !slices.Equal(got, want) {
			t.Errorf("%s's page has %q, want %q", agent, got, want)
		}
	}
	testcheck.NoErr(t, svc.Trash(t.Context(), "claude", repo, proof))
	if !slices.Equal(*calls, []string{"trash " + proof}) {
		t.Errorf("claude's own: %q", *calls)
	}
}

// Where a worktree has no .agents/skills, Deshi reads the main checkout's. A Delete
// from the worktree's page would take the skill from every agent there, so it is
// only on the main checkout's own page. A worktree can be inside the main checkout.
func TestAWorktreeDoesNotDeleteTheMainCheckoutsSkills(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	repo := filepath.Join(dir, "bakery")
	proof := filepath.Join(repo, ".agents", "skills", "proof")
	testcheck.Write(t, filepath.Join(proof, "SKILL.md"), "Weigh it.")
	testcheck.Write(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main")
	calls := &[]string{}
	deshi := &fakeReader{name: "deshi", calls: calls, list: model.Skills{Skills: []model.Skill{{Name: "proof", Source: "shared", Path: proof, State: "on"}}}}
	svc := New([]string{"codex", "deshi"}, map[string]Reader{"codex": &fakeReader{name: "codex", calls: calls}, "deshi": deshi},
		func([]string, []string, string) error { return nil }, func(_ context.Context, _, _ []string, path string) error {
			*calls = append(*calls, "trash "+path)
			return nil
		})
	for _, worktree := range []string{filepath.Join(dir, "rye"), filepath.Join(repo, ".claude", "worktrees", "rye")} {
		testcheck.Write(t, filepath.Join(worktree, ".git"), "gitdir: "+repo+"/.git/worktrees/rye")
		folder := filepath.Join(worktree, "pages")
		testcheck.Write(t, filepath.Join(folder, "rye.md"), "Rye")
		l, err := svc.List(t.Context(), "deshi", folder)
		testcheck.NoErr(t, err)
		if len(l.Skills) != 1 || !l.Skills[0].NoTrash || !strings.Contains(l.Skills[0].TrashWhy, "it is in the main checkout") {
			t.Errorf("from %s: %+v", folder, l.Skills)
		}
		if l, err := svc.List(t.Context(), "codex", folder); err != nil || len(l.Skills) != 0 {
			t.Errorf("codex, which doesn't read it, has %+v, %v", l.Skills, err)
		}
		if err := svc.Trash(t.Context(), "deshi", folder, proof); err == nil || len(*calls) > 0 {
			t.Errorf("from %s: %v, moved %q", folder, err, *calls)
		}
	}
	testcheck.NoErr(t, svc.Trash(t.Context(), "deshi", filepath.Join(repo, "pages"), proof))
	if !slices.Equal(*calls, []string{"trash " + proof}) {
		t.Errorf("from the main checkout: %q", *calls)
	}
}

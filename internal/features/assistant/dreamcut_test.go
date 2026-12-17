package assistant

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// stuckCut is a rig whose dream was stopped and whose "Dream,
// interrupted" commit failed: the dream stays in progress. Its git
// commits normally from then on; its next dream's turn runs next.
func stuckCut(t *testing.T, next func(r *rig) (string, error)) (*rig, *numberedGit) {
	t.Helper()
	var r *rig
	first := true
	r, _, g := dreamRig(t, func(context.Context, string) (string, error) {
		if first {
			first = false
			return "", errors.New("agent exited")
		}
		return next(r)
	})
	g.fail = func(msg string) bool { return msg == "Dream, interrupted" }
	putHome(t, r, "chat/2026-12-13.md", "## 10:30 User\nCall the mill.\n\n")
	if _, err := r.s.Dream(t.Context(), false, func() {}); err == nil {
		t.Fatal("no error")
	}
	if !r.s.current().DreamInProgress {
		t.Fatal("the cut ended though its commit failed")
	}
	g.fail = nil
	return r, g
}

// The next dream cuts a dream left in progress before its "Before
// dream" commit, which would take the cut turn's change in as the
// user's; the cut is kept, shared.
func TestDreamCutsAStuckDreamFirst(t *testing.T) {
	r, g := stuckCut(t, func(*rig) (string, error) { return "Done.", nil })
	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	want := []string{"Start", "Before dream", "Dream, interrupted", "Before dream", "Dream 2026-12-14"}
	if got := g.messages(); !slices.Equal(got, want) {
		t.Errorf("commits %v, want %v", got, want)
	}
	recs := readDreamsOf(t, r)
	if len(recs) != 2 || !recs[0].Interrupted || !recs[0].Shared || recs[1].Interrupted || recs[0].Run == recs[1].Run {
		t.Errorf("dreams.json %+v", recs)
	}
}

// A dream left in progress whose cut fails again keeps the next one
// from beginning: no "Before dream" takes its change in.
func TestDreamWontBeginOverAStuckCut(t *testing.T) {
	r, g := stuckCut(t, func(*rig) (string, error) { return "Done.", nil })
	g.fail = func(msg string) bool { return msg == "Dream, interrupted" }
	if _, err := r.s.Dream(t.Context(), false, func() {}); !errors.Is(err, errEarlierDream) {
		t.Fatalf("err %v", err)
	}
	if got, want := g.messages(), []string{"Start", "Before dream"}; !slices.Equal(got, want) {
		t.Errorf("commits %v, want %v", got, want)
	}
}

// The home's checks try a failed cut again while no dream runs, so Undo,
// Restore and Nushi's writes aren't held off until the next start; a
// check while a dream runs leaves its progress alone.
func TestChecksCutAStuckDream(t *testing.T) {
	var during []bool
	r, g := stuckCut(t, func(r *rig) (string, error) {
		r.s.Check(context.Background())
		during = append(during, r.s.current().DreamInProgress)
		return "Done.", nil
	})
	r.s.Check(t.Context())
	if r.s.current().DreamInProgress {
		t.Fatal("still in progress after a check")
	}
	if got, want := g.messages(), []string{"Start", "Before dream", "Dream, interrupted"}; !slices.Equal(got, want) {
		t.Errorf("commits %v, want %v", got, want)
	}
	if recs := readDreamsOf(t, r); len(recs) != 1 || !recs[0].Interrupted || !recs[0].Shared {
		t.Errorf("dreams.json %+v", recs)
	}

	if _, err := r.s.Dream(t.Context(), false, func() {}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(during, []bool{true}) {
		t.Errorf("in progress during the dream's turn, after a check: %v", during)
	}
	want := []string{"Start", "Before dream", "Dream, interrupted", "Before dream", "Dream 2026-12-14"}
	if got := g.messages(); !slices.Equal(got, want) {
		t.Errorf("commits %v, want %v", got, want)
	}
}

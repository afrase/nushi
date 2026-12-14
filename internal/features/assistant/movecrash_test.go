package assistant

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// rename is the rig's rename: across volumes when cross is set.
func (r *moveRig) rename(cross bool) func(string, string) error {
	if cross {
		return r.crossVolume
	}
	return nil
}

// stepsOnly is a fault hook counting the move's steps only, not each
// file's copy: a recovery run's copy starts afresh, so a crash in it is
// the first run's again.
func stepsOnly(fault func(string) error) func(string) error {
	return func(step string) error {
		if strings.HasPrefix(step, "copied ") {
			return nil
		}
		return fault(step)
	}
}

// points counts the points a whole move passes, each file's copy too
// unless steps, on one volume or across two.
func points(t *testing.T, cross, steps bool) int {
	t.Helper()
	r, n := newMoveRig(t), 0
	count := func(string) error { n++; return nil }
	if steps {
		count = stepsOnly(count)
	}
	r.moved(t, moveHooks{fault: count, rename: r.rename(cross)})
	return n
}

// cutAt is a start on r whose move crashes at its nth point (fault
// wraps the hook), closed as a crash would leave it; hit says it
// crashed.
func (r *moveRig) cutAt(t *testing.T, n int, cross, steps bool) bool {
	t.Helper()
	fault, hit := faultAt(n)
	if steps {
		fault = stepsOnly(fault)
	}
	s := r.service(t, moveHooks{fault: fault, rename: r.rename(cross)})
	err := s.MoveHome(t.Context())
	s.Close() // the crash lets go of ~/.nushi's lock
	if *hit && !errors.Is(err, errCrash) {
		t.Fatalf("point %d: %v", n, err)
	}
	return *hit
}

// A move cut short at any point, on one volume or across two, finishes
// at the next start: one whole home at N, nothing lost or left over, the
// chat moved once and told once. Every step and every file's copy is a
// point.
func TestAMoveCutShortAnywhereFinishes(t *testing.T) {
	for _, cross := range []bool{false, true} {
		all := points(t, cross, false)
		if all < 5 {
			t.Fatalf("cross %v: only %d points", cross, all)
		}
		for n := 1; n <= all; n++ {
			t.Run(fmt.Sprintf("cross=%v/point=%d", cross, n), func(t *testing.T) {
				t.Parallel()
				r := newMoveRig(t)
				want := treeOf(t, r.o)
				if !r.cutAt(t, n, cross, false) {
					t.Fatalf("point %d of %d wasn't reached", n, all)
				}
				r.isMoved(t, r.moved(t, moveHooks{rename: r.rename(cross)}), want)
			})
		}
	}
}

// A start that finishes a cut-short move and is cut short itself, at any
// step, still leaves one whole home for the start after it.
func TestAMoveCutShortTwiceFinishes(t *testing.T) {
	for _, cross := range []bool{false, true} {
		steps := points(t, cross, true)
		for n := 1; n <= steps; n++ {
			t.Run(fmt.Sprintf("cross=%v/first=%d", cross, n), func(t *testing.T) {
				t.Parallel()
				for m := 1; ; m++ {
					r := newMoveRig(t)
					want := treeOf(t, r.o)
					if !r.cutAt(t, n, cross, true) {
						t.Fatalf("step %d of %d wasn't reached", n, steps)
					}
					again := r.cutAt(t, m, cross, true)
					r.isMoved(t, r.moved(t, moveHooks{rename: r.rename(cross)}), want)
					if !again {
						return
					}
				}
			})
		}
	}
}

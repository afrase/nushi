package assistant

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// check registers fn as one of the home's checks for the test.
func check(t *testing.T, fn func(ctx context.Context, s *Service)) {
	t.Helper()
	kept := onCheck
	onCheck = append(slices.Clone(onCheck), fn)
	t.Cleanup(func() { onCheck = kept })
}

// editSoul writes SOUL.md in the rig's home.
func (r *rig) editSoul(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, homeDir, soulFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The home's checks run SOUL.md's first, then the registered ones in
// order, from Check and at a turn's end; Tick runs none, and nothing runs
// while the assistant is off.
func TestHomeChecks(t *testing.T) {
	r := newRig(t)
	var ran []string
	check(t, func(_ context.Context, s *Service) { ran = append(ran, "first "+s.current().RollPending) })
	check(t, func(context.Context, *Service) { ran = append(ran, "second") })

	r.s.Check(t.Context())
	if len(ran) != 0 {
		t.Fatalf("checks ran while off: %q", ran)
	}
	r.on(t, "")
	r.editSoul(t, "# About me\n\nMika, product lead at Atlas.\n")
	r.s.Tick(t.Context(), r.clock.now())
	if len(ran) != 0 || r.s.current().RollPending != "" {
		t.Fatalf("Tick ran the checks: %q, pending %q", ran, r.s.current().RollPending)
	}
	r.s.Check(t.Context())
	// SOUL.md's check marked its roll before the first registered one ran.
	if want := []string{"first " + rollSoul, "second"}; !slices.Equal(ran, want) {
		t.Fatalf("Check ran %q, want %q", ran, want)
	}
	ran = nil
	r.ended("", "", false)
	if want := []string{"first " + rollSoul, "second"}; !slices.Equal(ran, want) {
		t.Errorf("a turn's end ran %q, want %q", ran, want)
	}
}

// idleNow is closed at once while no turn runs, stays open while one
// runs, and closes as the status shows it ended; a turn after that gets
// an open one again.
func TestIdleNow(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	closed := func(c <-chan struct{}) bool {
		select {
		case <-c:
			return true
		default:
			return false
		}
	}
	if !closed(r.s.idleNow()) {
		t.Fatal("no turn runs, but idleNow is open")
	}
	r.status(model.Status{Busy: true})
	busy := r.s.idleNow()
	if closed(busy) {
		t.Fatal("a turn runs, but idleNow is closed")
	}
	r.status(model.Status{Busy: true, Side: "side-1"}) // still busy: the same wait
	if r.s.idleNow() != busy || closed(busy) {
		t.Fatal("a status that keeps the turn running changed the wait")
	}
	done := make(chan struct{})
	go func() {
		<-busy
		close(done)
	}()
	r.status(model.Status{})
	<-done
	if !closed(r.s.idleNow()) {
		t.Error("idle again, but idleNow is open")
	}
	r.status(model.Status{Busy: true})
	if closed(r.s.idleNow()) {
		t.Error("the next turn's wait is closed already")
	}
}

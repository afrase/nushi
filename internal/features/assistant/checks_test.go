package assistant

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// editSoul writes SOUL.md in the rig's home.
func (r *rig) editSoul(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, homeDir, soulFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The home's checks run SOUL.md's first, then the others (options.json's
// among them), from Check and at a turn's end; Tick runs none, and
// nothing runs while the assistant is off.
func TestHomeChecks(t *testing.T) {
	r := newRig(t)
	r.on(t, "")
	r.editSoul(t, "# About me\n\nI run a small bakery and keep a vegetable garden.\n")
	putHome(t, r, optionsFile, `{"offers": false}`)
	r.s.Tick(t.Context(), r.clock.now())
	if !r.s.OffersOn() || r.s.current().RollPending != "" {
		t.Fatalf("Tick ran the checks: offers on %v, pending %q", r.s.OffersOn(), r.s.current().RollPending)
	}
	r.s.Check(t.Context())
	// SOUL.md's check marked its roll before options.json's read did.
	if r.s.OffersOn() || r.s.current().RollPending != rollSoul {
		t.Fatalf("Check: offers on %v, pending %q", r.s.OffersOn(), r.s.current().RollPending)
	}
	putHome(t, r, optionsFile, `{"offers": true}`)
	r.ended("", "", false)
	if !r.s.OffersOn() {
		t.Error("a turn's end didn't run the checks")
	}
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	putHome(t, r, optionsFile, `{"offers": false}`)
	r.s.Check(t.Context())
	if !r.s.OffersOn() {
		t.Error("the checks ran while off")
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

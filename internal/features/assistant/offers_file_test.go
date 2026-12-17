package assistant

import (
	"sync"
	"testing"
)

// keptValues records what KeepOffersIn hands on.
type keptValues struct {
	mu   sync.Mutex
	list []bool
}

func (k *keptValues) add(on bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.list = append(k.list, on)
}

func (k *keptValues) get() []bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]bool(nil), k.list...)
}

// The settings file's value (UseOffers) writes options.json while the
// assistant is on, read back as a check does: a roll, the clients told,
// and the new value handed to KeepOffersIn, whose own check finds the
// file has it already. The same value again writes nothing.
func TestUseOffersWhileOn(t *testing.T) {
	r := offersRig(t)
	var kept keptValues
	r.s.KeepOffersIn(kept.add)
	r.s.UseOffers(false)
	if got := read(t, r, optionsFile); got != "{\"offers\": false}\n" {
		t.Fatalf("options.json %q", got)
	}
	if r.s.OffersOn() || r.s.current().RollPending != rollOffers {
		t.Fatalf("offers on %v, pending %q", r.s.OffersOn(), r.s.current().RollPending)
	}
	if got := r.published(); len(got) != 1 || !got[0].OffersOff {
		t.Fatalf("published %+v", got)
	}
	if got := kept.get(); len(got) != 1 || got[0] {
		t.Fatalf("kept %v", got)
	}
	putHome(t, r, optionsFile, "{\"offers\": false, \"mine\": 1}\n")
	r.s.UseOffers(false)
	if got := read(t, r, optionsFile); got != "{\"offers\": false, \"mine\": 1}\n" {
		t.Errorf("the same value wrote %q", got)
	}
}

// The agent's write of options.json, read at a check, is handed to
// KeepOffersIn for the settings file; a read that changes nothing, or a
// file that doesn't read, hands nothing.
func TestOffersKeptForTheSettingsFile(t *testing.T) {
	r := offersRig(t)
	var kept keptValues
	r.s.KeepOffersIn(kept.add)
	r.s.Check(t.Context())
	putHome(t, r, optionsFile, `{"offers": false}`)
	r.s.Check(t.Context())
	r.s.Check(t.Context())
	putHome(t, r, optionsFile, `{"offers": fals`)
	r.s.Check(t.Context())
	putHome(t, r, optionsFile, `{"offers": true}`)
	r.s.Check(t.Context())
	if got := kept.get(); len(got) != 2 || got[0] || !got[1] {
		t.Errorf("kept %v, want false then true", got)
	}
}

// While the assistant is off, the settings file's value is kept and
// nothing is written in the home; Turn on writes options.json with it,
// over the home's file that still says the old value.
func TestUseOffersWhileOff(t *testing.T) {
	r := offersRig(t)
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	r.s.UseOffers(false)
	if !r.s.State().OffersOff {
		t.Fatal("the switch wasn't kept while off")
	}
	if got := read(t, r, optionsFile); got != "{\"offers\": true}\n" {
		t.Fatalf("options.json written while off: %q", got)
	}
	r.on(t, "")
	if got := read(t, r, optionsFile); got != "{\"offers\": false}\n" {
		t.Errorf("Turn on wrote %q", got)
	}
	r.s.Check(t.Context())
	if r.s.OffersOn() {
		t.Error("the home's old value came back")
	}
}

// A value the settings file gave while the home was held is written to
// options.json at the first check once it isn't, with a roll, rather
// than the home's old value read over it and handed back to the
// settings file; it holds across a restart.
func TestUseOffersWhileHeld(t *testing.T) {
	r := offersRig(t)
	var kept keptValues
	r.s.KeepOffersIn(kept.add)
	home := r.s.homePath()
	r.s.home.Store(&homeIn{path: home, held: "partway through its move"})
	r.s.UseOffers(false)
	if r.s.OffersOn() {
		t.Fatal("the switch wasn't kept while held")
	}
	r.s.Close()
	r.open(t) // fixed and started again: the home isn't held
	r.s.KeepOffersIn(kept.add)
	r.s.Check(t.Context())
	if got := read(t, r, optionsFile); got != "{\"offers\": false}\n" {
		t.Errorf("options.json %q after the first check", got)
	}
	if r.s.OffersOn() || r.s.current().OffersOwed || r.s.current().RollPending != rollOffers {
		t.Errorf("offers on %v, owed %v, pending %q", r.s.OffersOn(), r.s.current().OffersOwed, r.s.current().RollPending)
	}
	if got := kept.get(); len(got) != 0 {
		t.Errorf("handed %v to the settings file", got)
	}
}

// A newer value written to options.json (the switch on the page) wins
// over the one owed it.
func TestSetOffersPaysWhatWasOwed(t *testing.T) {
	r := offersRig(t)
	home := r.s.homePath()
	r.s.home.Store(&homeIn{path: home, held: "partway through its move"})
	r.s.UseOffers(false)
	r.s.home.Store(&homeIn{path: home})
	if _, err := r.s.SetOffers(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if got := read(t, r, optionsFile); got != "{\"offers\": true}\n" || !r.s.OffersOn() || r.s.current().OffersOwed {
		t.Errorf("options.json %q, on %v, owed %v", got, r.s.OffersOn(), r.s.current().OffersOwed)
	}
}

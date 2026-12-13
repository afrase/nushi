package assistant

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// published are the Assistant events the rig's service sent.
func (r *rig) published() []model.Assistant {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []model.Assistant
	for _, e := range r.events {
		if e.Assistant != nil {
			out = append(out, *e.Assistant)
		}
	}
	return out
}

// offersRig is a rig turned on, with what Turn on published forgotten.
func offersRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.on(t, "")
	r.mu.Lock()
	r.events = nil
	r.mu.Unlock()
	return r
}

// Turn on writes options.json with offers on, and a first read of it,
// equal to the switch as it stands (nil is on), marks no roll and
// publishes nothing.
func TestOffersFirstReadChangesNothing(t *testing.T) {
	r := offersRig(t)
	if got := read(t, r, optionsFile); got != "{\"offers\": true}\n" {
		t.Fatalf("options.json %q", got)
	}
	r.s.Check(t.Context())
	st := r.s.current()
	if st.Offers != nil || st.RollPending != "" || len(r.published()) != 0 {
		t.Errorf("offers %v, pending %q, published %+v", st.Offers, st.RollPending, r.published())
	}
	if !r.s.OffersOn() || r.s.State().OffersOff {
		t.Error("offers aren't on")
	}
}

// The agent writing "offers": false is read at the next check, kept,
// marks a roll that waits for quiet and reaches the clients; reading it
// again changes nothing. A turn's end reads it too.
func TestOffersSwitchedByTheAgent(t *testing.T) {
	r := offersRig(t)
	putHome(t, r, optionsFile, `{"offers": false}`)
	r.s.Check(t.Context())
	st := r.s.current()
	if st.Offers == nil || *st.Offers || st.RollPending != rollOffers || r.s.OffersOn() {
		t.Fatalf("offers %v, pending %q", st.Offers, st.RollPending)
	}
	if got := r.published(); len(got) != 1 || !got[0].OffersOff || got[0].OffersProblem != "" {
		t.Fatalf("published %+v", got)
	}
	r.s.Check(t.Context())
	if len(r.published()) != 1 {
		t.Errorf("a read with no change published %+v", r.published())
	}
	putHome(t, r, optionsFile, "{\"offers\": true, \"later\": 1}\n")
	r.ended("", "", false)
	if got := r.published(); len(got) != 2 || got[1].OffersOff || !r.s.OffersOn() {
		t.Errorf("on again at a turn's end: published %+v", got)
	}
}

// A file that doesn't read keeps the last good value and says why, once;
// a good read clears it.
func TestOffersUnreadableKeepsTheLastValue(t *testing.T) {
	for _, c := range []struct{ text, words string }{
		{`{"offers": fals`, "Can't read options.json: unexpected end of JSON input"},
		{`{"offers": "no"}`, `Can't read options.json: "offers" is not true or false`},
		{`{"offer": false}`, `Can't read options.json: it has no "offers": true or false`},
		{`[]`, `Can't read options.json: "offers" is not true or false`},
	} {
		r := offersRig(t)
		putHome(t, r, optionsFile, `{"offers": false}`)
		r.s.Check(t.Context())
		putHome(t, r, optionsFile, c.text)
		r.s.Check(t.Context())
		r.s.Check(t.Context())
		a := r.s.State()
		if !a.OffersOff || a.OffersProblem != c.words {
			t.Fatalf("%s: off %v, problem %q", c.text, a.OffersOff, a.OffersProblem)
		}
		if got := r.published(); len(got) != 2 || got[1].OffersProblem != c.words {
			t.Fatalf("%s: published %+v", c.text, got)
		}
		putHome(t, r, optionsFile, `{"offers": false}`)
		r.s.Check(t.Context())
		if got := r.published(); len(got) != 3 || got[2].OffersProblem != "" || !got[2].OffersOff {
			t.Errorf("%s: fixed, published %+v", c.text, got)
		}
	}
}

// A folder in options.json's place is a file that doesn't read.
func TestOffersNotAFile(t *testing.T) {
	r := offersRig(t)
	if err := os.Remove(filepath.Join(r.dir, homeDir, optionsFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(r.dir, homeDir, optionsFile), 0o700); err != nil {
		t.Fatal(err)
	}
	r.s.Check(t.Context())
	if a := r.s.State(); a.OffersOff || !strings.HasPrefix(a.OffersProblem, "Can't read options.json: ") {
		t.Errorf("state %+v", a)
	}
}

// SetOffers writes the file whole and reads it back: off, then on again,
// and a broken file written over (the app's Restore).
func TestSetOffers(t *testing.T) {
	r := offersRig(t)
	a, err := r.s.SetOffers(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !a.OffersOff || read(t, r, optionsFile) != "{\"offers\": false}\n" || r.s.current().RollPending != rollOffers {
		t.Fatalf("state %+v, file %q", a, read(t, r, optionsFile))
	}
	putHome(t, r, optionsFile, "not json")
	r.s.Check(t.Context())
	a, err = r.s.SetOffers(t.Context(), !r.s.State().OffersOff)
	if err != nil {
		t.Fatal(err)
	}
	if !a.OffersOff || a.OffersProblem != "" || read(t, r, optionsFile) != "{\"offers\": false}\n" {
		t.Errorf("restored: state %+v", a)
	}
	if a, err = r.s.SetOffers(t.Context(), true); err != nil || a.OffersOff {
		t.Errorf("on again: %+v, %v", a, err)
	}
}

// While the assistant is off nothing writes options.json: SetOffers is
// refused, a check doesn't run, and a roll's starters aren't written.
// The next Turn on writes it, with the switch as it last read.
func TestNoOptionsWrittenWhileOff(t *testing.T) {
	r := offersRig(t)
	if _, err := r.s.SetOffers(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(r.dir, homeDir, optionsFile)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Set(t.Context(), false, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.SetOffers(t.Context(), true); !errors.Is(err, errOff) {
		t.Errorf("SetOffers while off: %v", err)
	}
	r.s.Check(t.Context())
	restore, err := r.s.PrepareRoll("chat-a1")
	if err != nil {
		t.Fatal(err)
	}
	restore()
	if _, err := os.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("options.json written while off: %v", err)
	}
	r.on(t, "")
	if got := read(t, r, optionsFile); got != "{\"offers\": false}\n" {
		t.Errorf("Turn on wrote %q", got)
	}
}

// A missing options.json reads as on, and the next roll's starters
// write it; a home that is gone is left alone.
func TestOffersMissingFile(t *testing.T) {
	r := offersRig(t)
	putHome(t, r, optionsFile, `{"offers": false}`)
	r.s.Check(t.Context())
	home := filepath.Join(r.dir, homeDir)
	if err := os.Rename(home, home+"-gone"); err != nil {
		t.Fatal(err)
	}
	r.s.checkOffers() // alone: Check's first step puts the home back
	if r.s.OffersOn() || r.s.State().OffersProblem != "" {
		t.Fatalf("a gone home changed the switch: %+v", r.s.State())
	}
	if err := os.Rename(home+"-gone", home); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, optionsFile)); err != nil {
		t.Fatal(err)
	}
	r.s.Check(t.Context())
	if !r.s.OffersOn() {
		t.Fatal("a missing options.json isn't on")
	}
	restore, err := r.s.PrepareRoll("chat-a1")
	if err != nil {
		t.Fatal(err)
	}
	_ = restore
	if got := read(t, r, optionsFile); got != "{\"offers\": true}\n" {
		t.Errorf("the roll wrote %q", got)
	}
}

// Checks at once (a tick and a turn's end) see one change between them:
// one event and one roll, whichever ran first.
func TestOffersChecksAtOnce(t *testing.T) {
	r := offersRig(t)
	putHome(t, r, optionsFile, `{"offers": false}`)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { r.s.Check(t.Context()) })
	}
	wg.Wait()
	if got := r.published(); len(got) != 1 || !got[0].OffersOff {
		t.Errorf("published %+v", got)
	}
	if st := r.s.current(); st.RollPending != rollOffers || st.Offers == nil || *st.Offers {
		t.Errorf("state %+v", st)
	}
}

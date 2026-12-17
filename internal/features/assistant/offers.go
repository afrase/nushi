package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"github.com/afrase/nushi/internal/model"
)

// Offers (spec 3.7, 9.3): the agent ends a reply with up to three
// <offer> lines, which only the app parses and draws as buttons. The
// switch is the home's options.json, a file the agent writes when the
// user asks (ADR 0168's beta 2 amendment), and the settings file's
// assistant.offers too (ADR 0166's 2026-12-15 amendment): the daemon
// gives the service the file's value (UseOffers), and a new value read
// from options.json goes to the file (KeepOffersIn). Its value reaches
// the clients on Assistant at once and the agent from its next session,
// whose AGENTS.md has "Next steps" only while offers are on.

// optionsFile is the home's options file, which holds the Offers switch.
const optionsFile = "options.json"

// errOff refuses a change the assistant can't take while it is off.
var errOff = errors.New("the assistant is off")

// options is options.json as Nushi reads it: Offers is nil when the key
// is missing. Other keys are ignored, and Nushi writes the file whole
// with this one key.
type options struct {
	Offers *bool `json:"offers"`
}

// optionsText is options.json as Nushi writes it, offers on or off.
func optionsText(on bool) string { return fmt.Sprintf("{\"offers\": %t}\n", on) }

func init() { //nolint:gochecknoinits // adds the Offers read to the home's checks through onCheck, the seam assistant.go keeps for it
	onCheck = append(onCheck, func(_ context.Context, s *Service) { s.checkOffers() })
}

// OffersOn says the agent's replies end with offers: options.json as it
// last read well, on until it reads "offers": false. The scheduler posts
// no missed-run notice while it is off.
func (s *Service) OffersOn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return offersOn(s.st)
}

// offersOn is the effective Offers switch of st: nil is on.
func offersOn(st state) bool { return st.Offers == nil || *st.Offers }

// errOffersDreaming refuses the switch while the dream runs: the write
// would land in the dream's commit, and Undo last dream would take it
// back.
var errOffersDreaming = errors.New("The dream is running. Change it when it ends.") //nolint:revive // shown as it is

// SetOffers writes options.json with offers on or off, which also
// writes a broken file again (the app's Restore sends the last good
// value), then reads it as a check does. Refused while the assistant is
// off, as nothing is written in the home then, and while the dream runs
// (dreamRuns).
func (s *Service) SetOffers(_ context.Context, on bool) (model.Assistant, error) {
	s.setMu.Lock() // a Turn off can't come between the check and the write
	defer s.setMu.Unlock()
	if !s.current().On {
		return s.State(), errOff
	}
	s.homeMu.Lock()
	if s.dreamRuns() {
		s.homeMu.Unlock()
		return s.State(), errOffersDreaming
	}
	err := s.writeHomeLocked(optionsFile, []byte(optionsText(on)))
	s.homeMu.Unlock()
	if err != nil {
		return s.State(), fmt.Errorf("writing options.json: %w", err)
	}
	s.offersPaid()
	s.checkOffers()
	return s.State(), nil
}

// KeepOffersIn gives the service what takes each new value of the
// switch read from options.json (the agent's write, the switch's, a
// Restore) to the settings file. It is called with no lock of the
// service's held, and must not wait on one.
func (s *Service) KeepOffersIn(kept func(on bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.offersKept = kept
}

// UseOffers takes the settings file's value of the switch: while the
// assistant is on, options.json is written with it and read as a check
// does; while it is off, nothing is written in the home, and the value
// is kept for Turn on, which writes options.json with it
// (writeStartersLocked). The settings file's lock is held as it runs,
// so it takes neither setMu (a Turn on may hold it for seconds) nor
// anything that edits the file. The file's value can't be refused: one
// written while the dream runs marks the run shared (shared.go).
func (s *Service) UseOffers(on bool) {
	if s.OffersOn() == on {
		return
	}
	if !s.current().On || s.held() {
		if err := s.update(func(st *state) { st.Offers, st.OffersOwed = &on, true }); err != nil {
			slog.Warn("the assistant's Offers switch wasn't kept", "err", err)
			return
		}
		a := s.State()
		s.publish(model.Event{Assistant: &a})
		return
	}
	s.homeMu.Lock()
	if s.dreamRuns() {
		s.undo.shared.Store(true)
	}
	err := s.writeHomeLocked(optionsFile, []byte(optionsText(on)))
	s.homeMu.Unlock()
	if err != nil {
		slog.Warn("writing the assistant's options.json", "err", err)
		if err := s.update(func(st *state) { st.Offers, st.OffersOwed = &on, true }); err != nil {
			slog.Warn("the assistant's Offers switch wasn't kept", "err", err)
		}
		a := s.State()
		s.publish(model.Event{Assistant: &a})
		return
	}
	s.offersPaid()
	s.checkOffers()
}

// offersPaid says options.json was just written with a newer value than
// the one it was owed (OffersOwed), which the next check must not write
// over it.
func (s *Service) offersPaid() {
	s.mu.Lock()
	owed := s.st.OffersOwed
	s.mu.Unlock()
	if !owed {
		return
	}
	if err := s.update(func(st *state) { st.OffersOwed = false }); err != nil {
		slog.Warn("the assistant's Offers switch wasn't kept", "err", err)
	}
}

// checkOffers reads options.json and keeps what it says: a value that
// differs from the effective one is kept and marks a roll, so the next
// session's AGENTS.md follows it; a file that doesn't read keeps the last
// good value and sets OffersProblem. Either change is published. The
// read and the keep are one step under the home lock, so two checks at
// once (a tick and a turn's end) see one change between them. A home
// that is gone is left to its own check: its options.json reads again
// once the home is back. A value the file is owed (OffersOwed) is
// written first, and marks a roll as a change read would.
func (s *Service) checkOffers() {
	s.homeMu.Lock()
	paid := s.payOffersLocked()
	on, problem, ok := s.readOptions()
	changed, roll := false, false
	if ok {
		changed, roll = s.keepOffers(on, problem)
	}
	s.homeMu.Unlock()
	if paid {
		s.MarkRoll(rollOffers)
	}
	if roll {
		s.MarkRoll(rollOffers)
		s.mu.Lock()
		kept := s.offersKept
		s.mu.Unlock()
		if kept != nil {
			kept(on)
		}
	}
	if changed {
		a := s.State()
		s.publish(model.Event{Assistant: &a})
	}
}

// payOffersLocked writes options.json with the value it is owed
// (OffersOwed), and says whether that changed the file. Under the home
// lock.
func (s *Service) payOffersLocked() bool {
	s.mu.Lock()
	owed := s.st.OffersOwed
	s.mu.Unlock()
	if !owed {
		return false
	}
	root, err := s.openHome()
	if err != nil {
		return false // held or gone: owed still
	}
	defer root.Close() //nolint:errcheck // the write's error is logged
	wrote, err := s.offersToHomeLocked(root)
	if err != nil {
		slog.Warn("the assistant's Offers switch didn't reach options.json", "err", err)
	}
	return wrote
}

// readOptions reads options.json: what it says, or why it doesn't read.
// A missing file is on (the next starter write makes it); ok is false
// when the home itself is gone.
func (s *Service) readOptions() (on bool, problem string, ok bool) {
	home, err := s.homeFor()
	if err != nil {
		return false, "", false // held: as if gone
	}
	if _, err := os.Lstat(home); errors.Is(err, fs.ErrNotExist) {
		return false, "", false
	}
	data, err := s.readHome(optionsFile)
	switch {
	case err != nil:
		return false, "Can't read options.json: " + err.Error(), true
	case data == nil:
		return true, "", true
	}
	var o options
	if err := json.Unmarshal(data, &o); err != nil {
		if _, typed := errors.AsType[*json.UnmarshalTypeError](err); typed {
			return false, `Can't read options.json: "offers" is not true or false`, true
		}
		return false, "Can't read options.json: " + err.Error(), true
	}
	if o.Offers == nil {
		return false, `Can't read options.json: it has no "offers": true or false`, true
	}
	return *o.Offers, "", true
}

// keepOffers keeps a read of options.json: problem when it didn't read,
// else on. changed says what State answers changed; roll that the
// effective value did. Under the home lock.
func (s *Service) keepOffers(on bool, problem string) (changed, roll bool) {
	s.mu.Lock()
	changed = s.offersProblem != problem
	s.offersProblem = problem
	was := offersOn(s.st)
	s.mu.Unlock()
	if problem != "" || on == was {
		if changed && problem != "" {
			slog.Warn("the assistant's options.json didn't read", "problem", problem)
		}
		return changed, false
	}
	if err := s.update(func(st *state) { st.Offers = &on }); err != nil {
		slog.Warn("the assistant's Offers switch wasn't kept", "err", err)
		return changed, false
	}
	slog.Info("assistant offers", "on", on)
	return true, true
}

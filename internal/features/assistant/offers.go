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
// user asks (ADR 0168's beta 2 amendment), not a key of the settings
// file (ADR 0166). Its value reaches the clients on Assistant at once
// and the agent from its next session, whose AGENTS.md has "Next steps"
// only while offers are on.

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

// SetOffers writes options.json with offers on or off, which also
// writes a broken file again (the app's Restore sends the last good
// value), then reads it as a check does. Refused while the assistant is
// off: nothing is written in the home then.
func (s *Service) SetOffers(_ context.Context, on bool) (model.Assistant, error) {
	s.setMu.Lock() // a Turn off can't come between the check and the write
	defer s.setMu.Unlock()
	if !s.current().On {
		return s.State(), errOff
	}
	s.homeMu.Lock()
	err := s.writeHomeLocked(optionsFile, []byte(optionsText(on)))
	s.homeMu.Unlock()
	if err != nil {
		return s.State(), fmt.Errorf("writing options.json: %w", err)
	}
	s.checkOffers()
	return s.State(), nil
}

// checkOffers reads options.json and keeps what it says: a value that
// differs from the effective one is kept and marks a roll, so the next
// session's AGENTS.md follows it; a file that doesn't read keeps the last
// good value and sets OffersProblem. Either change is published. The
// read and the keep are one step under the home lock, so two checks at
// once (a tick and a turn's end) see one change between them. A home
// that is gone is left to its own check: its options.json reads again
// once the home is back.
func (s *Service) checkOffers() {
	s.homeMu.Lock()
	on, problem, ok := s.readOptions()
	changed, roll := false, false
	if ok {
		changed, roll = s.keepOffers(on, problem)
	}
	s.homeMu.Unlock()
	if roll {
		s.MarkRoll(rollOffers)
	}
	if changed {
		a := s.State()
		s.publish(model.Event{Assistant: &a})
	}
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

package daemon

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync/atomic"

	"github.com/afrase/nushi/internal/features/assistant"
	"github.com/afrase/nushi/internal/features/remote"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/usersettings"
)

// owned is a setting of the file that a service keeps in a file of its
// own too (remote access's switch and relay, in remote.json; the
// assistant's switch and agent, in its assistant.json, and its Offers
// switch, in its home's options.json; ADR 0166's
// amendments of 2026-12-15 and 2026-12-16): the file's value is given to
// it (use) as it changes and at start, in the order the settings are
// listed, and its own (have, as the file writes it) is moved into a file
// that has no such key.
type owned struct {
	id   string
	have func() json.RawMessage
	use  func(v json.RawMessage)
}

// ownedRemote is remote access's relay and switch as owned settings, the
// relay first: a change of both from the file turns it on at the new
// relay, with no link tried at the old one. Set writes what it changes into the file
// first (UseSettings), which then comes back through use: the switch
// always as true or false, the relay taken out for none.
func ownedRemote(set *usersettings.File, r *remote.Service) []owned {
	r.UseSettings(func(was, next model.RemoteSettings) error {
		var changes []usersettings.Change
		if next.On != was.On {
			changes = append(changes, usersettings.Change{ID: usersettings.RemoteOn, Value: json.RawMessage(strconv.FormatBool(next.On))})
		}
		if next.Relay != was.Relay {
			var v json.RawMessage // none: the key taken out
			if next.Relay != "" {
				v, _ = json.Marshal(next.Relay)
			}
			changes = append(changes, usersettings.Change{ID: usersettings.Relay, Value: v})
		}
		_, err := set.Edit(changes)
		return err
	})
	return []owned{{
		id: usersettings.Relay,
		have: func() json.RawMessage {
			if relayURL := r.Get().Relay; relayURL != "" {
				v, _ := json.Marshal(relayURL)
				return v
			}
			return json.RawMessage("null")
		},
		use: func(v json.RawMessage) {
			r.UseRelay(usersettings.Str(map[string]json.RawMessage{usersettings.Relay: v}, usersettings.Relay))
		},
	}, {
		id:   usersettings.RemoteOn,
		have: func() json.RawMessage { return json.RawMessage(strconv.FormatBool(r.Get().On)) },
		use: func(v json.RawMessage) {
			r.UseOn(usersettings.Bool(map[string]json.RawMessage{usersettings.RemoteOn: v}, usersettings.RemoteOn))
		},
	}}
}

// ownedOffers is the assistant's Offers switch as an owned setting. A
// new value read from options.json (the agent's write, the switch's)
// goes into the file on a goroutine of its own, the latest value only,
// until ctx ends: the assistant reads options.json under its own locks,
// and under the file's lock too (use), so an edit made there could wait
// on itself. One the file refuses (broken) waits for its next change.
func ownedOffers(ctx context.Context, set *usersettings.File, a *assistant.Service) owned {
	var latest atomic.Bool
	kept := make(chan struct{}, 1)
	a.KeepOffersIn(func(on bool) {
		latest.Store(on)
		select {
		case kept <- struct{}{}:
		default: // one is due already, and reads the latest
		}
	})
	go func() {
		w := offersWriter{set: set}
		var next <-chan struct{}
		for {
			select {
			case <-ctx.Done():
				return
			case <-kept:
				w.want(latest.Load())
			case <-next:
			}
			next = w.write()
		}
	}()
	return owned{
		id:   usersettings.Offers,
		have: func() json.RawMessage { return json.RawMessage(strconv.FormatBool(a.OffersOn())) },
		use: func(v json.RawMessage) {
			a.UseOffers(usersettings.Bool(map[string]json.RawMessage{usersettings.Offers: v}, usersettings.Offers))
		},
	}
}

// ownedAssistant is the assistant's switch and agent as owned settings,
// the agent first: a hand edit of both turns it on with that agent. The
// service applies the file's values on a goroutine of its own
// (assistant.RunWanted), as a Turn on can take seconds and use runs
// under the file's lock; its Set and SetAgent write their change into
// the file first (KeepSwitchIn), so a broken file refuses them.
func ownedAssistant(set *usersettings.File, a *assistant.Service) []owned {
	a.KeepSwitchIn(func(on *bool, agent string) error {
		var changes []usersettings.Change
		if on != nil {
			changes = append(changes, usersettings.Change{ID: usersettings.AssistantOn, Value: json.RawMessage(strconv.FormatBool(*on))})
		}
		// An agent the list doesn't name (a test's fake kind) stays out:
		// the file can't hold it.
		v, _ := json.Marshal(agent)
		if s, _ := usersettings.Lookup(usersettings.AssistantAgent); agent != "" && s.Check(v) == "" {
			changes = append(changes, usersettings.Change{ID: usersettings.AssistantAgent, Value: v})
		}
		_, err := set.Edit(changes)
		return err
	})
	return []owned{{
		id: usersettings.AssistantAgent,
		have: func() json.RawMessage {
			agent := a.State().Agent
			if agent == "" {
				agent = assistant.DefaultAgent
			}
			v, _ := json.Marshal(agent)
			return v
		},
		use: func(v json.RawMessage) {
			a.UseAgent(usersettings.Str(map[string]json.RawMessage{usersettings.AssistantAgent: v}, usersettings.AssistantAgent))
		},
	}, {
		id:   usersettings.AssistantOn,
		have: func() json.RawMessage { return json.RawMessage(strconv.FormatBool(a.State().On)) },
		use: func(v json.RawMessage) {
			a.UseOn(usersettings.Bool(map[string]json.RawMessage{usersettings.AssistantOn: v}, usersettings.AssistantOn))
		},
	}}
}

// offersWriter writes a value of the Offers switch read from
// options.json into the settings file, keeping it while the file
// refuses it (broken) for its next change: a value dropped there would
// leave the file saying otherwise, and put back over the switch at the
// next start (takeOwned).
type offersWriter struct {
	set *usersettings.File
	// pending is the value to write; nil for none.
	pending *bool
}

// want makes on the value to write.
func (w *offersWriter) want(on bool) { w.pending = &on }

// write writes the pending value, if any and the file doesn't have it
// already (a hand edit made meanwhile with it included): the channel to
// wait on for another try, nil when none is needed.
func (w *offersWriter) write() <-chan struct{} {
	if w.pending == nil {
		return nil
	}
	on := *w.pending
	if st, _ := w.set.State(); usersettings.Bool(st.Values, usersettings.Offers) == on {
		w.pending = nil
		return nil
	}
	after, err := w.set.Edit([]usersettings.Change{{ID: usersettings.Offers, Value: json.RawMessage(strconv.FormatBool(on))}})
	if err == nil {
		w.pending = nil
		return nil
	}
	slog.Warn("keeping the assistant's Offers switch in settings.json; trying again at its next change", "err", err)
	st, next := w.set.State()
	if st.Version != after.Version { // changed since the refusal: try now
		now := make(chan struct{})
		close(now)
		return now
	}
	return next
}

// takeOwned gives each owned setting's service the file's value at
// start, a value it can't take as its default; where the file has no
// such key, a value of the service's own that isn't the default is moved
// in, only where the file has none, as ADR 0166's move. A file that has
// never read leaves each service on its own value: the move waits for
// the next start.
func takeOwned(set *usersettings.File, settings []owned) {
	st, _ := set.State()
	if !st.Read {
		return
	}
	var moves []usersettings.Change
	for _, o := range settings {
		if st.Text.Has(o.id) {
			o.use(usersettings.Value(st.Values, o.id))
			continue
		}
		if s, _ := usersettings.Lookup(o.id); !s.IsDefault(o.have()) {
			moves = append(moves, usersettings.Change{ID: o.id, Value: o.have(), IfMissing: true})
		}
	}
	if len(moves) == 0 {
		return
	}
	if _, err := set.Edit(moves); err != nil {
		slog.Warn("moving a service's setting into settings.json", "err", err)
	}
}

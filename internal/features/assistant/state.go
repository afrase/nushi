package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"slices"

	"github.com/afrase/nushi/internal/atomicfile"
)

// state is assistant.json in <data>/assistant: the assistant's own kept
// state, written only by this package (ADR 0027, one writer a file) and
// read only by the daemon. Every field beta 1 needs is here, the dream's
// too (dream.go), so the file's shape changes in one place.
type state struct {
	// On says the assistant is turned on.
	On bool `json:"on"`
	// Chat is the assistant's one chat, kept while it is off so Turn on
	// takes it up again.
	Chat string `json:"chat,omitempty"`
	// Agent is the agent kind the chat runs on: fixed once the chat is
	// made, until the agent switch (beta 2).
	Agent string `json:"agent,omitempty"`
	// DataPath is the data folder the home was made in: one that differs
	// at a start is a copied data folder (beta 2 says so).
	DataPath string `json:"dataPath,omitempty"`
	// RollPending says why the chat's next roll is due ("soul",
	// "context", "dream"); "" when none is.
	RollPending string `json:"rollPending,omitempty"`
	// RollMarks counts the rolls marked, a reason already pending
	// included: a roll done clears RollPending only when none was marked
	// since it wrote AGENTS.md.
	RollMarks int `json:"rollMarks,omitempty"`
	// SoulHash is SOUL.md's hash as last seen ("sha256:<hex>", "" for a
	// missing file): a change marks a roll.
	SoulHash string `json:"soulHash,omitempty"`
	// DreamInProgress says a dream started and hasn't ended: found set at
	// a start, the daemon ended mid-dream.
	DreamInProgress bool `json:"dreamInProgress,omitempty"`
	// DreamTurn is the dream's turn in progress as its record starts
	// (run, start, days, rules, "Before dream"), so a turn cut short,
	// by an error or by the daemon's end, is kept as interrupted.
	DreamTurn *dreamRecord `json:"dreamTurn,omitempty"`
	// Written is the id of the chat's last item written to chat/, or
	// fromStart for a chat none of whose items were; "" in a state from
	// before it was kept, when only each turn as it ends is written.
	Written string `json:"written,omitempty"`
	// Dreamed is, by day file (its path in the home, "chat/2026-12-13.md"),
	// how many of its bytes the dream has taken.
	Dreamed map[string]int64 `json:"dreamed,omitempty"`
	// Picks are the chat's picks (config option ids to values) by agent
	// kind, kept at an agent switch so a switch back takes them up.
	Picks map[string]map[string]string `json:"picks,omitempty"`
	// Offers is options.json's "offers" as it last read well; nil is on,
	// so a first read of {"offers": true} changes nothing.
	Offers *bool `json:"offers,omitempty"`
	// TodoAsked is the list's day the stale question was last answered or
	// put off: no other is asked that day.
	TodoAsked string `json:"todoAsked,omitempty"`
	// TodoPicked is the list's day Nushi's rule last ran on: it picks
	// Today's three at most once a day.
	TodoPicked string `json:"todoPicked,omitempty"`
	// TodoAdds are the items chats added through todo_add on the list's
	// day it names, for the tool's daily limits; nil before the first.
	TodoAdds *todoAdds `json:"todoAdds,omitempty"`
}

// clone is st with its own copies of Dreamed, DreamTurn, Picks, Offers
// and TodoAdds.
func (st state) clone() state {
	st.Dreamed = maps.Clone(st.Dreamed)
	if st.DreamTurn != nil {
		turn := *st.DreamTurn
		turn.Days, turn.Offsets = slices.Clone(turn.Days), maps.Clone(turn.Offsets)
		st.DreamTurn = &turn
	}
	if st.Picks != nil {
		picks := make(map[string]map[string]string, len(st.Picks))
		for kind, p := range st.Picks {
			picks[kind] = maps.Clone(p)
		}
		st.Picks = picks
	}
	if st.Offers != nil {
		on := *st.Offers
		st.Offers = &on
	}
	if st.TodoAdds != nil {
		adds := *st.TodoAdds
		adds.PerChat = maps.Clone(adds.PerChat)
		st.TodoAdds = &adds
	}
	return st
}

// readState reads assistant.json at path. A missing file is the zero
// state (never turned on). One that doesn't parse is set aside and read
// as the zero state, so the daemon starts; the log says so.
func readState(path string) (state, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the assistant's own state file, beside its home
	if errors.Is(err, fs.ErrNotExist) {
		return state{}, nil
	}
	if err != nil {
		return state{}, fmt.Errorf("reading the assistant's state: %w", err)
	}
	var st state
	if err := json.Unmarshal(data, &st); err != nil {
		if _, err := atomicfile.SetAside(path, err); err != nil {
			return state{}, err
		}
		slog.Warn("the assistant's state didn't read; it starts turned off")
		return state{}, nil
	}
	return st, nil
}

// writeState writes st to path whole.
func writeState(path string, st state) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil { // a time out of JSON's range, in DreamTurn
		return fmt.Errorf("writing the assistant's state: %w", err)
	}
	if err := atomicfile.Replace(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("writing the assistant's state: %w", err)
	}
	return nil
}

// update changes the state with fn and writes it, under saveMu (a
// writer-only lock, held across the write so two changes land in order;
// taken after the home lock, never inside mu). The memory copy, and the
// snapshot RollFirst reads, change only once the file is written.
func (s *Service) update(fn func(*state)) error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.mu.Lock()
	next := s.st.clone()
	s.mu.Unlock()
	fn(&next)
	if err := writeState(s.path(stateFile), next); err != nil {
		return err
	}
	s.mu.Lock()
	s.st = next
	s.mu.Unlock()
	s.see(func(w *watch) {
		w.chat, w.pending, w.now = next.Chat, next.RollPending != "", immediate(next.RollPending)
	})
	return nil
}

// current is a copy of the state.
func (s *Service) current() state {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st.clone()
}

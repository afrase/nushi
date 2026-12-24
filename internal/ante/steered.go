package ante

import (
	"slices"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// steered is a message of the user's Ante took into a running turn.
type steered struct {
	id    string // its op's
	turn  string // the turn's
	after int    // the agent's whole messages of the turn before it
}

// steeredLocked notes a UserInput Ante echoes while a turn runs, but the
// turn's own: a message steered into it. One that comes after a turn cut
// short (its host died: no TurnEnd is saved) is noted too, and is no
// steer once its own turn starts (keepsLocked). One echoed while a text
// streams counts as before that text, as in Ante's log, so a session
// heard live and one read back hold the same.
func (s *session) steeredLocked(ev event) {
	if s.turn == nil || ev.Parent == s.turn.id {
		return
	}
	s.steers = append(s.steers, steered{id: ev.Parent, turn: s.turn.id, after: s.msg})
}

// The bridge's own notes, shown as messages of the agent's: Ante has none
// of them in its history. Each is named for an op's id, a command's own
// for its answer.
const (
	commandNote = "cmd-"
	imagesNote  = "images-"
)

func noteID(kind, op string) acp.MessageID { return acp.MessageID(kind + op) }

// noteOp is the op a note is named for; false for any other id.
func noteOp(id string) (string, bool) {
	op, ok := strings.CutPrefix(id, commandNote)
	if !ok {
		op, ok = strings.CutPrefix(id, imagesNote)
	}
	return op, ok && isOpID(op)
}

// place is where a message shown as the agent's is in the session: in or
// after a turn (its index in turns; -1 before the first), as the turn's
// message n, or, for one of the bridge's notes, by its op's id.
type place struct {
	turn, n int
	note    string
}

// placeLocked finds the message id. A note is after the last turn begun
// before it: ops' ids sort by time (opID), Ante's own front end's too, so
// this holds in a session read back, whose log has no word of most notes.
func (s *session) placeLocked(id string) (place, bool) {
	if op, ok := noteOp(id); ok {
		at := place{turn: len(s.turns) - 1, note: op}
		for at.turn >= 0 && s.turns[at.turn] > op {
			at.turn--
		}
		return at, true
	}
	turn, n := turnOf(id)
	i := slices.Index(s.turns, turn)
	return place{turn: i, n: n}, i >= 0
}

// keepsLocked says whether the whole turn at is in holds a message the
// client shows after at, next being the first of those. The client's word
// comes first, as its order isn't always Ante's: it shows a steered
// message as it is sent and a text where it began, while Ante has the
// message where it took it and the text where it ended. So a message
// known to be steered may be in the log just before the text it was sent
// into, and one that began its own turn is in no other, whatever was
// steered in before. Without that word, the client's order is the log's.
func (s *session) keepsLocked(at place, next model.ForkNext) bool {
	if at.turn < 0 || next == model.NextPrompt {
		return false
	}
	return slices.ContainsFunc(s.steers, func(st steered) bool {
		switch {
		case st.turn != s.turns[at.turn] || slices.Contains(s.turns, st.id): // the latter began its own turn after all
			return false
		case at.note != "":
			return st.id > at.note
		case next == model.NextSteered:
			return st.after >= at.n
		default:
			return st.after > at.n
		}
	})
}

// forkAtLocked is where Ante's fork cuts to end with the turn that has
// message after: at the next turn's input, or nowhere for the last turn
// or no message. Ante cuts only there (it refuses a steered input's id,
// docs/facts/ante.md), so a fork that would keep what the client shows as
// cut is refused (keepsLocked), and so is one at a message that isn't in
// the session: a whole copy would keep too much and say nothing.
func (s *session) forkAtLocked(after string, next model.ForkNext) (forkAt, error) {
	if after == "" {
		return forkAt{}, nil
	}
	at, ok := s.placeLocked(after)
	switch {
	case !ok:
		return forkAt{}, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Ante's history doesn't have the message to go back to"}
	case s.keepsLocked(at, next):
		return forkAt{}, &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: "Ante can only go back to the start of a turn, and this message was sent while it was working. Go back to the message that started the turn."}
	case at.turn+1 < len(s.turns):
		return forkAt{At: s.turns[at.turn+1]}, nil
	}
	return forkAt{}, nil
}

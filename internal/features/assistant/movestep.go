package assistant

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// step looks at the places and the journal and takes the move's next
// step: done says the move ended, with out where it left the home. Each
// step is on disk before the next one starts (move.go).
func (m *mover) step() (out moveOutcome, done bool, err error) {
	switch mv := m.ms.Move; {
	case mv == nil:
		return m.decide()
	case mv.Stage == stageVerified:
		return m.verified()
	default:
		return m.moving()
	}
}

// decide is the step with no move under way: a move done, nothing to
// move, a home at both places, N in the way, or a move to begin.
func (m *mover) decide() (moveOutcome, bool, error) {
	nHome := holdsHome(m.n)
	switch {
	case linksTo(m.o, m.n) || !isFolder(m.o) && !linkedFolder(m.o):
		// O is the link a move left, or nothing whole is there (a file or
		// a link to nothing): no home to move. O' left with no home at N
		// is a move whose journal was lost: resumed from O'.
		if isFolder(m.aside) && !nHome {
			return m.begin()
		}
		if exists(m.aside) {
			if err := os.RemoveAll(m.aside); err != nil {
				slog.Warn("the old home's copy wasn't removed", "err", err)
			}
		}
		return m.ended(stayed, ""), true, nil
	case nHome:
		return m.ended(both, ""), true, nil
	case !isFree(m.n):
		out, _, err := m.cannotNow(m.inTheWay())
		return out, true, err
	}
	return m.begin()
}

// inTheWay is why N, neither a home nor free, can't take one.
func (m *mover) inTheWay() error {
	fi, err := os.Lstat(m.n)
	switch {
	case err != nil:
		return writeReason(err, m.nushiShown)
	case fi.Mode()&fs.ModeSymlink != 0:
		return cannot("%s is a link Nushi won't replace", m.nushiShown)
	case !fi.IsDir():
		return cannot("%s is a file, not a folder", m.nushiShown)
	}
	return cannot("%s holds other files", m.nushiShown)
}

// begin writes the journal of a move from O to N.
func (m *mover) begin() (moveOutcome, bool, error) {
	m.ms.Move = &homeMove{From: m.o, To: m.n, Stage: stageMoving}
	if err := m.save(); err != nil {
		return moveOutcome{}, true, err
	}
	slog.Info("the assistant's home moves", "from", m.o, "to", m.n)
	return moveOutcome{}, false, m.hooks.faultAt("begun")
}

// moving is the step while the move is under way and N isn't verified:
// the rename of O, or of a link at O, or the copy of O'.
func (m *mover) moving() (moveOutcome, bool, error) {
	nHome := holdsHome(m.n)
	switch {
	case exists(m.aside) && nHome:
		// A home appeared at N meanwhile, not by this move: O' goes back.
		if !exists(m.o) {
			if err := m.hooks.renameNow(m.aside, m.o); err != nil {
				return m.heldDone(shortErr(err))
			}
		}
		return m.drop()
	case exists(m.aside):
		return m.copyStep()
	case nHome:
		return m.finish()
	case isFolder(m.o):
		return m.renameStep()
	case linkedFolder(m.o):
		return m.linkStep()
	}
	// Nothing of the home is left anywhere: deleted by hand. Recovery
	// puts it back at N.
	return m.drop()
}

// renameStep renames O to N; across volumes it sets O aside as O' for the
// copy instead.
func (m *mover) renameStep() (moveOutcome, bool, error) {
	if err := clearFree(m.n); err != nil {
		return m.give(writeReason(err, m.nushiShown))
	}
	err := m.hooks.renameNow(m.o, m.n)
	switch {
	case err == nil:
		syncDir(filepath.Dir(m.n))
		syncDir(filepath.Dir(m.o))
		return moveOutcome{}, false, m.hooks.faultAt("renamed")
	case !crossDevice(err):
		return m.give(writeReason(err, m.s.shown(filepath.Dir(m.n))))
	}
	if err := m.hooks.renameNow(m.o, m.aside); err != nil {
		return m.give(writeReason(err, m.s.shown(filepath.Dir(m.o))))
	}
	syncDir(filepath.Dir(m.o))
	return moveOutcome{}, false, m.hooks.faultAt("aside")
}

// linkStep makes N a link to where the link at O leads (by its absolute
// path: a relative one would lead elsewhere from N), and leaves O.
func (m *mover) linkStep() (moveOutcome, bool, error) {
	target, err := filepath.EvalSymlinks(m.o)
	if err == nil {
		err = clearFree(m.n)
	}
	if err == nil {
		err = os.Symlink(target, m.n)
	}
	if err != nil {
		return m.give(writeReason(err, m.nushiShown))
	}
	syncDir(filepath.Dir(m.n))
	return moveOutcome{}, false, m.hooks.faultAt("linked")
}

// copyStep copies O' into T afresh (a T left by a crash is never
// trusted), verifies it and marks the move verified. A copy that fails
// puts O' back as O.
func (m *mover) copyStep() (moveOutcome, bool, error) {
	start := time.Now()
	if err := os.RemoveAll(m.t); err != nil {
		return m.undoCopy(writeReason(err, m.nushiShown))
	}
	err := copyTree(m.aside, m.t, m.hooks)
	if errors.Is(err, errCrash) {
		return moveOutcome{}, true, err
	}
	if err == nil {
		if m.hooks.tamper != nil {
			m.hooks.tamper(m.t)
		}
		err = verifyTree(m.aside, m.t)
	}
	if err != nil {
		return m.undoCopy(err)
	}
	slog.Info("the assistant's home was copied to its new volume", "took", time.Since(start).Round(time.Millisecond))
	m.ms.Move.Stage = stageVerified
	if err := m.save(); err != nil {
		return moveOutcome{}, true, err
	}
	return moveOutcome{}, false, m.hooks.faultAt("verified")
}

// undoCopy drops a copy that failed with err and puts O' back as O: the
// home stays where it was. A rename back that fails holds the assistant.
func (m *mover) undoCopy(err error) (moveOutcome, bool, error) {
	if rerr := os.RemoveAll(m.t); rerr != nil {
		slog.Warn("the home's failed copy wasn't removed", "err", rerr)
	}
	if rerr := m.hooks.renameNow(m.aside, m.o); rerr != nil {
		return m.heldDone(shortErr(rerr))
	}
	syncDir(filepath.Dir(m.o))
	return m.give(err)
}

// verified is the step once the copy at T is verified: its rename to N.
func (m *mover) verified() (moveOutcome, bool, error) {
	switch {
	case exists(m.t):
		if err := clearFree(m.n); err != nil {
			return m.heldDone(shortErr(err))
		}
		if err := m.hooks.renameNow(m.t, m.n); err != nil {
			return m.heldDone(shortErr(err))
		}
		syncDir(filepath.Dir(m.n))
		return moveOutcome{}, false, m.hooks.faultAt("placed")
	case holdsHome(m.n):
		return m.finish()
	case exists(m.aside):
		m.ms.Move.Stage = stageMoving // the copy is gone: made again from O'
		if err := m.save(); err != nil {
			return moveOutcome{}, true, err
		}
		return moveOutcome{}, false, nil
	}
	return m.drop()
}

// finish ends a move whose home is whole at N: O left as a link to N
// where links are, then the journal cleared and the move kept as done
// in one write, then O' and T removed.
func (m *mover) finish() (moveOutcome, bool, error) {
	if linksLeftBehind && !exists(m.o) {
		if err := os.Symlink(m.n, m.o); err != nil {
			slog.Warn("the old home's place wasn't linked to the new one", "err", err)
		}
		syncDir(filepath.Dir(m.o))
	}
	if err := m.hooks.faultAt("left a link"); err != nil {
		return moveOutcome{}, true, err
	}
	m.ms.Move, m.ms.Moved = nil, &homeMove{From: m.o, To: m.n}
	if err := m.save(); err != nil {
		return moveOutcome{}, true, err
	}
	if err := m.hooks.faultAt("done"); err != nil {
		return moveOutcome{}, true, err
	}
	for _, left := range []string{m.aside, m.t} {
		if err := os.RemoveAll(left); err != nil {
			slog.Warn("a leftover of the home's move wasn't removed", "path", left, "err", err)
		}
	}
	slog.Info("the assistant's home moved", "to", m.n)
	return moveOutcome{}, false, nil // decide says what is left at O
}

// drop clears the journal: the move ends without a change of place.
func (m *mover) drop() (moveOutcome, bool, error) {
	m.ms.Move = nil
	if err := m.save(); err != nil {
		return moveOutcome{}, true, err
	}
	return moveOutcome{}, false, nil
}

// give ends the move with err keeping the home at O, the journal
// cleared first.
func (m *mover) give(err error) (moveOutcome, bool, error) {
	m.ms.Move = nil
	if serr := m.save(); serr != nil {
		return moveOutcome{}, true, serr
	}
	out, _, err := m.cannotNow(err)
	return out, true, err
}

// heldDone ends the move held, with why.
func (m *mover) heldDone(why string) (moveOutcome, bool, error) {
	out, _, err := m.heldNow(why)
	return out, true, err
}

// ended is the move ended with the home at N, and kind to say.
func (m *mover) ended(kind moveKind, why string) moveOutcome {
	m.s.home.Store(&homeIn{path: m.n})
	return moveOutcome{home: homeIn{path: m.n}, kind: kind, why: why}
}

// lineFor is the chat's line for out, from O to N, and the note that
// keeps it said once; "" when there is nothing to say.
func lineFor(out moveOutcome, from, to string) (line, note string) {
	switch out.kind {
	case both:
		return fmt.Sprintf("The assistant's home is %s. An older home is still at %s; Nushi left it as it is and merged nothing.", to, from), "both"
	case notMoved:
		return fmt.Sprintf("The assistant's home stays at %s for now: %s. Nushi tries to move it to %s again at its next start.", from, out.why, to),
			"cannot: " + out.why
	case held:
		return out.home.held, "held: " + out.why
	case stayed:
	}
	return "", ""
}

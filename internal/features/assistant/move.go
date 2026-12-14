package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/afrase/nushi/internal/atomicfile"
	"github.com/afrase/nushi/internal/filelock"
	"github.com/afrase/nushi/internal/realpath"
)

// The home moves once from <data>/assistant/home (O) to ~/.nushi/assistant
// (N), as the daemon starts and before anything of the assistant runs
// (ADR 0168's amendment of 2026-12-14). On one volume it is one rename.
// Across two, O is set aside as O' (home.moving, on its own volume, so
// nothing writing by O's path reaches the copy's source), copied into T
// (~/.nushi/.assistant.partial), verified, and T renamed to N. homemove.json
// is the journal: each step is on disk before the next starts, so a
// start after a crash at any point finishes the move, N appears only by
// one rename of a whole tree, and O or O' goes only once N is whole.
// After the move O is left as a link to N on macOS and Linux, so a beta
// 2 started again keeps working in N. To be removed once the next stable
// release has been out for a few weeks (docs/roadmap.md), but HomeFolder,
// makeNushiFolder and the record's check.

// moveState is homemove.json, beside assistant.json: written only by the
// move (one writer a file, ADR 0027) and kept out of assistant.json, which
// an older beta rewrites without the fields it doesn't know.
type moveState struct {
	// Move is the move under way; nil when none is.
	Move *homeMove `json:"move,omitempty"`
	// Moved is a move done whose chat isn't settled yet (settle): its
	// record still names O, or its line isn't said.
	Moved *homeMove `json:"moved,omitempty"`
	// Note is the last line the chat got about the home's place, so each
	// is said once.
	Note string `json:"note,omitempty"`
}

// homeMove is a move from From to To; Stage is stageMoving or
// stageVerified while it is under way.
type homeMove struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Stage string `json:"stage,omitempty"`
}

// The journal's stages: moving until the copy at T is verified, verified
// once it is and only the rename to N is left.
const (
	stageMoving   = "moving"
	stageVerified = "verified"
)

// moveHooks are the move's seams, set by the tests; nil is the real
// thing.
type moveHooks struct {
	// fault ends the move at step as a crash would, when it answers an
	// error.
	fault func(step string) error
	// rename renames (renameHome).
	rename func(from, to string) error
	// copyErr fails the copy of the home's file name (a full disk).
	copyErr func(name string) error
	// tamper changes the copy at tree before it is verified.
	tamper func(tree string)
	// lock takes ~/.nushi's lock, and lockWait is how long it waits.
	lock     func(path string, wait time.Duration) (func(), error)
	lockWait time.Duration
}

// errCrash is a move ended by a fault hook: nothing after it ran.
var errCrash = errors.New("the move stopped as a crash would")

// fault runs the fault hook at step.
func (h *moveHooks) faultAt(step string) error {
	if h.fault == nil {
		return nil
	}
	if err := h.fault(step); err != nil {
		return fmt.Errorf("%w at %s: %w", errCrash, step, err)
	}
	return nil
}

// renameNow renames from to to, through the hook when set.
func (h *moveHooks) renameNow(from, to string) error {
	if h.rename != nil {
		return h.rename(from, to)
	}
	return renameHome(from, to)
}

// moveKind is what the start found of the home's place, for the line the
// chat gets.
type moveKind int

const (
	stayed   moveKind = iota // nothing to move, or moved before
	both                     // N holds a home and O is a folder too
	notMoved                 // the home can't move now: O stays in use
	held                     // neither place is whole by itself
)

// moveOutcome is where the start left the home: the home in effect, and
// what to say of it (why, for notMoved and held).
type moveOutcome struct {
	home homeIn
	kind moveKind
	why  string
}

// claimLocked makes ~/.nushi (makeNushiFolder) and takes its lock for
// the daemon's life, once, when the home in effect is the one in it:
// another Nushi on another data folder (a changed XDG_DATA_HOME) would
// use the same home. Under the home lock.
func (s *Service) claimLocked() error {
	if s.nushi == "" || s.unclaim != nil || s.homePath() != s.target {
		return nil
	}
	if err := makeNushiFolder(s.nushi, s.shown(s.nushi), s.ownFolder); err != nil {
		return err
	}
	lock, wait := s.hooks.lock, s.hooks.lockWait
	if lock == nil {
		lock = filelock.Lock
	}
	if wait == 0 {
		wait = lockWaitHome
	}
	unlock, err := lock(filepath.Join(s.nushi, nushiLock), wait)
	if err != nil {
		slog.Warn("the assistant's home wasn't locked", "err", err)
		if !strings.Contains(err.Error(), "held by another process") {
			return writeReason(err, s.shown(s.nushi))
		}
		return cannot("another Nushi uses %s", s.shown(s.target))
	}
	s.unclaim = unlock
	return nil
}

// shown is path as the chat names it (tilde), from the user's home
// folder, which holds ~/.nushi.
func (s *Service) shown(path string) string {
	if s.nushi == "" {
		return path
	}
	return tilde(path, filepath.Dir(s.nushi))
}

// mover is one start's move: its places, and the journal as it stands.
type mover struct {
	s                *Service
	o, aside, n, t   string
	file             string
	ms               moveState
	hooks            *moveHooks
	nushiShown, home string // N and its folder as the chat names them
}

// readMove reads homemove.json: a missing file is no move; one that
// doesn't parse is set aside and read as none, the places themselves
// then saying where the move stands.
func readMove(path string) (moveState, error) {
	var ms moveState
	data, err := os.ReadFile(path) //nolint:gosec // the move's own journal
	if errors.Is(err, fs.ErrNotExist) {
		return ms, nil
	}
	if err != nil {
		return ms, fmt.Errorf("reading the home's move: %w", err)
	}
	if err := json.Unmarshal(data, &ms); err != nil {
		if _, err := atomicfile.SetAside(path, err); err != nil {
			return ms, err
		}
		slog.Warn("the home's move journal didn't read; the folders say where it stands")
		return moveState{}, nil
	}
	return ms, nil
}

// save writes the journal whole, on disk before the next step.
func (m *mover) save() error {
	data, _ := json.MarshalIndent(m.ms, "", "  ") // strings only
	if err := atomicfile.Replace(m.file, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("writing the home's move: %w", err)
	}
	return nil
}

// newMover is the move from O to the target, or the one the journal
// names: its places win over the ones worked out now (HOME changed).
func (s *Service) newMover() (*mover, error) {
	m := &mover{s: s, o: s.path(homeDir), n: s.target, file: s.path(moveFile), hooks: &s.hooks}
	ms, err := readMove(m.file)
	if err != nil {
		return nil, err
	}
	m.ms = ms
	if ms.Move != nil && ms.Move.From != "" && ms.Move.To != "" {
		m.o, m.n = ms.Move.From, ms.Move.To
		if m.n != s.target {
			s.target, s.nushi = m.n, filepath.Dir(m.n)
			s.home.Store(&homeIn{path: m.n})
		}
	}
	m.aside, m.t = m.o+asideSuffix, filepath.Join(filepath.Dir(m.n), partialHome)
	return m, nil
}

// confinedLocked holds a home kept in the data folder whose place leads
// out of it: a data folder copied from a real one (NUSHI_DATA) holds a
// link to the real home, which a dev run must never write in.
func (s *Service) confinedLocked() moveOutcome {
	home := s.path(homeDir)
	out := moveOutcome{home: homeIn{path: home}}
	fi, err := os.Lstat(home)
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		return out
	}
	target, err := os.Readlink(home)
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(home), target)
	}
	if err != nil || !within(target, s.dir) || !within(realpath.Of(home), realpath.Of(s.dir)) {
		out.home.held = fmt.Sprintf("The assistant's home %s leads out of this data folder, so the assistant is paused: "+
			"a copied data folder must not write in the real home. Remove the link to start afresh.", home)
		out.kind, out.why = held, out.home.held
	}
	return out
}

// moveLocked moves the home where it should be, or finishes a move a
// crash cut short, and says where it left it. It answers an error only
// for a crash a hook made, or a journal it can't write. Under the home
// lock.
func (s *Service) moveLocked() (moveOutcome, *mover, error) {
	if s.target == s.path(homeDir) {
		return s.confinedLocked(), nil, nil
	}
	m, err := s.newMover()
	if err != nil {
		return moveOutcome{}, nil, err
	}
	m.nushiShown, m.home = s.shown(m.n), s.shown(m.o)
	if m.ms.Move == nil && !exists(m.o) && !exists(m.aside) {
		return moveOutcome{home: homeIn{path: m.n}}, m, nil // nothing of the old home: no ~/.nushi made now
	}
	if err := s.claimLocked(); err != nil {
		return m.cannotNow(err)
	}
	if err := m.hooks.faultAt("claimed"); err != nil {
		return moveOutcome{}, m, err
	}
	for range 12 { // each pass takes a step or ends; a move takes at most six
		out, done, err := m.step()
		if err != nil || done {
			return out, m, err
		}
	}
	return m.heldNow("the move didn't settle")
}

// cannotNow is the outcome of err, which keeps the home from moving now:
// O stays in use when it is whole, else the assistant is held.
func (m *mover) cannotNow(err error) (moveOutcome, *mover, error) {
	if errors.Is(err, errCrash) {
		return moveOutcome{}, m, err
	}
	why := err.Error()
	if _, ok := errors.AsType[cannotError](err); !ok {
		why = shortErr(err)
	}
	if m.ms.Move == nil && (isFolder(m.o) || linkedFolder(m.o) && !linksTo(m.o, m.n)) {
		m.s.home.Store(&homeIn{path: m.o})
		slog.Warn("the assistant's home stays where it was", "why", why)
		return moveOutcome{home: homeIn{path: m.o}, kind: notMoved, why: why}, m, nil
	}
	return m.heldNow(why)
}

// heldNow holds the assistant: neither place is whole by itself, and the
// next start goes on from the journal.
func (m *mover) heldNow(why string) (moveOutcome, *mover, error) {
	slog.Warn("the assistant's home is held partway through its move", "why", why)
	text := fmt.Sprintf("The assistant's home is partway through its move to %s: %s. The assistant is paused until Nushi's next start finishes it.", m.nushiShown, why)
	return moveOutcome{home: homeIn{path: m.n, held: text}, kind: held, why: why}, m, nil
}

// exists says something is at path (Lstat).
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// isFolder says path is a folder, not a link to one.
func isFolder(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.IsDir()
}

// linkedFolder says path is a link to a folder that is there.
func linkedFolder(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		return false
	}
	fi, err = os.Stat(path)
	return err == nil && fi.IsDir()
}

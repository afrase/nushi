package antigravity

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// Gate keeps one daemon's agy processes from taking over each other's
// turns (agy issue 1872; docs/facts/antigravity.md's Several processes on
// one home). As it signs in (at its first session request, or an
// authenticate) an agy resumes every conversation of its home it takes as
// unfinished, with no client watching, and runs that conversation's
// folder's hooks in its own process, where they then run in every session
// it holds. Unfinished is a turn still running in another process, and
// one whose process ended mid-turn or right after the turn's answer. agy
// can't be told not to, nor started so that it doesn't (seen on 1.5.26:
// no flag or variable; --process-per-session's worker does it too); one
// process for every chat would run each folder's hooks in every chat. So
// each chat keeps its own agy, and the Gate sees to it that none of the
// daemon's turns is unfinished when one of its processes signs in:
//
//   - a sign-in waits until no other process has a turn running, or one
//     that ended less than Settle ago, giving up after Wait;
//   - another process's prompt waits while a sign-in is under way, and
//     Hold after its answer;
//   - a gentle stop (Settle) waits for its turns to end and Settle to
//     pass before agy's input closes, which ends it;
//   - a turn whose process ended under it (agy died, or was killed) is
//     left unclean: every other sign-in is refused, saying why, until its
//     own chat's reopen has signed in, which resumes it in its own folder.
//
// What another agy on the same home does (a terminal's, another
// daemon's) is out of its reach, and so is a daemon that dies mid-turn:
// the Gate keeps nothing on disk.
type Gate struct {
	// Settle is how long a process must live on after a turn's answer for
	// agy to count the turn as finished; Hold how long other prompts wait
	// after a sign-in's answer; Wait how long a sign-in waits for other
	// turns. Zero is the default of each.
	Settle, Hold, Wait time.Duration

	mu      sync.Mutex
	changed chan struct{} // closed, and replaced, at each change a waiter may want
	members map[*Member]struct{}
	unclean map[string]bool // sessions whose process ended mid-turn
}

// The defaults: agy 1.5.26 left a turn unfinished when its process exited
// at once after the answer, and not after 10 s idle; its own record of a
// turn's end came 0.5 s after the answer (seen signed in).
const (
	settle = 10 * time.Second
	hold   = 2 * time.Second
	wait   = 2 * time.Minute
)

func (g *Gate) settle() time.Duration { return cmp.Or(g.Settle, settle) }
func (g *Gate) hold() time.Duration   { return cmp.Or(g.Hold, hold) }
func (g *Gate) wait() time.Duration   { return cmp.Or(g.Wait, wait) }

// Member is one agy process at the Gate, from its start (Join) to its end
// (Leave).
type Member struct {
	g        *Gate
	signedIn bool
	signing  bool      // its first session request is under way
	signedAt time.Time // when that was answered
	turns    map[string]int
	ended    time.Time // its last turn's end
}

// Join is a new agy process at g.
func (g *Gate) Join() *Member {
	g.mu.Lock()
	defer g.mu.Unlock()
	m := &Member{g: g, turns: map[string]int{}}
	if g.members == nil {
		g.members, g.unclean = map[*Member]struct{}{}, map[string]bool{}
	}
	g.members[m] = struct{}{}
	return m
}

// ErrOtherTurn is a sign-in that waited Wait for another Antigravity chat's
// turn to end.
var ErrOtherTurn = errors.New("another Antigravity chat's turn is still running. " +
	"A new agy resumes every unfinished Antigravity turn as it signs in, with that chat's folder's hooks (agy issue 1872), " +
	"so Nushi starts this chat's agy once that turn has ended. Try again then")

// UncleanError is a sign-in refused while sessions' agy ended under a
// running turn: a new agy would resume them.
type UncleanError struct{ Sessions []string }

func (e *UncleanError) Error() string {
	return fmt.Sprintf("agy ended while a turn of session %s was running. "+
		"A new agy resumes such a turn unasked as it signs in, with that chat's folder's hooks (agy issue 1872), "+
		"so Nushi starts no other Antigravity chat until that chat has been opened again", strings.Join(e.Sessions, ", "))
}

// SignIn waits until m may send its first session request, own being the
// session it reopens ("" for none), and returns what to call with whether
// it signed in once the request is answered. A process signed in already
// goes at once.
func (m *Member) SignIn(ctx context.Context, own string) (done func(signedIn bool), err error) {
	g := m.g
	g.mu.Lock()
	defer g.mu.Unlock()
	deadline := time.Now().Add(g.wait())
	for {
		if m.signedIn {
			return func(bool) {}, nil
		}
		if others := g.uncleanLocked(own); len(others) > 0 {
			return nil, &UncleanError{Sessions: others}
		}
		now := time.Now()
		busy, until := g.busyLocked(m, now)
		if !busy && !m.signing { // a request of its own already under way is waited for
			break
		}
		if !now.Before(deadline) {
			return nil, ErrOtherTurn
		}
		if until.IsZero() || deadline.Before(until) {
			until = deadline
		}
		if err := g.waitLocked(ctx, until); err != nil {
			return nil, err
		}
	}
	m.signing = true
	return func(signedIn bool) {
		g.mu.Lock()
		defer g.mu.Unlock()
		m.signing = false
		if signedIn {
			m.signedIn, m.signedAt = true, time.Now()
			delete(g.unclean, own) // its own process has resumed it
		}
		g.broadcastLocked()
	}, nil
}

// uncleanLocked is the unclean sessions but own, in order.
func (g *Gate) uncleanLocked(own string) []string {
	others := slices.Sorted(maps.Keys(g.unclean))
	return slices.DeleteFunc(others, func(s string) bool { return s == own })
}

// busyLocked says whether a process other than m has a turn running or
// settling at now, and when the first settling ends (zero: none settles).
func (g *Gate) busyLocked(m *Member, now time.Time) (busy bool, until time.Time) {
	for o := range g.members {
		switch {
		case o == m:
		case len(o.turns) > 0:
			busy = true // its end wakes the waiters
		case now.Before(o.ended.Add(g.settle())):
			busy = true
			if end := o.ended.Add(g.settle()); until.IsZero() || end.Before(until) {
				until = end
			}
		}
	}
	return busy, until
}

// Prompt waits until session's prompt may go, and returns what to call
// once it is answered, died saying the process ended under it.
func (m *Member) Prompt(ctx context.Context, session string) (end func(died bool), err error) {
	g := m.g
	g.mu.Lock()
	defer g.mu.Unlock()
	for {
		signing, until := g.signingLocked(m, time.Now())
		if !signing {
			break
		}
		if err := g.waitLocked(ctx, until); err != nil {
			return nil, err
		}
	}
	m.turns[session]++
	var once sync.Once
	return func(died bool) {
		once.Do(func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if m.turns[session]--; m.turns[session] <= 0 {
				delete(m.turns, session)
			}
			m.ended = time.Now()
			if died {
				g.unclean[session] = true
			}
			g.broadcastLocked()
		})
	}, nil
}

// signingLocked says whether a process other than m is signing in, or
// signed in less than Hold ago, and when that hold ends (zero while a
// sign-in is under way: its answer wakes the waiters).
func (g *Gate) signingLocked(m *Member, now time.Time) (signing bool, until time.Time) {
	for o := range g.members {
		switch {
		case o == m:
		case o.signing:
			return true, time.Time{}
		case o.signedIn && now.Before(o.signedAt.Add(g.hold())):
			signing, until = true, o.signedAt.Add(g.hold())
		}
	}
	return signing, until
}

// Running is the sessions whose turns run in m.
func (m *Member) Running() []string {
	m.g.mu.Lock()
	defer m.g.mu.Unlock()
	return slices.Sorted(maps.Keys(m.turns))
}

// Settle waits, at most twice Settle, until m's turns have ended and Settle
// has passed since the last: agy then counts them as finished.
func (m *Member) Settle() {
	g := m.g
	g.mu.Lock()
	defer g.mu.Unlock()
	deadline := time.Now().Add(2 * g.settle())
	for {
		now := time.Now()
		settled := m.ended.Add(g.settle())
		if len(m.turns) == 0 && !now.Before(settled) || !now.Before(deadline) {
			return
		}
		until := deadline
		if len(m.turns) == 0 && settled.Before(until) {
			until = settled
		}
		_ = g.waitLocked(context.Background(), until)
	}
}

// Leave is m's process ended: a turn still running in it is left unclean.
func (m *Member) Leave() {
	g := m.g
	g.mu.Lock()
	defer g.mu.Unlock()
	for s := range m.turns {
		g.unclean[s] = true
	}
	delete(g.members, m)
	g.broadcastLocked()
}

// broadcastLocked wakes every waiter.
func (g *Gate) broadcastLocked() {
	if g.changed != nil {
		close(g.changed)
	}
	g.changed = make(chan struct{})
}

// waitLocked waits for a change, at most until the time given (zero: no
// limit), or for ctx's end,
// g.mu released meanwhile.
func (g *Gate) waitLocked(ctx context.Context, until time.Time) error {
	if g.changed == nil {
		g.changed = make(chan struct{})
	}
	changed := g.changed
	g.mu.Unlock()
	defer g.mu.Lock()
	var timeout <-chan time.Time
	if !until.IsZero() {
		t := time.NewTimer(time.Until(until))
		defer t.Stop()
		timeout = t.C
	}
	select {
	case <-changed:
	case <-timeout:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

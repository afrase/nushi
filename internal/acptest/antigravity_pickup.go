package acptest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// What agy processes on one home do to each other (agy issue 1872), as
// docs/facts/antigravity.md has it (1.5.25 and 1.5.26, on a fake model):
//
//   - a session is unfinished while its turn runs, and when its process
//     ended while the turn ran or less than agySettle after it ended;
//   - a process signs in at its first session request (session/new, load,
//     list or fork), and then takes over every unfinished session of
//     another process: it runs that session's folder's hooks and drives
//     the turn to its end, with no client watching;
//   - hooks are a process's, not a session's: once a process has a
//     session in a folder with .agents/hooks.json (at its first prompt
//     there, or by taking it over), that folder's hooks run on every turn
//     of every session of the process.
//
// A hook's run is a line in its folder's .agents/hooks.log: "<process>
// <session>", or "<process> resumed <session>" for a takeover; processes
// are named agy1, agy2… in the order they first did anything.

// agySettle is how long after a turn's answer its process must live for
// the turn to count as finished: agy 1.5.26 left one unfinished when its
// process exited at once after the answer, and not after 10 s (its own
// record of the turn's end lags the answer).
const agySettle = 200 * time.Millisecond

// agyHome is what every agy process of a History shares: each session's
// last turn, each process's name and hook folders, and the processes
// that have ended.
type agyHome struct {
	runs  map[string]*agyRun
	names map[*Agent]string
	hooks map[*Agent][]string // the folders whose hooks the process runs
	gone  map[*Agent]time.Time
}

// agyRun is a session's last turn: its process, whether it runs, and
// when it ended.
type agyRun struct {
	cwd     string
	owner   *Agent
	running bool
	ended   time.Time
}

// agyHomeLocked is h's agyHome, made at first use; h.mu is held.
func (h *History) agyHomeLocked() *agyHome {
	if h.agy == nil {
		h.agy = &agyHome{runs: map[string]*agyRun{}, names: map[*Agent]string{}, hooks: map[*Agent][]string{}, gone: map[*Agent]time.Time{}}
	}
	return h.agy
}

// nameLocked is a's name, given at first use.
func (g *agyHome) nameLocked(a *Agent) string {
	if n, ok := g.names[a]; ok {
		return n
	}
	n := fmt.Sprintf("agy%d", len(g.names)+1)
	g.names[a] = n
	return n
}

// unfinishedLocked says whether r counts as unfinished.
func (g *agyHome) unfinishedLocked(r *agyRun) bool {
	gone, ended := g.gone[r.owner]
	switch {
	case r.running:
		return true
	case !ended:
		return false
	}
	return gone.Sub(r.ended) < agySettle
}

// agyRequest is what a request does in a beside its answer: the first
// session request signs a in (agySignIn).
func (a *Agent) agyRequest(method string) {
	switch method {
	case "session/new", "session/load", "session/list", "session/fork":
		if a.Antigravity {
			a.agySignIn()
		}
	}
}

// agySignIn is a's sign-in, at its first session request: it takes over
// every unfinished session of another process, running each one's
// folder's hooks, which from then on run in a too.
func (a *Agent) agySignIn() {
	s := a.agy()
	s.mu.Lock()
	first := !s.signedIn
	s.signedIn = true
	s.mu.Unlock()
	if !first {
		return
	}
	h := a.History
	h.mu.Lock()
	g := h.agyHomeLocked()
	me := g.nameLocked(a)
	now := time.Now()
	type taken struct{ session, cwd string }
	var took []taken
	for session, r := range g.runs {
		if r.owner != a && g.unfinishedLocked(r) {
			took = append(took, taken{session, r.cwd})
			r.owner, r.running, r.ended = a, false, now
			g.addHooksLocked(a, r.cwd)
		}
	}
	h.mu.Unlock()
	for _, t := range took {
		agyHook(t.cwd, me+" resumed "+t.session)
	}
}

// addHooksLocked has a run cwd's hooks from now on, if it has any.
func (g *agyHome) addHooksLocked(a *Agent, cwd string) {
	if _, err := os.Stat(filepath.Join(cwd, ".agents", "hooks.json")); err == nil && !slices.Contains(g.hooks[a], cwd) {
		g.hooks[a] = append(g.hooks[a], cwd)
	}
}

// agyTurn starts a turn of session in a: every hook folder of a's runs
// its hooks, cwd's among them from now on. end ends the turn, unless a
// has ended meanwhile: a dead process finishes nothing.
func (a *Agent) agyTurn(session, cwd string) (end func()) {
	h := a.History
	h.mu.Lock()
	g := h.agyHomeLocked()
	me := g.nameLocked(a)
	g.runs[session] = &agyRun{cwd: cwd, owner: a, running: true}
	g.addHooksLocked(a, cwd)
	folders := slices.Clone(g.hooks[a])
	h.mu.Unlock()
	for _, f := range folders {
		agyHook(f, me+" "+session)
	}
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if r := g.runs[session]; r != nil && r.owner == a && r.running {
			if _, gone := g.gone[a]; !gone {
				r.running, r.ended = false, time.Now()
			}
		}
	}
}

// agyExit marks a ended: its running turns are left unfinished.
func (a *Agent) agyExit() {
	h := a.History
	h.mu.Lock()
	defer h.mu.Unlock()
	h.agyHomeLocked().gone[a] = time.Now()
}

// agyHook appends line to cwd's hook log.
func agyHook(cwd, line string) {
	f, err := os.OpenFile(filepath.Join(cwd, ".agents", "hooks.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // a test's folder
	if err != nil {
		return
	}
	defer f.Close() //nolint:errcheck // a test's log
	_, _ = fmt.Fprintln(f, line)
}

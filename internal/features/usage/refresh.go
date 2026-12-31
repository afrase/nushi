package usage

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// Asker finds whom to ask for an agent's account limits
// (internal/features/chats).
type Asker interface {
	// LimitsAgents are the installed agents that can say their account's
	// limits, in the app's order.
	LimitsAgents() []string
	// LimitsFromChat returns what asks the agent of a chat that is awake
	// and free to answer; nil when there is none. awake says a chat is, if
	// only at work.
	LimitsFromChat(agent string) (ask func(context.Context) (model.LimitsReport, error), awake bool)
	// LimitsAlone returns what asks a process of the agent's started only
	// for that; nil for an agent that has no such process.
	LimitsAlone(agent string) func(context.Context) (model.LimitsReport, error)
}

// How old what is known may get before an agent is asked again, when it is
// looked at and when a turn ends. Nothing is asked while neither happens.
const (
	lookEvery  = 5 * time.Minute
	turnEvery  = 15 * time.Minute
	aloneEvery = 15 * time.Minute // between two processes started for it
	// refusedEvery is lookEvery while the agent has nothing to say (signed
	// out, no plan, too old): the user may just have changed that.
	refusedEvery = 2 * time.Minute
	// resetWait is how long after a window's reset its figures are asked
	// for again.
	resetWait = time.Minute
	// turnWait gives a chat time to be idle once its turn has ended.
	turnWait = 2 * time.Second
	// askTimeout ends an ask of an agent that doesn't answer.
	askTimeout = 30 * time.Second
)

// due says whether to ask now: for someone who looks at the limits, or
// else as a turn has ended.
func (a *account) due(now time.Time, looked bool) bool {
	if a.busy || now.Before(a.retry) {
		return false
	}
	every := turnEvery
	if looked {
		every = lookEvery
		if a.refused() {
			every = refusedEvery
		}
	}
	if a.behind || now.Sub(a.asked) >= every {
		return true
	}
	for _, l := range a.rows {
		if l.ResetsAt.After(a.asked) && l.Reset(now.Add(-resetWait)) {
			return true
		}
	}
	return false
}

// refused says the last ask had an answer, and it was no.
func (a *account) refused() bool {
	return a.state == model.LimitsSignedOut || a.state == model.LimitsNone || a.state == model.LimitsUnsupported
}

// shown is how the last read went, for a client: why there is nothing newer.
func (a *account) shown() model.LimitsState {
	if a.nobody && !a.refused() {
		return model.LimitsNoChat
	}
	return a.state
}

// failed puts the next ask off: a minute after the first failure, twice as
// long after each one more, half an hour at most, and not to the second, so
// that a service that was down isn't asked by all at once.
func (a *account) failed(now time.Time) {
	wait := min(time.Minute<<min(a.fails, 5), 30*time.Minute)
	a.fails++
	a.state, a.retry = model.LimitsFailed, now.Add(wait+rand.N(wait/4)) //nolint:gosec // when to ask again is no secret
}

// UseAgents sets who is asked for limits and who is told that they
// changed, at startup.
func (s *Service) UseAgents(a Asker, publish func(model.Event)) {
	s.limitsMu.Lock()
	defer s.limitsMu.Unlock()
	s.asker, s.publish = a, publish
}

// AccountLimits is what is known of the account limits of each installed
// agent that can say them, at once. What is old is asked for again: once
// it is there, a LimitsChanged event says so.
func (s *Service) AccountLimits() []model.AccountLimits {
	s.limitsMu.Lock()
	asker := s.asker
	s.limitsMu.Unlock()
	if asker == nil {
		return nil
	}
	agents := asker.LimitsAgents()
	for _, agent := range agents {
		s.refresh(agent, true)
	}
	s.limitsMu.Lock()
	defer s.limitsMu.Unlock()
	now := time.Now()
	out := make([]model.AccountLimits, 0, len(agents))
	for _, agent := range agents {
		a := s.accountLocked(agent)
		out = append(out, model.AccountLimits{Agent: agent, State: a.shown(), Refreshing: a.asking, Limits: a.current(now)})
	}
	return out
}

// turnEnded asks agent for its limits a moment after one of its turns when
// what is known has got old. It is called under a chat's lock.
func (s *Service) turnEnded(agent string) {
	s.limitsMu.Lock()
	defer s.limitsMu.Unlock()
	if s.asker == nil || s.ctx.Err() != nil || !s.accountLocked(agent).due(time.Now(), false) {
		return
	}
	s.asks.Go(func() {
		select {
		case <-time.After(turnWait):
			s.refresh(agent, false)
		case <-s.ctx.Done():
		}
	})
}

// refresh starts an ask of agent when one is due: of an awake chat's agent,
// or, when someone looks, of a process of its own. One runs at a time for
// each agent. The chats are searched without the lock, which they call
// Limits under theirs.
func (s *Service) refresh(agent string, looked bool) {
	now := time.Now()
	s.limitsMu.Lock()
	a, asker := s.accountLocked(agent), s.asker
	if s.ctx.Err() != nil || !a.due(now, looked) {
		s.limitsMu.Unlock()
		return
	}
	a.busy = true
	start := looked && now.Sub(a.alone) >= aloneEvery
	s.limitsMu.Unlock()

	ask, awake := asker.LimitsFromChat(agent)
	alone := false
	if ask == nil && start {
		ask = asker.LimitsAlone(agent)
		alone = ask != nil
	}

	s.limitsMu.Lock()
	defer s.limitsMu.Unlock()
	a.nobody = ask == nil && start && !awake
	if ask == nil || s.ctx.Err() != nil {
		a.busy = false
		return
	}
	if alone {
		a.alone = now
	}
	a.asking = true
	s.asks.Go(func() { s.ask(agent, a, ask) })
}

// ask asks for agent's limits and takes the answer.
func (s *Service) ask(agent string, a *account, ask func(context.Context) (model.LimitsReport, error)) {
	asked := time.Now()
	ctx, cancel := context.WithTimeout(s.ctx, askTimeout)
	defer cancel()
	r, err := ask(ctx)
	if s.ctx.Err() != nil {
		return // closing: whatever failed, failed for that
	}
	now := time.Now()
	s.limitsMu.Lock()
	a.busy, a.asking = false, false
	fails, late := a.fails, asked.Before(a.loginAt) // late: another login was told meanwhile
	r.Agent = agent
	taken := err == nil && a.take(r, asked, now)
	if taken {
		s.keepLocked(agent, a)
	}
	if err != nil && !late {
		a.failed(now)
	} else {
		// Also when only a process of the login before is left to ask: the
		// next ask has its time. After one that came late, the next look or
		// turn asks for the login there is now.
		a.asked, a.fails, a.retry, a.behind = asked, 0, time.Time{}, late && !taken
	}
	publish := s.publish
	s.limitsMu.Unlock()
	if err != nil && fails == 0 { // once, not at each try
		slog.Warn("an account's limits couldn't be read", "agent", agent, "err", err)
	}
	if publish != nil {
		publish(model.Event{LimitsChanged: true})
	}
}

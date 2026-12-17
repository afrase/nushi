package assistant

import (
	"context"
	"errors"
	"log/slog"

	"github.com/afrase/nushi/internal/model"
)

// The settings file's assistant.enable and assistant.agent (ADR 0166's
// amendment of 2026-12-16): the daemon gives the service each value as
// the file changes and at start (UseOn, UseAgent), which RunWanted
// applies on a goroutine of its own: a Turn on or off can take seconds,
// and the file's lock is held as the values are given. Set and SetAgent
// write their change into the file first (KeepSwitchIn), so a broken
// file refuses them as any row's change; the file's change then comes
// back, and finds it done. A switch the chat can't take now (a turn, a
// question, a side chat, a queued message, the dream) waits, and is
// tried again as a turn ends and at each tick, until the chat is free:
// AgentNext says so meanwhile, and AgentNextSideChat when an open side
// chat holds it, which only the user's closing it frees. One that fails
// otherwise says why (AgentProblem) until the file changes or a switch
// happens. A Turn on, Turn off or switch from the app that doesn't take
// puts the file back as the assistant stands (unsave).

// DefaultAgent is the agent a Turn on from the settings file starts a
// new chat on when the file names none: assistant.agent's default.
const DefaultAgent = "claude"

// want is what the settings file asks of the assistant, as the daemon
// gave it since it started: hasOn says on was given, agent "" that none
// was. A value not given leaves the service's own.
type want struct {
	hasOn, on bool
	agent     string
}

// UseOn takes the settings file's assistant.enable. It only keeps the
// value and wakes RunWanted: it runs under the file's lock.
func (s *Service) UseOn(on bool) {
	s.wantMu.Lock()
	s.want.hasOn, s.want.on = true, on
	s.wantMu.Unlock()
	s.poke()
}

// UseAgent takes the settings file's assistant.agent, as UseOn does.
func (s *Service) UseAgent(agent string) {
	s.wantMu.Lock()
	s.want.agent = agent
	s.wantMu.Unlock()
	s.poke()
}

// KeepSwitchIn gives the service what writes a Turn on or off (on, nil
// for no change) and an agent picked (agent, "" for no change) into the
// settings file, before it acts on them.
func (s *Service) KeepSwitchIn(save func(on *bool, agent string) error) {
	s.wantMu.Lock()
	defer s.wantMu.Unlock()
	s.saveWant = save
}

// saveFirst writes on and agent into the settings file through
// KeepSwitchIn's save, under setMu; the want then is settled, as the
// caller acts on it. Nil with no save given.
func (s *Service) saveFirst(on *bool, agent string) error {
	s.wantMu.Lock()
	save := s.saveWant
	s.wantMu.Unlock()
	if save == nil {
		return nil
	}
	if err := save(on, agent); err != nil {
		return err
	}
	s.wantMu.Lock()
	s.settled = s.want // the file's change came back as the edit was made
	s.wantMu.Unlock()
	return nil
}

// unsave puts the settings file back to the assistant as it stands
// (on, nil for no change; agent, "" for none), after a Turn on, Turn off
// or switch written there first (saveFirst) didn't take: the file would
// say otherwise, and the next start would act on it with no sheet. One
// the file refuses (broken since) is logged.
func (s *Service) unsave(on *bool, agent string) {
	if !s.saving() {
		return
	}
	if err := s.saveFirst(on, agent); err != nil {
		slog.Warn("the assistant's switch wasn't put back in settings.json", "err", err)
	}
}

// setAgentProblem sets AgentProblem, publishing a change.
func (s *Service) setAgentProblem(p string) {
	s.mu.Lock()
	changed := s.agentProblem != p
	s.agentProblem = p
	s.mu.Unlock()
	if changed {
		s.published()
	}
}

// poke wakes RunWanted, once however often it is called before it runs.
func (s *Service) poke() {
	select {
	case s.wantPoke <- struct{}{}:
	default:
	}
}

// AgentNext is the agent the chat switches to once it is free; "" for
// none.
func (s *Service) AgentNext() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agentNext
}

// dropNext drops a switch that waits (AgentNext), publishing a change.
func (s *Service) dropNext() { s.waitNext("", false) }

// waitNext sets AgentNext and whether it waits on an open side chat
// (side), publishing a change.
func (s *Service) waitNext(agent string, side bool) {
	s.mu.Lock()
	changed := s.agentNext != agent || s.agentNextSide != side
	s.agentNext, s.agentNextSide = agent, side
	s.mu.Unlock()
	if changed {
		a := s.State()
		s.publish(model.Event{Assistant: &a})
	}
}

// RunWanted applies the settings file's values as they come, until ctx
// ends. The daemon starts it once the assistant has started.
func (s *Service) RunWanted(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wantPoke:
			s.applyWant(ctx)
		}
	}
}

// applyWant makes the assistant what the file asks, under setMu: Turn on
// (no About you: SOUL.md is the starter's) or off, then its agent. A want
// acted on already (settled) that failed isn't tried again until the
// file changes or the daemon starts again; a switch that waits is.
func (s *Service) applyWant(ctx context.Context) {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	s.wantMu.Lock()
	w, settled := s.want, s.settled
	s.wantMu.Unlock()
	st := s.current()
	on := st.On
	if w.hasOn {
		on = w.on
	}
	switch {
	case on && !st.On:
		if w == settled {
			return
		}
		s.settleWant(w)
		agent := w.agent
		if agent == "" && st.Chat == "" {
			agent = DefaultAgent
		}
		if err := s.turnOn(ctx, agent, ""); err != nil {
			slog.Warn("the assistant didn't turn on from settings.json", "err", err)
			s.setProblem(err.Error())
		}
		s.published()
		return
	case !on && st.On:
		s.settleWant(w)
		s.dropNext()
		s.setAgentProblem("")
		if err := s.turnOff(ctx); err != nil {
			slog.Warn("the assistant didn't turn off from settings.json", "err", err)
		}
		s.published()
		return
	}
	if !st.On || w.agent == "" || w.agent == st.Agent || s.held() {
		s.dropNext()
		if !s.held() {
			s.setAgentProblem("")
		}
		return
	}
	if w == settled && s.AgentNext() == "" {
		return // a switch that failed waits for the file's next change
	}
	s.settleWant(w)
	err := s.switchAgent(ctx, st, w.agent)
	if err == nil {
		s.dropNext()
		s.setAgentProblem("")
		s.published()
		return
	}
	if waits, side := s.waits(err, st.Chat); waits {
		s.waitNext(w.agent, side)
		s.setAgentProblem("")
		return
	}
	// Said on the Agent row until the file changes or a switch happens:
	// the file asks for an agent the chat isn't on.
	slog.Warn("the assistant's agent didn't switch from settings.json", "agent", w.agent, "err", err)
	s.dropNext()
	s.setAgentProblem(err.Error())
}

// settleWant marks w acted on.
func (s *Service) settleWant(w want) {
	s.wantMu.Lock()
	s.settled = w
	s.wantMu.Unlock()
}

// published tells the clients how the assistant stands.
func (s *Service) published() {
	a := s.State()
	s.publish(model.Event{Assistant: &a})
}

// waits says a switch refused with err is one the chat can take once it
// is free: the dream runs, or the chats say it can't switch now. side
// says what holds it is an open side chat, which frees the chat only as
// the user closes it.
func (s *Service) waits(err error, chat string) (waits, side bool) {
	var now error
	if s.switcher != nil {
		now = s.switcher.Switchable(chat)
	}
	return errors.Is(err, errSwitchDream) || now != nil, errors.Is(now, model.ErrSwitchSideChat)
}

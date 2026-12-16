package assistant

import (
	"context"
	"errors"
	"log/slog"
	"maps"

	"github.com/afrase/nushi/internal/model"
)

// The agent switch (spec 5.6): the assistant's chat moves to another
// agent kind, its home and everything in it staying. The chats do the
// move (SwitchAgent); the assistant first writes to chat/ what isn't
// there and a new AGENTS.md, which the new agent's fresh session reads,
// and keeps each agent's picks, so a switch back takes them up. The
// switch is the roll: no other is marked, and one pending is done.

// Switcher is what the agent switch needs of the chats (chats.Service).
type Switcher interface {
	// SwitchAgent moves chatID to agent, with picks for it (nil: the
	// agent's last), and refuses while something is in the chat.
	SwitchAgent(ctx context.Context, chatID, agent string, picks map[string]string) error
	// Picks is the chat's picks as its record keeps them.
	Picks(chatID string) map[string]string
	// Switchable says why chatID can't switch its agent now (a turn, a
	// side chat, a queued message): what SwitchAgent would refuse.
	Switchable(chatID string) error
}

// The switch's refusals of its own, in words the app shows; the chats'
// (a turn, a side chat, a queued message) come as they are.
var (
	errSwitchOff   = errors.New("turn the assistant on to switch its agent")
	errNoSwitch    = errors.New("this Nushi can't switch the assistant's agent")
	errSwitchDream = errors.New("the dream is running; switch the agent once it's done")
)

// SetAgent switches the assistant's chat to agent, while the assistant
// is on, written into the settings file first (KeepSwitchIn), which
// refuses it while broken, and put back there when the switch fails;
// the same agent changes nothing, but a switch that waited is dropped. With the file, a switch the chat can't take
// now waits for it (AgentNext) and answers no error.
func (s *Service) SetAgent(ctx context.Context, agent string) (model.Assistant, error) {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	st := s.current()
	if !st.On {
		return s.State(), errSwitchOff
	}
	if err := s.saveFirst(nil, agent); err != nil {
		return s.State(), err
	}
	if agent == st.Agent {
		s.setNext("")
		s.setAgentProblem("")
		return s.State(), nil
	}
	if err := s.switchAgent(ctx, st, agent); err != nil {
		if s.saving() && s.waits(err, st.Chat) {
			s.setNext(agent)
			s.setAgentProblem("")
			return s.State(), nil
		}
		// The app shows the error; the file goes back to the agent in
		// force, and a switch that waited is dropped with it.
		s.unsave(nil, st.Agent)
		s.setNext("")
		return s.State(), err
	}
	s.setNext("")
	s.setAgentProblem("")
	a := s.State()
	s.publish(model.Event{Assistant: &a})
	return a, nil
}

// saving says the settings file keeps the switch and the agent
// (KeepSwitchIn).
func (s *Service) saving() bool {
	s.wantMu.Lock()
	defer s.wantMu.Unlock()
	return s.saveWant != nil
}

// switchAgent moves the chat st names to agent, under setMu: chat/ is
// caught up and a new AGENTS.md written (PrepareRoll's steps), the old
// agent's picks are kept, the chats move the chat on the new agent's
// kept picks, and the state takes the agent. A refusal puts the old
// AGENTS.md back, for the old session's next reopen.
func (s *Service) switchAgent(ctx context.Context, st state, agent string) error {
	switch {
	case s.switcher == nil:
		return errNoSwitch
	case st.DreamInProgress:
		return errSwitchDream
	}
	// Refused before anything is written: a switch that waits is tried
	// again often.
	if err := s.switcher.Switchable(st.Chat); err != nil {
		return err
	}
	restore, marks, err := s.prepareRoll(ctx, st.Chat)
	if err != nil {
		return err
	}
	kept := s.switcher.Picks(st.Chat)
	var picks map[string]string
	err = s.update(func(n *state) {
		if n.Picks == nil {
			n.Picks = map[string]map[string]string{}
		}
		n.Picks[st.Agent] = kept
		picks = maps.Clone(n.Picks[agent])
	})
	if err == nil {
		err = s.switcher.SwitchAgent(ctx, st.Chat, agent, picks)
	}
	if err != nil {
		restore()
		return err
	}
	// The chat's record names the agent now: a state not written says
	// otherwise until the next start, which takes the record's.
	if err := s.update(func(n *state) { n.Agent = agent; rollDone(n, &marks) }); err != nil {
		return err
	}
	slog.Info("assistant agent switched", "chat", st.Chat, "from", st.Agent, "to", agent)
	return nil
}

func init() { //nolint:gochecknoinits // adds the switch's recovery to Start through onStart, the seam assistant.go keeps for it
	// A daemon that ended between the chat's record taking the new agent
	// and assistant.json doing so: the record is what the chat runs on.
	onStart = append(onStart, func(_ context.Context, s *Service) {
		st := s.current()
		id, agent, ok := s.chats.AssistantChat()
		if !ok || st.Chat == "" || id != st.Chat || agent == "" || agent == st.Agent {
			return
		}
		if err := s.update(func(n *state) { n.Agent = agent }); err != nil {
			slog.Warn("the assistant's agent wasn't taken from its chat", "err", err)
			return
		}
		slog.Info("assistant agent taken from its chat", "chat", id, "agent", agent)
	})
}

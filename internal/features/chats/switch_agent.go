package chats

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// The assistant's chat may move to another agent kind (ADR 0168, the
// agent switch; ADR 0150's amendment of 2026-12-13). A chat's kind is
// fixed in its object (newChat), so the switch puts the chat to sleep,
// rewrites its record for the new agent with no session, and drops the
// object; the next find builds the chat again on the new kind from the
// record and its copy, which the assistant's chat always keeps. Its
// events go on numbered after the last one the old object sent, so a
// client keeps applying them. The next prompt opens a fresh session in
// the home (load with no session id makes a new one): the switch is a
// roll, and the earlier session stays in Earlier with its agent.

// closeTime bounds closing the old session at a switch: its agent stops
// right after either way.
const closeTime = 10 * time.Second

// The switch's refusals, in words the app shows.
var (
	// ErrSwitchBusy refuses a switch while the chat works: a turn (a
	// schedule's too), a question or permission waiting, background
	// work, or another step on its session.
	ErrSwitchBusy = errors.New("the assistant is busy; switch its agent once it's done")
	// ErrSwitchSideChat refuses a switch while a side chat is open: it
	// runs on the agent the switch stops (the model's, which the
	// assistant reads).
	ErrSwitchSideChat = model.ErrSwitchSideChat
	// ErrSwitchQueued refuses a switch while a message waits to go to
	// the agent, the user's or a schedule's.
	ErrSwitchQueued = errors.New("a message is waiting to go to the assistant; send or remove it, then switch its agent")
	// errSwitched is what the dropped object says to a call that held
	// it across the switch: the chat goes on as a new one.
	errSwitched = errors.New("the chat's agent was switched just now; send it again")
)

// SwitchAgent moves the assistant's chat to agent, with picks for it
// (nil: the agent's last). Refused unless the record is the assistant's,
// and while a turn, a question, a side chat, a queued message, a
// scheduled run or another step is in the chat (ErrSwitchBusy,
// ErrSwitchSideChat, ErrSwitchQueued), and when agent couldn't answer: it
// can't start now, or needs a model and none is picked. It stops the chat's agent and
// writes the copy whole, discards the record's Throwaway sessions on
// the old agent (load would send them to the new kind), and saves the
// record: Agent is agent, the old session joins Earlier with its agent,
// no session id, the new agent's remembered mode, picks, Took cleared.
// The chat object goes; the one find builds next is asleep on the new
// kind, its events numbered after the old one's. The same agent changes
// nothing.
func (s *Service) SwitchAgent(ctx context.Context, chatID, agent string, picks map[string]string) error {
	if agent == "" {
		return errors.New("no agent was named for the switch")
	}
	k, err := s.kindOf(agent)
	if err != nil {
		return err
	}
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	if c.kind != k {
		if picks, err = s.switchPicks(k, picks); err != nil {
			return err
		}
	}
	c.mu.Lock()
	if err := c.switchableLocked(); err != nil || c.kind == k {
		c.mu.Unlock()
		return err
	}
	// Held from here, as a git step holds its folder: a prompt is refused
	// (closedLocked) and nothing reopens the chat, through the stop too.
	c.folder = "agent is being switched"
	agentNow, sid := c.agent, c.sid
	c.mu.Unlock()
	if agentNow != nil && sid != "" { // left as a roll leaves it, before its agent stops
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTime)
		if _, err := agentNow.CloseSession(closing, &acp.CloseSessionRequest{SessionID: acp.SessionID(sid)}); err != nil {
			c.log().Warn("closing the session left by the agent switch", "old", sid, "err", err)
		}
		cancel()
	}
	s.stop(c)
	mode := s.remembered.Mode(k.Name)
	c.mu.Lock()
	c.copyLocked(true) // the next object reads the transcript from it
	old, throwaway := c.kind.Name, slices.Clone(c.record.Throwaway)
	c.saveLocked(func(r *model.ChatRecord) {
		if r.SessionID != "" {
			r.Earlier = append(r.Earlier, model.AgentSession{ID: r.SessionID, Folder: r.Folder, Agent: old})
		}
		r.Agent, r.SessionID, r.Mode, r.Picks = k.Name, "", mode, maps.Clone(picks)
		// What the old agent took, ran or forked is no longer the chat's.
		r.Took, r.Throwaway, r.Unfinished, r.UnfinishedMore = nil, nil, nil, 0
	})
	// The object is done: it stores, copies and reopens nothing more.
	c.halting, c.switched = true, true
	seq := c.seq
	c.mu.Unlock()
	s.mu.Lock()
	if s.chats[chatID] == c {
		delete(s.chats, chatID)
	}
	if s.switchedSeq == nil {
		s.switchedSeq = map[string]int64{}
	}
	s.switchedSeq[chatID] = seq
	s.mu.Unlock()
	s.later(func() { s.discard(c, throwaway) }) // on the old agent, which c still names
	c.log().Info("chat moved to another agent", "from", old, "to", k.Name)
	next, err := s.find(chatID)
	if err != nil {
		return err
	}
	next.mu.Lock()
	defer next.mu.Unlock()
	// Open clients keep the chat across the switch. Replace the old
	// session's controls and usage even when the new lists are empty
	// (nil sends no event). Send status last: it carries the saved model
	// while the sleeping agent has no options yet.
	next.emitLocked(model.Event{ChatID: chatID, Config: append([]model.ConfigOption{}, next.configShownLocked()...)})
	next.emitLocked(model.Event{ChatID: chatID, Commands: append([]model.Command{}, next.commandsLocked()...)})
	next.usageChangedLocked()
	next.statusChangedLocked()
	return nil
}

// modelPick is the id of the model's option of an agent in the daemon's
// process, whose options are Nushi's own.
const modelPick = "model"

// switchPicks is what the assistant's chat runs on once it moved to k: picks,
// or k's last without any, or why k couldn't answer there. A schedule would
// be the first to find out, with nobody there. One that needs a model takes
// the last picked in any chat when picks has none.
func (s *Service) switchPicks(k *kind, picks map[string]string) (map[string]string, error) {
	if err := k.ready(); err != nil {
		return nil, err
	}
	needs := k.inProcess()
	if picks == nil || needs && picks[modelPick] == "" {
		picks = s.remembered.Picks(k.Name)
	}
	if needs && picks[modelPick] == "" {
		return nil, fmt.Errorf("no model is picked for %s. Pick one in a chat with it first", k.Title)
	}
	return picks, nil
}

// switchableLocked says why the chat can't switch its agent now; nil
// when it can.
func (c *chat) switchableLocked() error {
	switch {
	case !c.record.Assistant:
		return errors.New("only the assistant's chat switches its agent")
	case len(c.sides) > 0 || c.record.Side != nil:
		return ErrSwitchSideChat
	case len(c.queue) > 0:
		return ErrSwitchQueued
	case !c.quietLocked() || c.stopping || c.opening || c.folder != "":
		return ErrSwitchBusy
	}
	return c.closedLocked()
}

// Switchable says why chatID can't switch its agent now, as SwitchAgent
// would refuse it (ErrSwitchBusy, ErrSwitchSideChat, ErrSwitchQueued);
// nil when it can.
func (s *Service) Switchable(chatID string) error {
	c, err := s.stored(chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.switchableLocked()
}

// Picks is the chat's picks as its record keeps them, without reopening
// it: nil for a chat with none.
func (s *Service) Picks(chatID string) map[string]string {
	c, err := s.find(chatID)
	if err != nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.record.Picks)
}

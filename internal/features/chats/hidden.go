package chats

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// A hidden turn is Nushi's own turn in a new session of a chat's agent, in
// the chat's folder, beside the chat's own session, which nobody sees: the
// assistant's dream (ADR 0168). Unlike a commit message's fork it starts
// from nothing but the folder's instruction files, lets tools run, and has
// no time cut.

// RunHidden opens a new session of chatID's agent in the chat's folder,
// sends text in it, and returns the agent's last message once the turn
// ends; the session is then deleted. An asleep chat is woken first. The
// session runs in the agent's mode that asks nothing (NoAsk), or the
// chat's mode for an agent with none, with the chat's picks, put on it as
// a side chat's are: never remembered as the agent's (ADR 0007's
// amendment). A permission the agent asks anyway is cancelled and a
// question declined: nobody sees the session to answer. updated is told
// of each of the session's updates, with no lock held. ctx ends it, the
// turn cancelled; a turn that ends other than as done is an error. Only
// the assistant's chat runs one (ErrNotAssistant): a turn in the no-ask
// mode that nobody sees is the dream's, never a project chat's. Its tools
// are the chat's hidden session's (HiddenSession): nothing that acts
// beyond the chat, as nobody sees what it calls.
func (s *Service) RunHidden(ctx context.Context, chatID, text string, updated func()) (string, error) {
	if s.resting.Load() {
		return "", ErrRestarting
	}
	if err := s.onlyAssistant(chatID); err != nil {
		return "", err
	}
	c, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	agent, folder, side := c.agent, c.record.Folder, c.parent != nil
	mode, picks := c.record.Mode, maps.Clone(c.record.Picks)
	if i := modeIndex(c.config); i >= 0 {
		mode = c.config[i].Current // what the agent says the chat is on
	}
	c.mu.Unlock()
	switch {
	case side:
		return "", errors.New("a side chat runs no hidden turn")
	case agent == nil:
		return "", errors.New("the agent isn't running")
	}
	if c.kind.noAsk != nil {
		mode = c.kind.noAsk.NoAskMode()
	}
	// It goes on when ctx ends meanwhile, as a fork does (forkSession): a
	// session the agent made would be one nobody knows of, never deleted.
	opening, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	sid, config, err := c.newSessionWith(opening, agent, folder, c.hiddenMCPServers())
	cancel()
	if err != nil {
		return "", fmt.Errorf("a hidden session: %w", err)
	}
	run := &silentRun{text: map[string]string{}, updated: updated}
	c.mu.Lock()
	c.probes[sid] = run
	// Written ahead: a daemon that dies before throwAway's last delete
	// leaves it in the record, which the chat's next open deletes.
	c.throwawayLocked([]string{sid}, false)
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		run.updated = nil // RunHidden has returned: its caller hears no more
		c.mu.Unlock()
		s.throwAway(c, agent, sid)
		c.mu.Lock()
		delete(c.probes, sid)
		c.pendingChanceLocked() // an Ultracode that waited for the probe (pending.go)
		c.mu.Unlock()
	}()
	// Rest counts the probe now, or this sees it resting: a turn can't
	// start under a restart that waits for nothing.
	if s.resting.Load() {
		return "", ErrRestarting
	}
	s.hiddenMode(ctx, c, agent, sid, config, mode, picks)
	stop, err := s.hiddenPrompt(ctx, agent, sid, text)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case err != nil:
		return "", err
	case stop != acp.StopReasonEndTurn:
		return "", fmt.Errorf("the hidden turn ended: %s", stop)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(run.ids) == 0 {
		return "", nil
	}
	return run.text[run.ids[len(run.ids)-1]], nil
}

// hiddenMode puts session sid, just made on agent, on mode and picks
// through reapply, as a side chat's are put on its chat's (openSide), on
// a chat of its own that is neither stored nor shown: setting them on the
// chat (SetConfig) would make them the agent's remembered ones for every
// later chat. One the agent refuses is logged, and the turn goes on as
// the session is.
func (s *Service) hiddenMode(ctx context.Context, c *chat, agent Agent, sid string, config []model.ConfigOption, mode string, picks map[string]string) {
	h := s.newChat(c.kind)
	h.id, h.sid, h.agent, h.parent, h.config = sid, sid, agent, c, config
	h.reapplying, h.copies = true, nil
	h.publish = func(model.Event) {}
	if err := h.reapply(ctx, agent, sid, mode, picks); err != nil {
		c.log().Warn("mode of a hidden turn", "err", err)
	}
}

// hiddenPrompt sends text to session sid and waits for its turn to end,
// cancelling the turn when ctx ends first.
func (s *Service) hiddenPrompt(ctx context.Context, agent Agent, sid, text string) (acp.StopReason, error) {
	wait, err := agent.StartPrompt(ctx, &acp.PromptRequest{SessionID: acp.SessionID(sid), Prompt: []acp.ContentBlock{{Text: &acp.TextContent{Text: text}}}})
	if err != nil {
		return "", err
	}
	stop := context.AfterFunc(ctx, func() {
		_ = cancelTurn(agent, &acp.CancelNotification{SessionID: acp.SessionID(sid)}, s.timing.stopGrace())
	})
	defer stop()
	resp, err := wait(ctx)
	if err != nil {
		return "", err
	}
	return resp.StopReason, nil
}

package chats

import (
	"context"
	"errors"
	"slices"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// This file is for an agent that makes its session shorter in a turn of its
// own, which has no message. The transcript gets a line of it from the
// agent's history (model.NoticeSummary), so /compact itself isn't shown as a
// message: the agent never has one. Every other agent gets its /compact as a
// prompt.

// Compacter is such an Agent. Compact starts the turn, as StartPrompt does:
// the model writes a summary, with what hint says to keep, or with plain it
// isn't asked.
type Compacter interface {
	Compact(ctx context.Context, id acp.SessionID, hint string, plain bool) (wait func(context.Context) (*acp.PromptResponse, error), err error)
}

// TooLong is the error, by shape, of a turn that failed maybe since the chat
// is too long for the model.
type TooLong interface {
	error
	TooLong()
}

// compactCommand is what a Compacter's chats offer, beside what it lists.
var compactCommand = model.Command{Name: "compact", Description: "Sum up the chat so far, to make room", Hint: "[what to keep]"}

// withCompactLocked is listed, the commands the agent lists, with /compact
// first if it is a Compacter. One of its own by that name goes: /compact never
// reaches the agent.
func (c *chat) withCompactLocked(listed []model.Command) []model.Command {
	if _, ok := c.agent.(Compacter); !ok {
		return listed
	}
	out := []model.Command{compactCommand}
	for _, cmd := range listed {
		if !isCompact(cmd) {
			out = append(out, cmd)
		}
	}
	return out
}

func isCompact(cmd model.Command) bool {
	return strings.TrimPrefix(cmd.Name, "/") == compactCommand.Name
}

// offerCompactLocked takes listed, what a new agent told while its session
// was being opened. A Compacter that told nothing yet offers /compact beside
// what the chat had, unless it is among what the chat offers till then
// (commandsLocked).
func (c *chat) offerCompactLocked(listed []model.Command) {
	_, compacts := c.agent.(Compacter)
	switch {
	case listed != nil:
		c.commandsListedLocked(listed)
	case compacts && !slices.ContainsFunc(c.commandsLocked(), isCompact):
		c.commandsListedLocked(c.commands)
	}
}

// compactsLocked says m is /compact for a Compacter, with its hint. One with
// files or images is a message like any other.
func (c *chat) compactsLocked(m model.Message) (hint string, ok bool) {
	if _, can := c.agent.(Compacter); !can || len(m.Files) > 0 || len(m.Images) > 0 || m.To != "" {
		return "", false
	}
	if _, _, ok := slashCommand(m.Text, []model.Command{compactCommand}); !ok {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Text), "/"+compactCommand.Name)), true
}

// compactLocked starts the turn that makes the chat shorter.
func (c *chat) compactLocked(hint string, plain bool) {
	c.startTurnLocked(nil, func(agent Agent, req *acp.PromptRequest) (func(context.Context) (*acp.PromptResponse, error), error) {
		by, ok := agent.(Compacter)
		if !ok {
			return nil, errNoCompact
		}
		return startCompact(by, req.SessionID, hint, plain)
	})
	c.turnFrom, c.compacting = len(c.items), c.agent != nil
}

// promptRunsLocked says the running turn has a message.
func (c *chat) promptRunsLocked() bool { return !c.started.IsZero() && !c.compacting }

// startCompact is by's Compact, as startTurn starts a prompt.
//
//nolint:contextcheck // a turn outlives the request that started it
func startCompact(by Compacter, id acp.SessionID, hint string, plain bool) (func(context.Context) (*acp.PromptResponse, error), error) {
	return by.Compact(context.Background(), id, hint, plain)
}

var errNoCompact = errors.New("the agent can't compact without its model")

// CompactPlain makes a chat shorter without its model, for one that the
// server refuses for whatever reason (Item.TooLong).
func (s *Service) CompactPlain(ctx context.Context, chatID string) error {
	c, err := s.awakeChat(ctx, chatID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := s.refusesLocked(c); err != nil {
		return err
	}
	switch _, can := c.agent.(Compacter); {
	case c.busyLocked() || c.ownTurn:
		return errors.New(c.stillLocked())
	case c.agent == nil:
		return errors.New("the agent isn't running")
	case !can:
		return errNoCompact
	}
	c.compactLocked("", true)
	return nil
}

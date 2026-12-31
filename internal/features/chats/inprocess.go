package chats

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// This file is for an agent that runs in the daemon's own process (ADR
// 0173): a Kind with Open in place of Launch. It tells the chat what happens
// as Nushi's own events, whole and in order, so nothing of it is guessed:
// its turns' ends are its word, its history has every message under the id
// it was sent with. Sleep closes its sessions, not the daemon.

// Open starts such an agent. tell takes what happens in one of its
// sessions, and ask puts a question of one to the user. Both may be called
// from any goroutine, and not from within a call of the Agent's that the chat
// makes with its lock held (Cancel, CanSteer, CanFork, Pid). An event of a
// session is told before the end of the turn it is in answers the turn's
// prompt.
type Open func(tell func(session string, e model.AgentEvent), ask Ask, log *slog.Logger) (Agent, error)

// Ask shows a form as a question card in the chat its session is in, and waits
// for the answer (createElicitation). It is declined at once in a session that
// nobody sees, and cancelled when ctx is done and by a Stop, whose Cancel
// reaches the agent next.
type Ask = func(context.Context, *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error)

// ModelStarter can offer models before creating a session, so its prompt
// can describe the initial selection. choose returns an offered value or "".
type ModelStarter interface {
	NewSessionWithModel(context.Context, *acp.NewSessionRequest, func([]model.ConfigValue) string) (*acp.NewSessionResponse, error)
}

// Continuer is an Agent that goes on after a turn that failed or was cut
// off, with no new message: Continue starts a turn as StartPrompt does.
type Continuer interface {
	Continue(context.Context, acp.SessionID) (wait func(context.Context) (*acp.PromptResponse, error), err error)
}

// Freer is an Agent whose session other programs may work in too: Free says
// whether Nushi can now, an InUse error when not.
type Freer interface {
	Free(context.Context, acp.SessionID) error
}

// InUse is the error of a message an agent didn't take since another
// program works in its session, by shape: that program, and the start of a
// command it only left running there, if so.
type InUse interface {
	error
	InUse() (program, command string)
}

// Unsent is the error of a message that never got into the agent's
// history, by shape, from a prompt's wait. (Every error of StartPrompt's is
// one.)
type Unsent interface {
	error
	Unsent()
}

// Mendable is the error, by shape, of a turn that failed over something that the
// user can mend, as a key or an address: its notice leads there (model.ToConnections,
// model.ToPage). Another session would fail over it too.
type Mendable interface {
	error
	MendedAt() []model.Option
}

// mendedAt leads to where err is mended, if anywhere.
func mendedAt(err error) []model.Option {
	if e, ok := errors.AsType[Mendable](err); ok {
		return e.MendedAt()
	}
	return nil
}

// AtMessage is the error, by shape, of a message that the agent refuses for what is
// in it, such as a skill that is turned off. Another session would refuse it too.
type AtMessage interface {
	error
	AtMessage()
}

// failedTurn is the notice of a turn that failed.
func failedTurn(why string, tooLong bool, mendedAt []model.Option) model.Item {
	return model.Item{Kind: model.Notice, Status: model.NoticeTurnFailed, Text: "The turn failed: " + why, TooLong: tooLong, Options: mendedAt}
}

// notCompacted is the notice of a /compact that never began: there is no
// turn to go on after, as it is just sent again.
func notCompacted(err error) model.Item {
	return model.Item{Kind: model.Notice, Status: model.NoticeError, Text: "Couldn't compact the chat: " + ErrorWords(err), Options: mendedAt(err)}
}

// launch is Open as a Launch: the client that is a chat is told.
func (open Open) launch(client acp.Client, log *slog.Logger) (Agent, error) {
	tell := func(string, model.AgentEvent) {} // a listing's, a sign-in's: it has no session
	if c, ok := client.(*chat); ok {
		tell = c.tell
	}
	return open(tell, client.CreateElicitation, log)
}

// inProcess says the agent runs in the daemon's own process.
func (k *kind) inProcess() bool { return k.Open != nil }

// noModelLocked says no model is picked for an agent in the daemon's process,
// which then takes no message. Others have a default of their own.
func (c *chat) noModelLocked() bool {
	o := c.optionLocked(modelCategory)
	return c.kind.inProcess() && o.ID != "" && o.Current == ""
}

// tell takes an event of session's: the chat's, a side chat's, or a
// throwaway one's. What still comes once the chat let go of the agent is
// dropped: its history has it.
func (c *chat) tell(session string, e model.AgentEvent) {
	if c.probeTold(session, e) {
		return
	}
	if listed, ok := e.(model.CommandsListed); ok && c.listedEarly(session, listed) {
		return
	}
	to := c.route(acp.SessionID(session))
	if to == nil {
		return
	}
	call, isCall := e.(model.CallChanged)
	if isCall {
		call.Item.Images = hashed(call.Item.Images) // here, before the chat's lock
	}
	to.mu.Lock()
	defer to.mu.Unlock()
	if to.agent == nil && !to.opening {
		return
	}
	if isCall {
		maskCall(&call.Item)
		e = call
	}
	to.applyLocked(e)
}

// listedEarly keeps the commands of a session that is still being opened for
// useLocked: a new one has no id yet, and an open that fails leaves the chat
// with what it had.
func (c *chat) listedEarly(session string, listed model.CommandsListed) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if to, _ := c.routeLocked(acp.SessionID(session)); !c.opening || to != nil && (to != c || c.agent != nil) {
		return false // no session is being opened, or this one is a side chat's or runs on the agent before
	}
	if c.earlyListed == nil {
		c.earlyListed = map[string][]model.Command{}
	}
	c.earlyListed[session] = append([]model.Command{}, listed.Commands...) // never nil: it may have told that it has none
	return true
}

// maskCall is keepRaw for a call that comes as an item, its Input the raw
// JSON.
func maskCall(it *model.Item) {
	input := json.RawMessage(it.Input)
	it.Input = ""
	keepRaw(it, input, nil)
}

// probeTold is probe for a throwaway session's event.
func (c *chat) probeTold(session string, e model.AgentEvent) bool {
	c.mu.Lock()
	run := c.probes[session]
	if run == nil {
		c.mu.Unlock()
		return false
	}
	switch e := e.(type) { //nolint:gochecksumtype // as probe: the text and the tool calls
	case model.MessagePiece:
		if e.Kind == model.AgentMessage {
			run.piece(e.ID, e.Text)
		}
	case model.CallChanged:
		run.step()
	}
	updated := run.updated
	c.mu.Unlock()
	if updated != nil {
		updated()
	}
	return true
}

// optionsTakenLocked sets each of picks to what the agent's session is on,
// where that is on one: its log has the options, which another program may
// have changed.
func (c *chat) optionsTakenLocked(picks map[string]string) {
	for id := range picks {
		if i := configIndex(c.config, id); i >= 0 && c.config[i].Current != "" {
			picks[id] = c.config[i].Current
		}
	}
}

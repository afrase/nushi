package model

import "time"

// AgentEvent is one thing an agent said or did in a chat, in Nushi's
// words, whatever the agent speaks. It is all a chat takes of an agent's
// work (chats' applyLocked): ACP's updates are translated to it (chats'
// updates.go), and an agent that speaks no ACP can be fed in directly. The
// types are here since what feeds a chat may not import chats. Each is one
// of the small types below, or an AgentNotice; the linter holds a switch
// over them to have them all.
//
//sumtype:decl
type AgentEvent interface{ agentEvent() }

func (MessagePiece) agentEvent()   {}
func (AgentNotice) agentEvent()    {}
func (PlanSet) agentEvent()        {}
func (CallChanged) agentEvent()    {}
func (TaskTold) agentEvent()       {}
func (CommandsListed) agentEvent() {}
func (OptionsListed) agentEvent()  {}
func (ModeChanged) agentEvent()    {}
func (UsageTold) agentEvent()      {}
func (LimitsTold) agentEvent()     {}
func (Titled) agentEvent()         {}
func (TurnStarted) agentEvent()    {}
func (TurnEnded) agentEvent()      {}
func (HistoryTold) agentEvent()    {}
func (RequestLost) agentEvent()    {}
func (RequestAgain) agentEvent()   {}
func (NoticeTold) agentEvent()     {}

// MessagePiece is a piece of a message as it streams: Text, or Images. It
// joins the message named ID, the first piece of one starting it; without
// an ID it joins the chat's last item when that is a message of its Kind.
type MessagePiece struct {
	Kind   ItemKind // UserMessage, AgentMessage or Thought
	ID     string   // a thought's isn't its message's
	Text   string
	Images []Image
	Parent string    // the subagent call whose subagent says it, if one does
	Sent   time.Time // when a message of the past was sent; zero for one that comes now, or when not known
	// Rewindable says that the agent can go back to after it (Item.Rewindable).
	Rewindable bool
}

// PlanSet is the agent's whole plan, in place of its plan before
// (PlacePlan). None of Entries clears it. ID is for the item when the plan
// gets a new one, from an agent whose history has it by that id
// (HistoryTold); "" lets the chat name it.
type PlanSet struct {
	ID      string
	Entries []PlanEntry
}

// CallChanged is a tool call, new or changed (a piece of its output, its
// end), whole as the agent has it now. The chat keeps what only it knows
// of a call it has (its times, how its subagent, background command or
// workflow goes), so Item needn't say that.
type CallChanged struct{ Item Item }

// TaskTold is the agent's word on a task it runs in the background, which
// tool call Call started. It is no step of the agent's work.
type TaskTold struct {
	Call string
	Task TaskUpdate
}

// CommandsListed are the slash commands the agent offers, all of them.
type CommandsListed struct{ Commands []Command }

// OptionsListed are the chat's options as the agent has them, all of them.
type OptionsListed struct{ Options []ConfigOption }

// ModeChanged says the agent went to another of its modes.
type ModeChanged struct{ Mode string }

// UsageTold is what the agent reports of the context and the cost.
type UsageTold struct {
	Used, Size int64 // the context's tokens in use, and its window
	// Cost is the session's so far, in Currency, when Costed; else the
	// last one told stands.
	Costed       bool
	Cost         float64
	Estimate     *float64 `json:",omitempty"` // session estimate in USD, for PricesRequests
	TurnReported bool     `json:",omitempty"` // for PricesRequests, a reported amount in this turn
	TurnEstimate *float64 `json:",omitempty"` // just this turn's estimates so far, nil on replay
	Currency     string
	Before       *float64 // what the session had cost before the turn, when told (SpentBefore)
	Model        string   // the model the figures are of; "" when not told
}

// LimitsTold is what the agent reports of its account's limits. It is no
// part of the chat, which passes it on. Agent and Since are left to it.
type LimitsTold struct{ Report LimitsReport }

// Titled says the agent titled its session.
type Titled struct{ Title string }

// TurnStarted says a turn the user didn't ask for runs: the agent works on
// its own, after a background task ended. One said again as it runs is the
// same turn. Shown says the transcript now gets something of it, which
// starts a chapter there ("On its own").
type TurnStarted struct{ Shown bool }

// TurnEnded says the agent's own turn is done, or, with none running, that
// what comes next of the agent's own work is a new chapter.
// An agent that knows how the turn went says so (Went); nil: it doesn't.
type TurnEnded struct{ Went *TurnWent }

// TurnWent is how a turn of the agent's own went.
type TurnWent struct {
	End     TurnEnd // TurnDone, TurnStopped or TurnFailed
	Failure string  // with TurnFailed, why, in a few plain words
	Notice  string  // the status of the notice that says so (Notice*); "" for none
	TooLong bool    // as Item.TooLong
	// MendedAt leads to where the failure is mended (ToConnections, ToPage), if
	// anywhere.
	MendedAt []Option
	// The tokens of all its requests, the failed tries counted too.
	Input, Output, CacheRead, CacheWrite int64
}

// HistoryTold is the agent's whole history of the session, in place of what
// the chat shows of it. Items go by the ids the agent's events use. Only an
// agent whose history has every message and call sends it: the chat keeps
// its own notices and what only it knows, and drops the rest.
type HistoryTold struct {
	Items []Item
	// Before is how many of Items, the first ones, are from the session
	// that this one was forked from.
	Before int
	// Gone are the items that the session had and that were taken back (a
	// rewind, here or in another program). An item that the chat has and
	// that is in neither never got to the agent.
	Gone []string
	// Images reads the images of user message or tool call id, for one the
	// chat hasn't.
	Images func(id string) []Image
}

// NoticeTold is a notice that the agent's own history has (a compaction, a
// rewind), new or changed. It goes by its id, as a call does.
type NoticeTold struct{ Item Item }

// RequestLost says a request to the model gave no reply: what streamed of
// it (the items Drop) is void. With Again, the agent tries again then, and
// Why says in a few words what went wrong ("Overloaded").
type RequestLost struct {
	Drop  []string
	Why   string
	Again time.Time
}

// RequestAgain says the wait a RequestLost told of is over: Sent, the
// request went again; else the turn ended before it did.
type RequestAgain struct{ Sent bool }

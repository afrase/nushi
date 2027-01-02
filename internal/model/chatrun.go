package model

import (
	"errors"
	"sync/atomic"
)

// ChatRun is a message one chat's agent sends another (chat_send,
// chat_new; ADR 0170), or the label of a turn it asked to be told of:
// who sent it (From, Ended set on a label), how many messages between
// chats came before it in a row (Hop: 0 for a turn the user or a
// schedule started, so its message is hop 1), the request's budget of
// such calls it counts against, and whether its sender asked to be told
// when the turn it starts ends (Notify).
type ChatRun struct {
	From   FromChat
	Hop    int
	Budget *ChatBudget
	Notify bool
}

// ChatBudget counts the chat_new and chat_send calls of one request:
// everything that follows from one turn the user or a schedule started,
// the turns its messages start included. It lives in memory only.
type ChatBudget struct{ used atomic.Int64 }

// Take counts one call, and says whether it is within limit.
func (b *ChatBudget) Take(limit int) bool { return b.used.Add(1) <= int64(limit) }

// What chats refuse a message from another chat with (chats.PromptFrom),
// which the tools tell apart. ErrRestarting is any prompt's once the
// daemon rests for a restart (chats.Rest).
var (
	ErrRestarting      = errors.New("the daemon is restarting into a newer build: the message goes once it's back")
	ErrChatStopped     = errors.New("the user stopped the chat, or a message of theirs waits there: it takes messages from other chats once they write there")
	ErrChatMessagesOff = errors.New("agents don't message other chats: the setting is off")
	ErrNoSuchChat      = errors.New("no open chat has this id")
)

// ChatStart is a chat chat_new starts: the agent's name, the folder, the
// chat whose agent asked, and what it asked for, "" for what it didn't: a
// title, and a model and an effort by a value the agent offers or the name
// it shows it under. With Worktree it works in a new worktree of the folder.
type ChatStart struct {
	Agent, Folder, StartedBy string
	Title, Model, Effort     string
	Worktree                 bool
}

// ChatStarted is the chat a ChatStart made, and the model and effort it is
// on, "" where the agent doesn't say.
type ChatStarted struct{ ID, Model, Effort string }

// PickWhy is why a new chat couldn't start on the model or effort asked
// for (PickError).
type PickWhy int

// Why a new chat's model or effort was refused.
const (
	PickNotOffered PickWhy = iota // the agent offers others
	PickAmbiguous                 // the agent shows several under that name
	PickNoOption                  // the agent, or its model, offers no choice
	PickRefused                   // the agent didn't go on it
	PickNeeded                    // no model was asked for, none is remembered, and the agent has no default
)

// PickError explains why a chat couldn't use a model or effort. A failed
// start leaves no listed chat. Offered lists the available models or, when
// Effort is true, the effort levels for Model. For an ambiguous name,
// Offered lists only the matches.
//
// Draft starts preserve the agent's raw values in Model and Offered so the
// caller can retry with an exact value. For example, Ante separates provider
// and model with \x1f where chat_new shows a slash. Err can give the reason
// for a refusal. Keep agent-supplied values and errors out of logs.
type PickError struct {
	Effort  bool
	Why     PickWhy
	Model   string
	Offered []ConfigValue
	Err     error
}

func (e *PickError) Error() string {
	switch {
	case e.Why == PickNeeded:
		return "no model is picked. Pick one in a chat with it first"
	case e.Effort:
		return "the agent can't start on that effort"
	}
	return "the agent can't start on that model"
}

// Unwrap is why the agent refused, nil for a pick it was never asked for.
func (e *PickError) Unwrap() error { return e.Err }

// AgentState is an agent as chat_new and chat_send see it: its name, its
// title as people read it, and whether a chat can start it now.
type AgentState struct {
	Name, Title string
	Ready       bool
}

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
	ErrChatStopped     = errors.New("the chat was stopped, or its last turn failed: it takes messages from other chats once the user writes there")
	ErrChatMessagesOff = errors.New("agents don't message other chats: the setting is off")
	ErrNoSuchChat      = errors.New("no open chat has this id")
)

// AgentState is an agent as chat_new and chat_send see it: its name, its
// title as people read it, and whether a chat can start it now.
type AgentState struct {
	Name, Title string
	Ready       bool
}

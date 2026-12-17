package model

import "sync/atomic"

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

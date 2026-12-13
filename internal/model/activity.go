package model

import "time"

// ChatActivity is what a chat did in a window of time, as Nushi's copy of
// its transcript keeps it (chats' Activity): its record and state, and its
// turns whose prompt was sent in the window.
type ChatActivity struct {
	Record ChatRecord
	Status Status
	// Copy says its items could be read: from its copy, or held by its open
	// chat. A chat with neither (Keep transcripts off) gives its record
	// only, since reading it would wake its agent.
	Copy bool
	// Unread says it was past the chats one call reads: its record only.
	Unread bool
	// Turns are its turns in the window, oldest first.
	Turns []TurnActivity
	// Untimed is how many of its prompts have no time (replayed from an
	// agent that gives none), which no window can place.
	Untimed int
}

// TurnActivity is one turn: the user's prompt, the agent's last message
// before the next prompt (nil when it wrote none), and how it ended.
type TurnActivity struct {
	Prompt, Reply *Item
	// End is how the turn ended: "done", "stopped", "failed: <why>",
	// "refused", "limit", or, of the chat's last turn, "running" or
	// "waiting" (a permission prompt or question has no answer).
	End string
	// Last is the latest time any of its items has: when its last message
	// began or its last tool call ended. A turn's own end time isn't kept.
	Last time.Time
}

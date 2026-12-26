package model

// ByAgent is another chat's agent, or the chat's own, asking to archive or
// delete a chat (chats_archive, chats_delete; ADR 0174): the chat it asks
// from, and whether what runs or waits in the chat ends with it (Stop)
// rather than holding it.
type ByAgent struct {
	From FromChat
	Stop bool
}

// ChatColors are the names a chat's color can have: the app's ChatColor, the
// Chat message's color. A name reaches the daemon from any client and agent,
// so only these are kept.
var ChatColors = []string{"blue", "teal", "violet", "amber", "rust", "magenta", "slate", "green"}

// ChatPicks are the model and the effort a chat was on before an agent changed
// them, as people read them, each "" where it didn't change. Later says a
// change waits for the turn that runs there to end.
type ChatPicks struct {
	Model, Effort string
	Later         bool
}

// ChatHeldError is why a chat an agent asked to change, archive, bring back or
// delete stays as it is: something runs or waits there, or it is so already. Why is
// a few words with the chat as "it", such as "it is working".
type ChatHeldError struct{ Why string }

func (e *ChatHeldError) Error() string { return e.Why }

// DeletedChat is what an agent's delete took besides the chat, and what of it
// stays.
type DeletedChat struct {
	Files     int        // that went with its scratch folder
	Worktrees []Worktree // that Nushi made for it, still there; Branch is "" for one that is gone
	Note      string     // what else stays, in a few words
}

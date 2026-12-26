package model

// ByAgent is another chat's agent, or the chat's own, asking to archive or
// delete a chat (chats_archive, chats_delete; ADR 0174): the chat it asks
// from, and whether what runs or waits in the chat ends with it (Stop)
// rather than holding it.
type ByAgent struct {
	From FromChat
	Stop bool
}

// ChatHeldError is why a chat an agent asked to archive, bring back or delete
// stays as it is: something runs or waits there, or it is so already. Why is
// a few words with the chat as "it", such as "it is working".
type ChatHeldError struct{ Why string }

func (e *ChatHeldError) Error() string { return e.Why }

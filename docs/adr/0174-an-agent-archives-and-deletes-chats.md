# 0174. An agent archives and deletes chats

Status: accepted, 2026-12-26. Builds on [0158](0158-an-agent-reads-the-other-chats.md) (reading other chats) and [0170](0170-agents-start-chats-and-message-other-chats.md) (starting, messaging and renaming them); amends the latter's telling of an ended turn.

## Context
Agents start chats and name them, and the user puts each one away by hand. "Archive the ones that are done" is a request an agent has the context for, as is "archive this chat when you're finished".

## Decision
- **The agent does what the user can do, by the same code.** No delay, second look or approval that the user's own action doesn't have. The harness's own ask is the gate ([0007](0007-harness-owns-permissions.md)).
- **One guard is the agent's alone.** The user sees what runs in a chat before archiving it, and an agent doesn't. So a chat where something runs or waits is left alone and the answer says what: a turn, a question, a queued message, background work, a program in its terminal, any of these in its side chat, or another chat's answer it waits for. `stop` true ends all that. It never goes past a session that is opening or a folder that is changing, as for the user.
- **The guard runs in the hold of the chat's lock that marks it archived.** A message sent at that moment either holds the chat or is refused by an archived one, and is never cut off. Terminals and other chats are looked at just before, as no two unrelated chats' locks are taken together.
- **`chats_archive {ids?, archived?, stop?}`** takes 20 chats, so a tidy-up is one call and one question to the user. The answer lists what changed, with what an archive takes off (the pin) and whether the user had not seen the last answer, and what was left, with why. A call that changed nothing fails with the same words. No further chat is begun after 90 seconds, since MCP calls end at two minutes.
- **A chat archives itself once its turn has ended as done.** The archive would cut the turn short, so it is a wish, held in memory and looked at once. A failed or stopped turn or a message of the user's drops it silently. The guard then runs again, and what holds the chat is written into it, since the agent is no longer there to be told. An agent whose turn's end can't be told is refused. A side chat can't archive the chat beside it.
- **Brought back, a chat sleeps**, where it has a copy of its transcript and its agent is a program. Twenty chats brought back start no twenty agents. The user's own Unarchive opens the chat as before, as the user is about to look at it.
- **Who did it is written in the chat** ("Archived by “Shop tidy”."). An agent that calls the tools from code of its own (Freehand, OpenCode) shows only a command there, so what it archived is written into its chat too.
- **A chat that waited to hear of a turn the agent's archive ended is told that it failed** (`notify`, 0170), unless it is the one that asked. After the user's own archive it still hears nothing.
- Every session has the tool but a hidden one. `chats.agentsMessageChats` doesn't matter to it, nor do the hop limit and the budget: no agent is sent anything. The assistant's chat can't be archived.
- Its annotations are what it does: `destructiveHint` and `openWorldHint` false, `idempotentHint` true.

## Consequences
- In a mode that asks nothing, an agent that follows words it read somewhere can archive every chat, and with `stop` end their work. All of it but the ended work can be undone.
- The wish is lost when the daemon restarts in the turn. The chat then stays open.
- A chat of an agent with no copy, or one in the daemon's process (Deshi), reopens when brought back.

## Alternatives considered
- One tool with an action argument: harnesses ask by a tool's annotations, and archiving and deleting differ.
- Archiving at once in the turn that asks: the answer and the last words would be lost.
- A wait until the chat is quiet: the agent would hold a call open, or a chat would vanish long after anyone asked.
